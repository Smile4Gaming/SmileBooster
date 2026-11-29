//go:build windows

// SmileBoosterSetup.exe: the installer. It carries SmileBooster.exe and the
// signed PawnIO driver installer inside itself.
//
// The window is drawn in the Smile Booster colours: black body, white text
// and a red header with the logo. Buttons, check boxes and the progress bar
// are drawn by hand because the standard Windows controls ignore custom
// colours when visual styles are on.
package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"gamebooster/internal/i18n"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/config"
	"gamebooster/internal/install"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

var (
	//go:embed payload/SmileBooster.exe.gz
	appGz []byte
	//go:embed payload/PawnIO_setup.exe.gz
	pawnGz []byte
	//go:embed payload/ffmpeg.exe.gz
	ffmpegGz []byte
	//go:embed payload/THIRD-PARTY-NOTICES.txt
	notices []byte

	//go:embed logo_100.png
	logo100 []byte
	//go:embed logo_125.png
	logo125 []byte
	//go:embed logo_150.png
	logo150 []byte
	//go:embed logo_175.png
	logo175 []byte
	//go:embed logo_200.png
	logo200 []byte
)

func init() { runtime.LockOSThread() }

func gunzip(b []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func payload() (map[string][]byte, error) {
	app, err := gunzip(appGz)
	if err != nil {
		return nil, err
	}
	pawn, err := gunzip(pawnGz)
	if err != nil {
		return nil, err
	}
	ff, err := gunzip(ffmpegGz)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		install.ExeName:           app,
		"ffmpeg.exe":              ff, // recording engine
		"PawnIO_setup.exe":        pawn,
		"THIRD-PARTY-NOTICES.txt": notices,
	}, nil
}

// ---------------------------------------------------------------- colours

var (
	colBg       = w32.RGB(10, 10, 10)
	colSurface  = w32.RGB(26, 26, 26)
	colLine     = w32.RGB(48, 48, 48)
	colText     = w32.RGB(255, 255, 255)
	colMuted    = w32.RGB(190, 190, 190)
	colDisabled = w32.RGB(105, 105, 105)
	colRed      = w32.RGB(200, 36, 28)
	colRedDown  = w32.RGB(160, 26, 20)
	colRedOff   = w32.RGB(74, 22, 19)
	colHeadTop  = [3]uint8{142, 28, 24}
	colHeadBot  = [3]uint8{80, 14, 11}
)

// ---------------------------------------------------------------- GDI extras

var (
	msimg32            = windows.NewLazySystemDLL("msimg32.dll")
	procAlphaBlend     = msimg32.NewProc("AlphaBlend")
	procCreateDIB      = w32.Gdi32.NewProc("CreateDIBSection")
	procSetLayout      = w32.Gdi32.NewProc("SetLayout")
	procMoveToEx       = w32.Gdi32.NewProc("MoveToEx")
	procLineTo         = w32.Gdi32.NewProc("LineTo")
	procGetWindowTextW = w32.User32.NewProc("GetWindowTextW")
	procIsWindowEnable = w32.User32.NewProc("IsWindowEnabled")
)

// drawItemStruct is DRAWITEMSTRUCT (64 bytes on amd64).
type drawItemStruct struct {
	CtlType, CtlID, ItemID, ItemAction, ItemState uint32
	HwndItem                                      uintptr
	HDC                                           uintptr
	RcItem                                        w32.Rect
	ItemData                                      uintptr
}

var _ = [1]struct{}{}[unsafe.Sizeof(drawItemStruct{})-64]

type bitmapInfoHeader struct {
	Size                         uint32
	Width, Height                int32
	Planes, BitCount             uint16
	Compression, SizeImage       uint32
	XPelsPerMeter, YPelsPerMeter int32
	ClrUsed, ClrImportant        uint32
}

var _ = [1]struct{}{}[unsafe.Sizeof(bitmapInfoHeader{})-40]

const (
	wmDrawItem    = 0x002B
	odsSelected   = 0x0001
	odsDisabled   = 0x0004
	odsFocus      = 0x0010
	odsNoFocusRec = 0x0200

	dtLeft      = 0x0000
	dtRight     = 0x0002
	dtCenter    = 0x0001
	dtVCenter   = 0x0004
	dtSingle    = 0x0020
	dtNoPrefix  = 0x0800
	dtRTL       = 0x20000
	dtEndEllips = 0x8000
)

// logoBitmap is a premultiplied 32-bit DIB of the logo for AlphaBlend.
type logoBitmap struct {
	bmp  uintptr
	w, h int32
}

func loadLogo(scale float64) logoBitmap {
	src := logo100
	switch {
	case scale >= 1.875:
		src = logo200
	case scale >= 1.625:
		src = logo175
	case scale >= 1.375:
		src = logo150
	case scale >= 1.125:
		src = logo125
	}
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return logoBitmap{}
	}
	b := img.Bounds()
	nrgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(nrgba, nrgba.Bounds(), img, b.Min, draw.Src)
	w, h := int32(b.Dx()), int32(b.Dy())
	bi := bitmapInfoHeader{Size: 40, Width: w, Height: -h, Planes: 1, BitCount: 32}
	var bits *byte // pixel memory owned by the DIB section
	bmp, _, _ := procCreateDIB.Call(0, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return logoBitmap{}
	}
	dst := unsafe.Slice(bits, int(w*h*4))
	for i := 0; i < int(w*h); i++ {
		r, g, bl, a := uint32(nrgba.Pix[i*4]), uint32(nrgba.Pix[i*4+1]), uint32(nrgba.Pix[i*4+2]), uint32(nrgba.Pix[i*4+3])
		dst[i*4+0] = byte(bl * a / 255)
		dst[i*4+1] = byte(g * a / 255)
		dst[i*4+2] = byte(r * a / 255)
		dst[i*4+3] = byte(a)
	}
	return logoBitmap{bmp: bmp, w: w, h: h}
}

func (l logoBitmap) draw(hdc uintptr, x, y int32) {
	if l.bmp == 0 {
		return
	}
	mem, _, _ := w32.CreateCompatibleDC.Call(hdc)
	old, _, _ := w32.SelectObject.Call(mem, l.bmp)
	const blend = 0x01FF0000 // AC_SRC_OVER, constant alpha 255, AC_SRC_ALPHA
	procAlphaBlend.Call(hdc, uintptr(x), uintptr(y), uintptr(l.w), uintptr(l.h), mem, 0, 0, uintptr(l.w), uintptr(l.h), blend)
	w32.SelectObject.Call(mem, old)
	w32.DeleteDC.Call(mem)
}

func fill(hdc uintptr, rc w32.Rect, color uintptr) {
	br, _, _ := w32.CreateSolidBrush.Call(color)
	w32.FillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), br)
	w32.DeleteObject.Call(br)
}

func roundRect(hdc uintptr, rc w32.Rect, radius int32, fillColor, penColor uintptr, penW int32) {
	br, _, _ := w32.CreateSolidBrush.Call(fillColor)
	pen, _, _ := w32.CreatePen.Call(0, uintptr(penW), penColor)
	ob, _, _ := w32.SelectObject.Call(hdc, br)
	op, _, _ := w32.SelectObject.Call(hdc, pen)
	w32.RoundRect.Call(hdc, uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom), uintptr(radius), uintptr(radius))
	w32.SelectObject.Call(hdc, ob)
	w32.SelectObject.Call(hdc, op)
	w32.DeleteObject.Call(br)
	w32.DeleteObject.Call(pen)
}

func windowText(h uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:n])
}

// ---------------------------------------------------------------- window

const (
	idBrowse  = 100
	idDesktop = 101
	idStartup = 102
	idPawn    = 103
	idLaunch  = 104
	idPath    = 105
	idStatus  = 107

	wmProgress = w32.WM_APP + 1
	wmDone     = w32.WM_APP + 2

	wsClipChildren = 0x02000000

	clientW = 620
	clientH = 470
	headerH = 118
	barY    = 348
	barH    = 8
)

type setupUI struct {
	hwnd                                         uintptr
	path, browse, desktop, startup, pawn, launch uintptr
	status, okBtn, cancelBtn                     uintptr
	font, fontBold, fontTitle, fontSub           uintptr
	bg, surface                                  uintptr
	icon                                         uintptr
	logo                                         logoBitmap
	scale                                        float64
	dir                                          string
	upgrade, installing, done                    bool
	checks                                       map[uintptr]bool
	pct                                          int
	showBar                                      bool
	mu                                           sync.Mutex
	statusText, errText                          string
}

var ui = &setupUI{checks: map[uintptr]bool{}}

func (u *setupUI) px(v int) int32 { return int32(float64(v) * u.scale) }

func font(px int32, weight int) uintptr {
	f, _, _ := w32.CreateFontW.Call(uintptr(-px), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, w32.StrPtr("Segoe UI"))
	return f
}

func (u *setupUI) control(class, text string, style, ex uintptr, id, x, y, w, h int) uintptr {
	hwnd, _, _ := w32.CreateWindowExW.Call(ex, w32.StrPtr(class), w32.StrPtr(text),
		w32.WS_CHILD|w32.WS_VISIBLE|style,
		uintptr(u.px(x)), uintptr(u.px(y)), uintptr(u.px(w)), uintptr(u.px(h)),
		u.hwnd, uintptr(id), w32.HInstance(), 0)
	w32.SendMessageW.Call(hwnd, w32.WM_SETFONT, u.font, 1)
	return hwnd
}

func setText(h uintptr, s string) { w32.SetWindowTextW.Call(h, w32.StrPtr(s)) }

func (u *setupUI) checked(h uintptr) bool { return u.checks[h] }

func (u *setupUI) setCheck(h uintptr, on bool) {
	u.checks[h] = on
	w32.InvalidateRect.Call(h, 0, 0)
}

func enable(h uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	w32.EnableWindow.Call(h, v)
}

// physical turns a logical (right-to-left) x/width into left/right edges in
// an unmirrored DC of the main window.
// physical turns a layout position into window pixels. The layout is written for
// Arabic (mirrored); in English the window is left-to-right and nothing is flipped.
func (u *setupUI) physical(x, w int) (int32, int32) {
	if !rtl() {
		return u.px(x), u.px(x + w)
	}
	cw := u.px(clientW)
	return cw - u.px(x+w), cw - u.px(x)
}

// rtl reports whether the installer is laid out right-to-left (Arabic).
func rtl() bool { return !i18n.English() }

// rtlFlags returns DrawText's right-to-left reading flag in Arabic, nothing in English.
func rtlFlags() uintptr {
	if rtl() {
		return dtRTL
	}
	return 0
}

func (u *setupUI) build() {
	const (
		ssNoPrefix    = 0x80
		esAutoHScroll = 0x80
		esReadOnly    = 0x800
		bsOwnerDraw   = 0xB
	)
	var wsExRTL uintptr // WS_EX_RTLREADING: Arabic text order
	if rtl() {
		wsExRTL = 0x2000
	}
	u.font = font(u.px(15), 400)
	u.fontBold = font(u.px(15), 700)
	u.fontTitle = font(u.px(28), 700)
	u.fontSub = font(u.px(14), 400)

	u.control("STATIC", i18n.T("مكان التثبيت:"), ssNoPrefix, wsExRTL, 0, 28, 138, 564, 22)
	// The path box (28,164 440x30) is painted by the window; the edit sits inside it.
	u.path = u.control("EDIT", u.dir, w32.WS_TABSTOP|esAutoHScroll|esReadOnly, 0, idPath, 38, 169, 420, 21)
	u.browse = u.control("BUTTON", i18n.T("تغيير..."), w32.WS_TABSTOP|bsOwnerDraw, 0, idBrowse, 478, 164, 114, 30)
	u.desktop = u.control("BUTTON", i18n.T("إنشاء اختصار على سطح المكتب"), w32.WS_TABSTOP|bsOwnerDraw, 0, idDesktop, 28, 210, 564, 28)
	u.startup = u.control("BUTTON", i18n.T("تشغيل البرنامج مع ويندوز (يبدأ مصغّر بجنب الساعة)"), w32.WS_TABSTOP|bsOwnerDraw, 0, idStartup, 28, 240, 564, 28)
	pawnText := i18n.T("تثبيت تعريف PawnIO لقراءة حرارة المعالج (موصى به)")
	if v := winsys.PawnIOVersion(); v != "" {
		pawnText = i18n.T("تعريف PawnIO مثبت عندك ✓ (") + v + ")"
	}
	u.pawn = u.control("BUTTON", pawnText, w32.WS_TABSTOP|bsOwnerDraw, 0, idPawn, 28, 270, 564, 28)
	u.launch = u.control("BUTTON", i18n.T("تشغيل ")+config.AppTitle+i18n.T(" بعد التثبيت"), w32.WS_TABSTOP|bsOwnerDraw, 0, idLaunch, 28, 300, 564, 28)
	u.status = u.control("STATIC", "", ssNoPrefix, wsExRTL, idStatus, 28, 364, 564, 24)
	okText := i18n.T("تثبيت")
	if u.upgrade {
		okText = i18n.T("تحديث")
	}
	u.okBtn = u.control("BUTTON", okText, w32.WS_TABSTOP|bsOwnerDraw, 0, w32.IDOK, 372, 418, 120, 36)
	u.cancelBtn = u.control("BUTTON", i18n.T("إلغاء"), w32.WS_TABSTOP|bsOwnerDraw, 0, 2, 500, 418, 92, 36)
	w32.SendMessageW.Call(u.okBtn, w32.WM_SETFONT, u.fontBold, 1)

	u.setCheck(u.desktop, true)
	u.setCheck(u.startup, false)
	u.setCheck(u.launch, true)
	u.setCheck(u.pawn, true)
	if winsys.PawnIOVersion() != "" {
		enable(u.pawn, false)
	}
	if u.upgrade {
		enable(u.browse, false)
		setText(u.status, config.AppTitle+i18n.T(" مثبت عندك — بيتم تحديثه وإعداداتك تبقى مثل ما هي."))
	}
	w32.SetFocus.Call(u.okBtn)
}

func (u *setupUI) paint(hwnd uintptr) {
	var ps w32.PaintStruct
	hdc, _, _ := w32.BeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer w32.EndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	prevLayout, _, _ := procSetLayout.Call(hdc, 0) // draw in plain left-to-right pixels
	defer procSetLayout.Call(hdc, prevLayout)

	var rc w32.Rect
	w32.GetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	fill(hdc, rc, colBg)

	// header: red gradient like the logo jacket
	hh := u.px(headerH)
	for y := int32(0); y < hh; y++ {
		t := float64(y) / float64(max(1, hh-1))
		c := func(i int) uint8 {
			return uint8(float64(colHeadTop[i]) + (float64(colHeadBot[i])-float64(colHeadTop[i]))*t)
		}
		fill(hdc, w32.Rect{Left: 0, Top: y, Right: rc.Right, Bottom: y + 1}, w32.RGB(c(0), c(1), c(2)))
	}
	fill(hdc, w32.Rect{Left: 0, Top: hh - u.px(3), Right: rc.Right, Bottom: hh}, w32.RGB(20, 4, 3))

	// Arabic: logo on the right, title and subtitle to its left. English: the mirror.
	textLeft, textRight, align := u.px(20), rc.Right-u.px(28), uintptr(dtRight)
	if rtl() {
		logoX := rc.Right - u.px(22) - u.logo.w
		u.logo.draw(hdc, logoX, (hh-u.px(3)-u.logo.h)/2)
		if u.logo.bmp != 0 {
			textRight = logoX - u.px(16)
		}
	} else {
		align = dtLeft
		u.logo.draw(hdc, u.px(22), (hh-u.px(3)-u.logo.h)/2)
		textLeft = u.px(28)
		if u.logo.bmp != 0 {
			textLeft = u.px(22) + u.logo.w + u.px(16)
		}
		textRight = rc.Right - u.px(20)
	}
	w32.SetBkMode.Call(hdc, 1)
	old, _, _ := w32.SelectObject.Call(hdc, u.fontTitle)
	w32.SetTextColor.Call(hdc, colText)
	drawText(hdc, config.AppTitle, w32.Rect{Left: textLeft, Top: u.px(22), Right: textRight, Bottom: u.px(62)}, align)
	w32.SelectObject.Call(hdc, u.fontSub)
	w32.SetTextColor.Call(hdc, w32.RGB(245, 205, 202))
	sub := i18n.T("معالج التثبيت • الإصدار ") + config.Version + i18n.T(" • سرّع ألعابك وراقب الحرارة")
	drawText(hdc, sub, w32.Rect{Left: textLeft, Top: u.px(64), Right: textRight, Bottom: u.px(90)}, align|rtlFlags())
	w32.SelectObject.Call(hdc, old)

	// path box
	l, r := u.physical(28, 440)
	roundRect(hdc, w32.Rect{Left: l, Top: u.px(164), Right: r, Bottom: u.px(194)}, u.px(8), colSurface, colLine, max(1, u.px(1)))

	// progress bar, filling from the right
	if u.showBar {
		l, r := u.physical(28, 564)
		track := w32.Rect{Left: l, Top: u.px(barY), Right: r, Bottom: u.px(barY + barH)}
		roundRect(hdc, track, u.px(barH), w32.RGB(36, 36, 36), w32.RGB(36, 36, 36), 1)
		if u.pct > 0 {
			bar := track
			bar.Left = r - int32(float64(r-l)*float64(min(u.pct, 100))/100)
			if bar.Right-bar.Left < u.px(barH) {
				bar.Left = bar.Right - u.px(barH)
			}
			roundRect(hdc, bar, u.px(barH), colRed, colRed, 1)
		}
	}

	// footer separator
	fill(hdc, w32.Rect{Left: 0, Top: u.px(402), Right: rc.Right, Bottom: u.px(402) + max(1, u.px(1))}, w32.RGB(34, 34, 34))
}

func drawText(hdc uintptr, s string, rc w32.Rect, extra uintptr) {
	t, _ := syscall.UTF16FromString(s)
	w32.DrawTextW.Call(hdc, uintptr(unsafe.Pointer(&t[0])), uintptr(len(t)-1), uintptr(unsafe.Pointer(&rc)), dtSingle|dtNoPrefix|extra)
}

// drawItem paints the owner-drawn buttons and check boxes.
func (u *setupUI) drawItem(di *drawItemStruct) {
	hdc := di.HDC
	prevLayout, _, _ := procSetLayout.Call(hdc, 0)
	defer procSetLayout.Call(hdc, prevLayout)
	rc := di.RcItem
	disabled := di.ItemState&odsDisabled != 0
	pressed := di.ItemState&odsSelected != 0
	focus := di.ItemState&odsFocus != 0 && di.ItemState&odsNoFocusRec == 0
	text := windowText(di.HwndItem)
	fill(hdc, rc, colBg)
	w32.SetBkMode.Call(hdc, 1)

	switch di.HwndItem {
	case u.desktop, u.startup, u.pawn, u.launch:
		s := u.px(20)
		box := w32.Rect{Left: rc.Right - s - u.px(2), Top: (rc.Bottom - s) / 2}
		if !rtl() {
			box.Left = rc.Left + u.px(2)
		}
		box.Right, box.Bottom = box.Left+s, box.Top+s
		on := u.checked(di.HwndItem)
		switch {
		case on && disabled:
			roundRect(hdc, box, u.px(6), colRedOff, colRedOff, 1)
		case on:
			roundRect(hdc, box, u.px(6), colRed, colRed, 1)
		default:
			roundRect(hdc, box, u.px(6), w32.RGB(22, 22, 22), w32.RGB(96, 96, 96), max(1, u.px(1)))
		}
		if on {
			mark := colText
			if disabled {
				mark = w32.RGB(170, 140, 138)
			}
			pen, _, _ := w32.CreatePen.Call(0, uintptr(max(2, u.px(2))), mark)
			op, _, _ := w32.SelectObject.Call(hdc, pen)
			pt := func(fx, fy float64) (uintptr, uintptr) {
				return uintptr(box.Left + int32(fx*float64(s))), uintptr(box.Top + int32(fy*float64(s)))
			}
			x, y := pt(0.25, 0.52)
			procMoveToEx.Call(hdc, x, y, 0)
			x, y = pt(0.43, 0.70)
			procLineTo.Call(hdc, x, y)
			x, y = pt(0.76, 0.31)
			procLineTo.Call(hdc, x, y)
			w32.SelectObject.Call(hdc, op)
			w32.DeleteObject.Call(pen)
		}
		w32.SetTextColor.Call(hdc, map[bool]uintptr{false: colText, true: colDisabled}[disabled])
		old, _, _ := w32.SelectObject.Call(hdc, u.font)
		tr := w32.Rect{Left: rc.Left, Top: rc.Top, Right: box.Left - u.px(10), Bottom: rc.Bottom}
		align := uintptr(dtRight)
		if !rtl() {
			tr = w32.Rect{Left: box.Right + u.px(10), Top: rc.Top, Right: rc.Right, Bottom: rc.Bottom}
			align = dtLeft
		}
		drawText(hdc, text, tr, align|dtVCenter|rtlFlags()|dtEndEllips)
		w32.SelectObject.Call(hdc, old)
		if focus {
			fr := w32.Rect{Left: tr.Left, Top: rc.Bottom - max(1, u.px(1)), Right: tr.Right, Bottom: rc.Bottom}
			fill(hdc, fr, w32.RGB(90, 90, 90))
		}

	default: // push buttons
		primary := di.HwndItem == u.okBtn
		face, border, ink := w32.RGB(30, 30, 30), w32.RGB(62, 62, 62), colText
		if primary {
			face, border = colRed, colRed
			if pressed {
				face, border = colRedDown, colRedDown
			}
		} else if pressed {
			face = w32.RGB(44, 44, 44)
		}
		if disabled {
			ink = colDisabled
			if primary {
				face, border, ink = colRedOff, colRedOff, w32.RGB(175, 140, 138)
			} else {
				face, border = w32.RGB(22, 22, 22), w32.RGB(40, 40, 40)
			}
		}
		if focus && !primary {
			border = w32.RGB(150, 150, 150)
		}
		roundRect(hdc, rc, u.px(10), face, border, max(1, u.px(1)))
		if focus && primary {
			in := w32.Rect{Left: rc.Left + u.px(3), Top: rc.Top + u.px(3), Right: rc.Right - u.px(3), Bottom: rc.Bottom - u.px(3)}
			roundRect(hdc, in, u.px(8), face, w32.RGB(255, 170, 165), 1)
		}
		w32.SetTextColor.Call(hdc, ink)
		f := u.font
		if primary {
			f = u.fontBold
		}
		old, _, _ := w32.SelectObject.Call(hdc, f)
		drawText(hdc, text, rc, dtCenter|dtVCenter|rtlFlags())
		w32.SelectObject.Call(hdc, old)
	}
}

func (u *setupUI) browseFolder() {
	type browseInfo struct {
		Owner       uintptr
		Root        uintptr
		DisplayName *uint16
		Title       *uint16
		Flags       uint32
		Callback    uintptr
		LParam      uintptr
		Image       int32
	}
	buf := make([]uint16, windows.MAX_PATH)
	bi := browseInfo{Owner: u.hwnd, DisplayName: &buf[0], Title: w32.Str(i18n.T("اختار المجلد اللي تبي تثبت فيه البرنامج")), Flags: 0x1 | 0x40}
	pidl, _, _ := w32.SHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return
	}
	defer w32.CoTaskMemFree.Call(pidl)
	path := make([]uint16, windows.MAX_PATH)
	if r, _, _ := w32.SHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&path[0]))); r == 0 {
		return
	}
	dir := windows.UTF16ToString(path)
	if !strings.HasSuffix(strings.ToLower(dir), strings.ToLower(config.AppTitle)) {
		dir = filepath.Join(dir, config.AppTitle)
	}
	u.dir = dir
	setText(u.path, dir)
}

func (u *setupUI) setProgress(pct int, show bool) {
	u.pct, u.showBar = pct, show
	// invalidate the whole bar strip (rows are the same in any layout)
	rc := w32.Rect{Left: 0, Top: u.px(barY - 2), Right: u.px(clientW), Bottom: u.px(barY + barH + 2)}
	w32.InvalidateRect.Call(u.hwnd, uintptr(unsafe.Pointer(&rc)), 0)
}

func (u *setupUI) startInstall() {
	u.installing = true
	for _, h := range []uintptr{u.okBtn, u.cancelBtn, u.browse, u.desktop, u.startup, u.pawn, u.launch} {
		enable(h, false)
	}
	u.setProgress(0, true)
	opts := install.Options{
		Dir:              u.dir,
		DesktopShortcut:  u.checked(u.desktop),
		StartWithWindows: u.checked(u.startup),
		InstallPawnIO:    u.checked(u.pawn) && winsys.PawnIOVersion() == "",
	}
	go func() {
		runtime.LockOSThread() // COM (shortcuts) needs a stable thread
		files, err := payload()
		if err == nil {
			opts.Files = files
			err = install.Install(opts, func(pct int, text string) {
				u.mu.Lock()
				u.statusText = text
				u.mu.Unlock()
				w32.PostMessageW.Call(u.hwnd, wmProgress, uintptr(pct), 0)
			})
		}
		ok := uintptr(1)
		if err != nil {
			u.mu.Lock()
			u.errText = err.Error()
			u.mu.Unlock()
			ok = 0
		}
		w32.PostMessageW.Call(u.hwnd, wmDone, ok, 0)
	}()
}

func (u *setupUI) finish(ok bool) {
	u.installing = false
	if !ok {
		u.mu.Lock()
		msg := u.errText
		u.mu.Unlock()
		w32.MessageBox(u.hwnd, i18n.T("التثبيت ما كمل:\n")+msg, config.AppTitle, w32.MB_OK|w32.MB_ICONERROR)
		for _, h := range []uintptr{u.okBtn, u.cancelBtn, u.desktop, u.startup, u.launch} {
			enable(h, true)
		}
		if !u.upgrade {
			enable(u.browse, true)
		}
		u.setProgress(0, false)
		setText(u.status, "")
		return
	}
	u.done = true
	u.setProgress(100, true)
	setText(u.status, i18n.T("تم التثبيت ✓ — تلقى البرنامج في قائمة ابدأ")+map[bool]string{true: i18n.T(" وعلى سطح المكتب"), false: ""}[u.checked(u.desktop)])
	setText(u.okBtn, i18n.T("إنهاء"))
	w32.InvalidateRect.Call(u.okBtn, 0, 0)
	enable(u.okBtn, true)
	enable(u.launch, true)
	w32.SetFocus.Call(u.okBtn)
}

func (u *setupUI) launchApp() {
	exe := filepath.Join(u.dir, install.ExeName)
	cmd := exec.Command(exe)
	cmd.Dir = u.dir
	_ = cmd.Start()
}

var wndProc = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	u := ui
	switch msg {
	case w32.WM_PAINT:
		u.paint(hwnd)
		return 0
	case wmDrawItem:
		// lParam points at a DRAWITEMSTRUCT owned by the system
		u.drawItem(*(**drawItemStruct)(unsafe.Pointer(&lp)))
		return 1
	case w32.WM_CTLCOLORSTATIC, w32.WM_CTLCOLOREDIT:
		if lp == u.path {
			w32.SetBkColor.Call(wp, colSurface)
			w32.SetTextColor.Call(wp, colText)
			return u.surface
		}
		w32.SetBkColor.Call(wp, colBg)
		if lp == u.status {
			w32.SetTextColor.Call(wp, colMuted)
		} else {
			w32.SetTextColor.Call(wp, colText)
		}
		return u.bg
	case w32.WM_COMMAND:
		code := w32.HiWord(wp)
		if code != 0 && code != 5 { // BN_CLICKED, BN_DOUBLECLICKED
			break
		}
		switch h := lp; {
		case h != 0 && (h == u.desktop || h == u.startup || h == u.pawn || h == u.launch):
			if r, _, _ := procIsWindowEnable.Call(h); r != 0 {
				u.setCheck(h, !u.checked(h))
			}
			return 0
		}
		switch int(w32.LoWord(wp)) {
		case idBrowse:
			u.browseFolder()
		case w32.IDOK:
			if u.done {
				if u.checked(u.launch) {
					u.launchApp()
				}
				w32.DestroyWindow.Call(hwnd)
			} else if !u.installing {
				u.startInstall()
			}
		case 2: // IDCANCEL
			if !u.installing {
				w32.DestroyWindow.Call(hwnd)
			}
		}
		return 0
	case wmProgress:
		u.mu.Lock()
		text := u.statusText
		u.mu.Unlock()
		u.setProgress(int(wp), true)
		setText(u.status, text)
		return 0
	case wmDone:
		u.finish(wp == 1)
		return 0
	case w32.WM_CLOSE:
		if u.installing {
			return 0
		}
	case w32.WM_DESTROY:
		w32.PostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := w32.DefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
})

func runUI() {
	_ = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	icc := struct{ Size, ICC uint32 }{8, 0x4000} // ICC_STANDARD_CLASSES
	w32.InitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))

	ui.scale = 1
	if p := w32.User32.NewProc("GetDpiForSystem"); p.Find() == nil {
		if d, _, _ := p.Call(); d > 0 {
			ui.scale = float64(d) / 96
		}
	}
	ui.dir = install.InstalledDir()
	ui.upgrade = ui.dir != ""
	if ui.dir == "" {
		ui.dir = install.DefaultDir()
	}
	ui.bg, _, _ = w32.CreateSolidBrush.Call(colBg)
	ui.surface, _, _ = w32.CreateSolidBrush.Call(colSurface)
	ui.logo = loadLogo(ui.scale)
	big, _, _ := w32.LoadImageW.Call(w32.HInstance(), 2, 1, uintptr(ui.px(64)), uintptr(ui.px(64)), 0)
	ui.icon = big

	cls := w32.Str("SmileBoosterSetup")
	cursor, _, _ := w32.LoadCursorW.Call(0, 32512)
	small, _, _ := w32.LoadImageW.Call(w32.HInstance(), 2, 1, 16, 16, 0)
	wc := w32.WndClassEx{WndProc: wndProc, Instance: w32.HInstance(), Cursor: cursor,
		Background: ui.bg, ClassName: cls, Icon: big, IconSm: small}
	wc.Size = uint32(unsafe.Sizeof(wc))
	w32.RegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	style := uintptr(w32.WS_CAPTION | w32.WS_SYSMENU | w32.WS_MINIMIZEBOX | wsClipChildren)
	ex := uintptr(w32.WS_EX_CONTROLPARENT)
	if rtl() {
		ex |= w32.WS_EX_LAYOUTRTL
	}
	rc := w32.Rect{Right: ui.px(clientW), Bottom: ui.px(clientH)}
	w32.User32.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&rc)), style, 0, ex)
	w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
	sw, _, _ := w32.GetSystemMetrics.Call(0)
	sh, _, _ := w32.GetSystemMetrics.Call(1)
	x, y := (int32(sw)-w)/2, (int32(sh)-h)/2
	title := i18n.T("تثبيت ") + config.AppTitle
	if ui.upgrade {
		title = i18n.T("تحديث ") + config.AppTitle
	}
	ui.hwnd, _, _ = w32.CreateWindowExW.Call(ex, uintptr(unsafe.Pointer(cls)), w32.StrPtr(title), style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, w32.HInstance(), 0)
	w32.BrandTitleBar(ui.hwnd)
	ui.build()
	w32.ShowWindow.Call(ui.hwnd, w32.SW_SHOW)
	w32.UpdateWindow.Call(ui.hwnd)
	w32.SetForegroundWindow.Call(ui.hwnd)

	var msg w32.Msg
	for {
		r, _, _ := w32.GetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := w32.IsDialogMessageW.Call(ui.hwnd, uintptr(unsafe.Pointer(&msg))); d != 0 {
			continue
		}
		w32.TranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		w32.DispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func main() {
	config.OpenLog(config.Dir())
	i18n.SetLang(config.SavedLang(config.Dir())) // English unless the user picked Arabic in the app
	for _, a := range os.Args[1:] {
		// started by the program's own updater: keep every choice made at the
		// first install, then open the program again
		if a == "--update" {
			files, err := payload()
			if err == nil {
				dir := install.InstalledDir()
				if dir == "" {
					dir = install.DefaultDir()
				}
				err = install.Install(install.Options{Dir: dir, DesktopShortcut: install.HasDesktopShortcut(),
					StartWithWindows: winsys.TaskExists(winsys.StartupTask), InstallPawnIO: true, Files: files}, func(int, string) {})
			}
			if err != nil {
				config.Logf("update: %v", err)
			}
			winsys.RunTask(winsys.LaunchTask)
			if err != nil {
				os.Exit(1)
			}
			return
		}
		if strings.EqualFold(a, "/S") || a == "--silent" {
			files, err := payload()
			if err == nil {
				err = install.Install(install.Options{Dir: install.DefaultDir(), DesktopShortcut: true,
					InstallPawnIO: true, Files: files}, func(int, string) {})
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
	}
	runUI()
}
