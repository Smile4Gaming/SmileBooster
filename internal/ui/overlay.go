//go:build windows

package ui

import (
	"fmt"
	"gamebooster/internal/i18n"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"gamebooster/internal/config"
	"gamebooster/internal/sensors"
	"gamebooster/internal/w32"
)

// Overlay is the small floating window with CPU / GPU / RAM.
type Overlay struct {
	hwnd     uintptr
	store    *config.Store
	mu       sync.Mutex
	reading  sensors.Reading
	active   bool
	visible  bool
	flags    string
	onMenu   func(cmd int)
	moveMode bool  // "reposition" mode: temporarily grabbable so it can be dragged across screens
	dragging bool  // left button held during move mode
	dragDX   int32 // cursor offset from the window's top-left while dragging
	dragDY   int32
	rec      string // "● REC 01:23" while recording, "" otherwise
}

const (
	wmOverlayUpdate = w32.WM_APP + 1
	wmNCRButtonUp   = 0x00A5
	overlayTimerID  = 7
)

var overlayInstance *Overlay

var overlayProc = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	o := overlayInstance
	if o == nil {
		r, _, _ := w32.DefWindowProcW.Call(hwnd, msg, wp, lp)
		return r
	}
	switch msg {
	case w32.WM_PAINT:
		o.paint(hwnd)
		return 0
	case w32.WM_ERASEBKGND:
		return 1
	case w32.WM_NCHITTEST:
		if o.moveMode {
			return w32.HTCLIENT // in move mode we handle the drag ourselves (works even with click-through on)
		}
		if o.store.Get().OverlayLocked {
			return w32.HTCLIENT // locked: not draggable
		}
		return w32.HTCAPTION
	case w32.WM_LBUTTONDOWN:
		if o.moveMode {
			var pt w32.Point
			w32.GetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			var rc w32.Rect
			w32.GetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			o.dragDX, o.dragDY = pt.X-rc.Left, pt.Y-rc.Top
			o.dragging = true
			w32.SetCapture.Call(hwnd)
			return 0
		}
	case w32.WM_MOUSEMOVE:
		if o.moveMode && o.dragging {
			var pt w32.Point
			w32.GetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			// absolute virtual-desktop coordinates: moves freely onto any monitor, left or right
			w32.SetWindowPos.Call(hwnd, 0, uintptr(int32(pt.X-o.dragDX)), uintptr(int32(pt.Y-o.dragDY)),
				0, 0, w32.SWP_NOSIZE|w32.SWP_NOZORDER|w32.SWP_NOACTIVATE)
			return 0
		}
	case w32.WM_LBUTTONUP:
		if o.moveMode && o.dragging {
			o.dragging = false
			w32.ReleaseCapture.Call()
			o.exitMoveMode()
			return 0
		}
	case w32.WM_EXITSIZEMOVE:
		var rc w32.Rect
		w32.GetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		o.store.Update(func(s *config.Settings) { s.OverlayX, s.OverlayY = int(rc.Left), int(rc.Top) })
		return 0
	case wmNCRButtonUp, w32.WM_RBUTTONUP:
		if o.moveMode {
			o.exitMoveMode() // right-click also finishes positioning
			return 0
		}
		o.contextMenu()
		return 0
	case wmOverlayUpdate:
		w32.InvalidateRect.Call(hwnd, 0, 0)
		return 0
	case w32.WM_TIMER:
		o.reassertLayer()
		return 0
	case w32.WM_DPICHANGED:
		o.Refresh()
		return 0
	}
	r, _, _ := w32.DefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
})

// NewOverlay creates the window (call on the UI thread).
func NewOverlay(store *config.Store, onMenu func(cmd int)) *Overlay {
	o := &Overlay{store: store, onMenu: onMenu}
	overlayInstance = o
	cls := w32.Str("SmileBoosterOverlay")
	cursor, _, _ := w32.LoadCursorW.Call(0, 32512) // IDC_ARROW
	wc := w32.WndClassEx{
		WndProc:   overlayProc,
		Instance:  w32.HInstance(),
		Cursor:    cursor,
		ClassName: cls,
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	w32.RegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	s := store.Get()
	// keep the saved position on a visible monitor (it may have been unplugged
	// or rearranged since) so the overlay is never stranded off every screen
	ow, oh := o.size()
	nx, ny := clampOverlayPos(int32(s.OverlayX), int32(s.OverlayY), ow, oh)
	if int(nx) != s.OverlayX || int(ny) != s.OverlayY {
		store.Update(func(x *config.Settings) { x.OverlayX, x.OverlayY = int(nx), int(ny) })
		s = store.Get()
	}
	ex := uintptr(w32.WS_EX_LAYERED | w32.WS_EX_TOOLWINDOW | w32.WS_EX_NOACTIVATE)
	o.hwnd, _, _ = w32.CreateWindowExW.Call(ex, uintptr(unsafe.Pointer(cls)), w32.StrPtr("Smile Booster Overlay"),
		w32.WS_POPUP, uintptr(int32(s.OverlayX)), uintptr(int32(s.OverlayY)), 180, 110, 0, 0, w32.HInstance(), 0)
	w32.SetTimer.Call(o.hwnd, overlayTimerID, 1500, 0)
	o.Refresh()
	return o
}

func (o *Overlay) dpiScale() float64 {
	dpi := uintptr(96)
	if w32.GetDpiForWindow.Find() == nil {
		if d, _, _ := w32.GetDpiForWindow.Call(o.hwnd); d != 0 {
			dpi = d
		}
	}
	return float64(dpi) / 96
}

func (o *Overlay) scale() float64 { return o.store.Get().OverlayScale * o.dpiScale() }

func (o *Overlay) rows() []string {
	s := o.store.Get()
	rows := []string{"cpu", "gpu"}
	if s.OverlayShowRAM {
		rows = append(rows, "ram")
	}
	if s.OverlayShowFPS {
		rows = append(rows, "fps")
	}
	return rows
}

func (o *Overlay) size() (int32, int32) {
	s := o.store.Get()
	sc := o.scale()
	n := float64(len(o.rows()))
	if s.OverlayHorizontal {
		seg := 84.0
		if s.OverlayShowLoad {
			seg = 122
		}
		return int32(16*sc + seg*sc*n), int32(36 * sc)
	}
	w := 132.0
	if s.OverlayShowLoad {
		w = 180
	}
	return int32(w * sc), int32((30 + 26*n) * sc)
}

// Refresh applies every overlay setting (size, layer, click-through, opacity, visibility).
func (o *Overlay) Refresh() {
	if o.hwnd == 0 {
		return
	}
	s := o.store.Get()
	ex := uintptr(w32.WS_EX_LAYERED | w32.WS_EX_TOOLWINDOW | w32.WS_EX_NOACTIVATE)
	if s.OverlayClickThrough {
		ex |= w32.WS_EX_TRANSPARENT
	}
	if s.OverlayLayer == "top" {
		ex |= w32.WS_EX_TOPMOST
	}
	exStyle := w32.GWL_EXSTYLE
	w32.SetWindowLongPtrW.Call(o.hwnd, uintptr(exStyle), ex)
	alpha := uintptr(s.OverlayOpacity * 255)
	w32.SetLayeredWindowAttributes.Call(o.hwnd, 0, alpha, w32.LWA_ALPHA)
	w, h := o.size()
	w32.SetWindowPos.Call(o.hwnd, 0, 0, 0, uintptr(w), uintptr(h),
		w32.SWP_NOMOVE|w32.SWP_NOZORDER|w32.SWP_NOACTIVATE|w32.SWP_FRAMECHANGED)
	radius := uintptr(int32(10 * o.scale()))
	rgn, _, _ := w32.CreateRoundRectRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), radius, radius)
	w32.SetWindowRgn.Call(o.hwnd, rgn, 1) // the system owns rgn now
	o.reassertLayer()
	o.UpdateVisibility(o.active)
	w32.InvalidateRect.Call(o.hwnd, 0, 0)
}

func (o *Overlay) reassertLayer() {
	if !o.visible {
		return
	}
	var after uintptr
	switch o.store.Get().OverlayLayer {
	case "top":
		after = w32.HWND_TOPMOST
	case "bottom":
		after = w32.HWND_BOTTOM
	default:
		after = w32.HWND_NOTOPMOST
	}
	w32.SetWindowPos.Call(o.hwnd, after, 0, 0, 0, 0, w32.SWP_NOMOVE|w32.SWP_NOSIZE|w32.SWP_NOACTIVATE)
}

// UpdateVisibility shows or hides the overlay (UI thread).
func (o *Overlay) UpdateVisibility(gameActive bool) {
	o.active = gameActive
	s := o.store.Get()
	want := s.OverlayEnabled && (s.OverlayMode == "always" || gameActive)
	if want && !o.visible {
		w32.ShowWindow.Call(o.hwnd, w32.SW_SHOWNOACTIVATE)
		o.visible = true
		o.reassertLayer()
	} else if !want && o.visible {
		w32.ShowWindow.Call(o.hwnd, w32.SW_HIDE)
		o.visible = false
	}
	w32.InvalidateRect.Call(o.hwnd, 0, 0)
}

// SetReading stores a new sample (any thread).
func (o *Overlay) SetReading(r sensors.Reading) {
	o.mu.Lock()
	o.reading = r
	o.mu.Unlock()
	w32.PostMessageW.Call(o.hwnd, wmOverlayUpdate, 0, 0)
}

// SetRec shows the recording indicator ("" hides it). Any thread.
func (o *Overlay) SetRec(text string) {
	o.mu.Lock()
	changed := o.rec != text
	o.rec = text
	o.mu.Unlock()
	if changed {
		w32.PostMessageW.Call(o.hwnd, wmOverlayUpdate, 0, 0)
	}
}

// ResetPosition moves the overlay back to the top-left corner.
func (o *Overlay) ResetPosition() {
	o.store.Update(func(s *config.Settings) { s.OverlayX, s.OverlayY = 40, 40 })
	w32.SetWindowPos.Call(o.hwnd, 0, 40, 40, 0, 0, w32.SWP_NOSIZE|w32.SWP_NOZORDER|w32.SWP_NOACTIVATE)
}

// clampOverlayPos keeps (x,y) on the nearest visible monitor's work area so a
// window of size w×h can never end up stranded off-screen after a monitor change.
func clampOverlayPos(x, y, w, h int32) (int32, int32) {
	pt := uintptr(uint32(x+10)) | uintptr(uint32(y+10))<<32
	mon, _, _ := w32.MonitorFromPoint.Call(pt, w32.MONITOR_DEFAULTTONEAREST)
	if mon == 0 {
		return 40, 40
	}
	var mi w32.MonitorInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	if r, _, _ := w32.GetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return 40, 40
	}
	wr := mi.Work
	if x+w > wr.Right {
		x = wr.Right - w
	}
	if y+h > wr.Bottom {
		y = wr.Bottom - h
	}
	if x < wr.Left {
		x = wr.Left
	}
	if y < wr.Top {
		y = wr.Top
	}
	return x, y
}

// ToggleMove enters or leaves reposition mode (from the app button or a hotkey).
func (o *Overlay) ToggleMove() {
	if o.moveMode {
		o.exitMoveMode()
	} else {
		o.EnterMoveMode()
	}
}

// EnterMoveMode makes the overlay visible and grabbable so it can be dragged onto
// any monitor, even while click-through or lock are on. It also switches the
// overlay on so it stays visible after positioning.
func (o *Overlay) EnterMoveMode() {
	if o.hwnd == 0 {
		return
	}
	o.store.Update(func(s *config.Settings) {
		s.OverlayEnabled = true
		if s.OverlayMode == "game" && !o.active {
			s.OverlayMode = "always"
		}
	})
	o.moveMode = true
	o.dragging = false
	ex := uintptr(w32.WS_EX_LAYERED | w32.WS_EX_TOOLWINDOW | w32.WS_EX_TOPMOST) // grabbable + on top, no click-through
	gwl := w32.GWL_EXSTYLE
	w32.SetWindowLongPtrW.Call(o.hwnd, uintptr(gwl), ex)
	w32.SetLayeredWindowAttributes.Call(o.hwnd, 0, 255, w32.LWA_ALPHA)
	w32.ShowWindow.Call(o.hwnd, w32.SW_SHOWNOACTIVATE)
	o.visible = true
	w32.SetWindowPos.Call(o.hwnd, w32.HWND_TOPMOST, 0, 0, 0, 0, w32.SWP_NOMOVE|w32.SWP_NOSIZE|w32.SWP_NOACTIVATE)
	w32.InvalidateRect.Call(o.hwnd, 0, 0)
	if o.onMenu != nil {
		o.onMenu(0)
	}
}

// exitMoveMode saves the position and restores the normal settings-driven style.
func (o *Overlay) exitMoveMode() {
	if !o.moveMode {
		return
	}
	o.moveMode = false
	o.dragging = false
	var rc w32.Rect
	w32.GetWindowRect.Call(o.hwnd, uintptr(unsafe.Pointer(&rc)))
	o.store.Update(func(s *config.Settings) { s.OverlayX, s.OverlayY = int(rc.Left), int(rc.Top) })
	o.Refresh()
	if o.onMenu != nil {
		o.onMenu(0)
	}
}

// ---------------------------------------------------------------- painting

// tone is how a reading is lit on the overlay (neon look).
type tone int

const (
	toneOff tone = iota // no reading
	toneOK
	toneWarn
	toneHot
)

func toneFor(v *float64, warn, hot float64) tone {
	switch {
	case v == nil:
		return toneOff
	case *v >= hot:
		return toneHot
	case *v >= warn:
		return toneWarn
	default:
		return toneOK
	}
}

func fmtTemp(v *float64) string {
	if v == nil {
		return "--"
	}
	return fmt.Sprintf("%.0f°C", *v)
}

func fmtPct(v *float64) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%.0f%%", *v)
}

// toneForFPS lights the frame rate: normal when smooth, amber when low, hot when very
// low. Higher is better, the opposite of temperature.
func toneForFPS(v *float64) tone {
	switch {
	case v == nil:
		return toneOff
	case *v >= 55:
		return toneOK
	case *v >= 30:
		return toneWarn
	default:
		return toneHot
	}
}

func fmtFPS(v *float64) string {
	if v == nil {
		return "--"
	}
	return fmt.Sprintf("%.0f", *v)
}

func makeFont(px int32, weight int32) uintptr { return makeFontFace(px, weight, "Segoe UI") }

func makeFontFace(px int32, weight int32, face string) uintptr {
	f, _, _ := w32.CreateFontW.Call(uintptr(-px), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, w32.StrPtr(face))
	return f // CLEARTYPE_QUALITY = 5
}

// neonFace is the app's number font (Tektur), loaded for this process only.
const neonFace = "Tektur Medium"

var neonFontOnce sync.Once

func loadNeonFont() {
	neonFontOnce.Do(func() {
		var n uint32
		w32.AddFontMemResourceEx.Call(uintptr(unsafe.Pointer(&fontTTF[0])), uintptr(len(fontTTF)), 0, uintptr(unsafe.Pointer(&n)))
	})
}

// neonColors returns the core, glow and haze colours for a tone. When blink is set a
// hot reading uses its dimmer glow, so it pulses once a second.
func neonColors(t tone, blink bool) (core, glow, haze uintptr) {
	switch t {
	case toneHot:
		if blink {
			return w32.RGB(255, 210, 214), w32.RGB(170, 10, 26), w32.RGB(60, 0, 8)
		}
		return w32.RGB(255, 255, 255), w32.RGB(255, 24, 44), w32.RGB(140, 0, 16)
	case toneWarn:
		return w32.RGB(255, 242, 220), w32.RGB(255, 170, 60), w32.RGB(92, 50, 8)
	case toneOK:
		return w32.RGB(255, 232, 235), w32.RGB(255, 43, 63), w32.RGB(84, 6, 14)
	}
	return w32.RGB(120, 110, 112), 0, 0
}

// neonText draws text like a lit neon tube: a soft red haze, a glow, then a bright core.
func neonText(hdc uintptr, text string, rc w32.Rect, flags uintptr, t tone, spread int32, blink bool) {
	core, glow, haze := neonColors(t, blink)
	if t != toneOff && spread > 0 {
		shift := func(dx, dy int32) w32.Rect {
			return w32.Rect{Left: rc.Left + dx, Top: rc.Top + dy, Right: rc.Right + dx, Bottom: rc.Bottom + dy}
		}
		w32.SetTextColor.Call(hdc, haze)
		for _, d := range [][2]int32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
			drawText(hdc, text, shift(d[0]*spread, d[1]*spread), flags)
		}
		w32.SetTextColor.Call(hdc, glow)
		for _, d := range [][2]int32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			drawText(hdc, text, shift(d[0], d[1]), flags)
		}
	}
	w32.SetTextColor.Call(hdc, core)
	drawText(hdc, text, rc, flags)
}

func drawText(hdc uintptr, text string, rc w32.Rect, flags uintptr) {
	u, _ := syscall.UTF16FromString(text)
	w32.DrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&rc)), flags)
}

const (
	dtLeft       = 0x0
	dtRight      = 0x2
	dtVCenter    = 0x4
	dtSingleLine = 0x20
	dtNoPrefix   = 0x800
)

func (o *Overlay) paint(hwnd uintptr) {
	var ps w32.PaintStruct
	hdc, _, _ := w32.BeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer w32.EndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	var rc w32.Rect
	w32.GetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := rc.Right, rc.Bottom

	mem, _, _ := w32.CreateCompatibleDC.Call(hdc)
	bmp, _, _ := w32.CreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	oldBmp, _, _ := w32.SelectObject.Call(mem, bmp)
	defer func() {
		w32.BitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, 0x00CC0020) // SRCCOPY
		w32.SelectObject.Call(mem, oldBmp)
		w32.DeleteObject.Call(bmp)
		w32.DeleteDC.Call(mem)
	}()

	s := o.store.Get()
	o.mu.Lock()
	r := o.reading
	rec := o.rec
	o.mu.Unlock()
	sc := o.scale()
	px := func(v float64) int32 { return int32(v * sc) }

	loadNeonFont()
	blink := time.Now().Unix()%2 == 1
	bg, _, _ := w32.CreateSolidBrush.Call(w32.RGB(2, 0, 1))
	w32.FillRect.Call(mem, uintptr(unsafe.Pointer(&rc)), bg)
	w32.DeleteObject.Call(bg)
	// border
	borderColor := w32.RGB(70, 18, 26)
	if o.active {
		borderColor = w32.RGB(255, 43, 63)
	}
	pen, _, _ := w32.CreatePen.Call(0, uintptr(max32(1, px(1.2))), borderColor)
	oldPen, _, _ := w32.SelectObject.Call(mem, pen)
	hollow, _, _ := w32.GetStockObject.Call(5) // NULL_BRUSH
	oldBrush, _, _ := w32.SelectObject.Call(mem, hollow)
	w32.RoundRect.Call(mem, 0, 0, uintptr(w), uintptr(h), uintptr(px(10)), uintptr(px(10)))
	w32.SelectObject.Call(mem, oldBrush)
	w32.SelectObject.Call(mem, oldPen)
	w32.DeleteObject.Call(pen)
	if o.moveMode { // bright frame so it's obvious it can be grabbed and dragged
		mpen, _, _ := w32.CreatePen.Call(0, uintptr(max32(2, px(2.5))), w32.RGB(255, 255, 255))
		op, _, _ := w32.SelectObject.Call(mem, mpen)
		ob, _, _ := w32.SelectObject.Call(mem, hollow)
		w32.RoundRect.Call(mem, uintptr(px(1.5)), uintptr(px(1.5)), uintptr(w-px(1.5)), uintptr(h-px(1.5)), uintptr(px(10)), uintptr(px(10)))
		w32.SelectObject.Call(mem, ob)
		w32.SelectObject.Call(mem, op)
		w32.DeleteObject.Call(mpen)
	}

	w32.SetBkMode.Call(mem, 1) // TRANSPARENT
	labelFont := makeFontFace(px(11), 400, neonFace)
	valueFont := makeFontFace(px(17), 400, neonFace)
	smallFont := makeFont(px(12), 600)
	headFont := makeFontFace(px(10), 400, neonFace)
	moveFont := makeFont(px(10), 700)
	defer func() {
		for _, f := range []uintptr{labelFont, valueFont, smallFont, headFont, moveFont} {
			w32.DeleteObject.Call(f)
		}
	}()
	muted := w32.RGB(170, 150, 154)
	white := w32.RGB(215, 205, 207)

	type row struct {
		label, main, extra string
		tone               tone
	}
	build := func(k string) row {
		switch k {
		case "cpu":
			return row{"CPU", fmtTemp(r.CPUTemp), fmtPct(r.CPULoad), toneFor(r.CPUTemp, s.TempWarnCPU, s.TempHotCPU)}
		case "gpu":
			return row{"GPU", fmtTemp(r.GPUTemp), fmtPct(r.GPULoad), toneFor(r.GPUTemp, s.TempWarnGPU, s.TempHotGPU)}
		case "fps":
			return row{"FPS", fmtFPS(r.FPS), "", toneForFPS(r.FPS)}
		}
		main := "--"
		if r.RAMUsedGB != nil {
			main = fmt.Sprintf("%.1fG", *r.RAMUsedGB)
		}
		return row{"RAM", main, fmtPct(r.RAMPercent), toneFor(r.RAMPercent, 80, 92)}
	}

	if s.OverlayHorizontal {
		seg := 84.0
		if s.OverlayShowLoad {
			seg = 122
		}
		if rec != "" { // a red recording dot in the left margin
			dot, _, _ := w32.CreateSolidBrush.Call(w32.RGB(255, 40, 40))
			nopen, _, _ := w32.GetStockObject.Call(8) // NULL_PEN
			ob, _, _ := w32.SelectObject.Call(mem, dot)
			op, _, _ := w32.SelectObject.Call(mem, nopen)
			cy := h / 2
			w32.Ellipse.Call(mem, uintptr(px(2)), uintptr(cy-px(3)), uintptr(px(8)), uintptr(cy+px(3)))
			w32.SelectObject.Call(mem, op)
			w32.SelectObject.Call(mem, ob)
			w32.DeleteObject.Call(dot)
		}
		x := 10.0
		for _, k := range o.rows() {
			rw := build(k)
			w32.SelectObject.Call(mem, labelFont)
			w32.SetTextColor.Call(mem, muted)
			drawText(mem, rw.label, w32.Rect{Left: px(x), Top: 0, Right: px(x + 34), Bottom: h}, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
			w32.SelectObject.Call(mem, valueFont)
			neonText(mem, rw.main, w32.Rect{Left: px(x + 34), Top: 0, Right: px(x + 92), Bottom: h}, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix, rw.tone, max32(1, px(1.6)), blink)
			if s.OverlayShowLoad && rw.extra != "" {
				w32.SelectObject.Call(mem, smallFont)
				w32.SetTextColor.Call(mem, white)
				drawText(mem, rw.extra, w32.Rect{Left: px(x + 88), Top: 0, Right: px(x + seg), Bottom: h}, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
			}
			x += seg
		}
		return
	}

	w32.SelectObject.Call(mem, headFont)
	head := "SMILE BOOSTER"
	headRect := w32.Rect{Left: px(12), Top: px(5), Right: w - px(8), Bottom: px(24)}
	headFlags := uintptr(dtLeft | dtVCenter | dtSingleLine | dtNoPrefix)
	switch {
	case o.moveMode:
		w32.SelectObject.Call(mem, moveFont)
		w32.SetTextColor.Call(mem, w32.RGB(255, 255, 255))
		drawText(mem, i18n.T("✥ اسحبني لأي شاشة"), headRect, headFlags)
	case rec != "":
		w32.SelectObject.Call(mem, moveFont)
		neonText(mem, rec, headRect, headFlags, toneHot, 1, false)
	case o.active:
		neonText(mem, "● GAME MODE", headRect, headFlags, toneOK, 1, false)
	default:
		w32.SetTextColor.Call(mem, muted)
		drawText(mem, head, headRect, headFlags)
	}
	y := 26.0
	for _, k := range o.rows() {
		rw := build(k)
		top, bottom := px(y), px(y+26)
		w32.SelectObject.Call(mem, labelFont)
		w32.SetTextColor.Call(mem, muted)
		drawText(mem, rw.label, w32.Rect{Left: px(12), Top: top, Right: px(52), Bottom: bottom}, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
		w32.SelectObject.Call(mem, valueFont)
		neonText(mem, rw.main, w32.Rect{Left: px(52), Top: top, Right: px(128), Bottom: bottom}, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix, rw.tone, max32(1, px(1.6)), blink)
		if s.OverlayShowLoad && rw.extra != "" {
			w32.SelectObject.Call(mem, smallFont)
			w32.SetTextColor.Call(mem, white)
			drawText(mem, rw.extra, w32.Rect{Left: w - px(58), Top: top, Right: w - px(10), Bottom: bottom}, dtRight|dtVCenter|dtSingleLine|dtNoPrefix)
		}
		y += 26
	}
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

// ---------------------------------------------------------------- right-click menu

const (
	menuLock = 101 + iota
	menuTop
	menuBottom
	menuNormal
	menuHorizontal
	menuHide
	menuClickThrough
)

func (o *Overlay) contextMenu() {
	s := o.store.Get()
	m, _, _ := w32.CreatePopupMenu.Call()
	defer w32.DestroyMenu.Call(m)
	add := func(id int, text string, checked bool) {
		flags := uintptr(0)
		if checked {
			flags |= 0x8 // MF_CHECKED
		}
		w32.AppendMenuW.Call(m, flags, uintptr(id), w32.StrPtr(text))
	}
	add(menuLock, i18n.T("تثبيت المكان"), s.OverlayLocked)
	add(menuClickThrough, i18n.T("الماوس يعدّي من خلالها"), s.OverlayClickThrough)
	w32.AppendMenuW.Call(m, 0x800, 0, 0) // separator
	add(menuTop, i18n.T("فوق كل البرامج"), s.OverlayLayer == "top")
	add(menuBottom, i18n.T("خلف البرامج"), s.OverlayLayer == "bottom")
	add(menuNormal, i18n.T("عادي"), s.OverlayLayer == "normal")
	w32.AppendMenuW.Call(m, 0x800, 0, 0)
	add(menuHorizontal, i18n.T("عرض أفقي"), s.OverlayHorizontal)
	add(menuHide, i18n.T("إخفاء النافذة العائمة"), false)
	var pt w32.Point
	w32.GetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	w32.SetForegroundWindow.Call(o.hwnd)
	cmd, _, _ := w32.TrackPopupMenu.Call(m, 0x0100|0x0080|0x0008, // TPM_RETURNCMD | TPM_NONOTIFY | TPM_RIGHTALIGN
		uintptr(pt.X), uintptr(pt.Y), 0, o.hwnd, 0)
	w32.PostMessageW.Call(o.hwnd, 0, 0, 0)
	switch int(cmd) {
	case menuLock:
		o.store.Update(func(x *config.Settings) { x.OverlayLocked = !x.OverlayLocked })
	case menuClickThrough:
		o.store.Update(func(x *config.Settings) { x.OverlayClickThrough = !x.OverlayClickThrough })
	case menuTop:
		o.store.Update(func(x *config.Settings) { x.OverlayLayer = "top" })
	case menuBottom:
		o.store.Update(func(x *config.Settings) { x.OverlayLayer = "bottom" })
	case menuNormal:
		o.store.Update(func(x *config.Settings) { x.OverlayLayer = "normal" })
	case menuHorizontal:
		o.store.Update(func(x *config.Settings) { x.OverlayHorizontal = !x.OverlayHorizontal })
	case menuHide:
		o.store.Update(func(x *config.Settings) { x.OverlayEnabled = false })
	default:
		return
	}
	o.Refresh()
	if o.onMenu != nil {
		o.onMenu(int(cmd))
	}
}
