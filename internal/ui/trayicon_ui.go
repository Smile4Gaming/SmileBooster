//go:build windows

package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
	"time"
	"unsafe"

	"gamebooster/internal/w32"
)

// The tray icon shows the program's state with a coloured dot: green when
// ready, red while recording (or keeping an instant replay), yellow while the
// scheduled maintenance runs.

var (
	procCreateIconIndirect = w32.User32.NewProc("CreateIconIndirect")
	procCreateDIBSection   = w32.Gdi32.NewProc("CreateDIBSection")
	procCreateBitmap       = w32.Gdi32.NewProc("CreateBitmap")
)

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

// stateIcon makes a 32x32 icon: the logo with a dot in the corner.
func stateIcon(logo image.Image, dot color.RGBA) uintptr {
	const n = 32
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	b := logo.Bounds()
	for y := 0; y < n; y++ { // box-filter the logo down to 32 px
		for x := 0; x < n; x++ {
			var r, g, bl, a, cnt float64
			x0, x1 := b.Min.X+x*b.Dx()/n, b.Min.X+(x+1)*b.Dx()/n
			y0, y1 := b.Min.Y+y*b.Dy()/n, b.Min.Y+(y+1)*b.Dy()/n
			for yy := y0; yy < y1; yy += 2 {
				for xx := x0; xx < x1; xx += 2 {
					cr, cg, cb, ca := logo.At(xx, yy).RGBA()
					r, g, bl, a, cnt = r+float64(cr), g+float64(cg), bl+float64(cb), a+float64(ca), cnt+1
				}
			}
			if cnt > 0 {
				img.Set(x, y, color.RGBA64{uint16(r / cnt), uint16(g / cnt), uint16(bl / cnt), uint16(a / cnt)})
			}
		}
	}
	// the dot, with a dark ring so it shows on any taskbar
	cx, cy, rad := 24.5, 24.5, 7.5
	for y := 14; y < n; y++ {
		for x := 14; x < n; x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			switch {
			case d <= rad-1.6:
				img.Set(x, y, dot)
			case d <= rad:
				img.Set(x, y, color.RGBA{10, 3, 6, 255})
			}
		}
	}
	// 32-bit top-down DIB with alpha (Windows uses premultiplied-free BGRA here)
	type bih struct {
		Size          uint32
		Width, Height int32
		Planes        uint16
		BitCount      uint16
		Compression   uint32
		SizeImage     uint32
		XPels, YPels  int32
		ClrUsed       uint32
		ClrImportant  uint32
	}
	h := bih{Size: uint32(unsafe.Sizeof(bih{})), Width: n, Height: -n, Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	color32, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&h)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if color32 == 0 || bits == nil {
		return 0
	}
	px := unsafe.Slice((*byte)(bits), n*n*4)
	for i := 0; i < n*n; i++ {
		px[i*4], px[i*4+1], px[i*4+2], px[i*4+3] = img.Pix[i*4+2], img.Pix[i*4+1], img.Pix[i*4], img.Pix[i*4+3]
	}
	mask, _, _ := procCreateBitmap.Call(n, n, 1, 1, 0)
	ii := iconInfo{FIcon: 1, HbmMask: mask, HbmColor: color32}
	hi, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	w32.DeleteObject.Call(color32)
	w32.DeleteObject.Call(mask)
	return hi
}

var stateIcons struct {
	once  sync.Once
	icons map[string]uintptr
}

func trayIcons() map[string]uintptr {
	stateIcons.once.Do(func() {
		stateIcons.icons = map[string]uintptr{}
		logo, err := png.Decode(bytes.NewReader(logoPNG))
		if err != nil {
			return
		}
		for name, c := range map[string]color.RGBA{
			"ready": {46, 204, 113, 255}, "rec": {255, 43, 63, 255}, "maint": {255, 196, 0, 255},
		} {
			if h := stateIcon(logo, c); h != 0 {
				stateIcons.icons[name] = h
			}
		}
	})
	return stateIcons.icons
}

// SetIcon changes the tray icon.
func (t *Tray) SetIcon(icon uintptr) {
	if icon == 0 || icon == t.icon {
		return
	}
	t.icon = icon
	d := t.data(nifIcon)
	w32.ShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&d)))
}

// trayState picks the dot colour from what the program is doing.
func (a *App) trayState() {
	if a.tray == nil {
		return
	}
	state := "ready"
	switch {
	case (a.rec != nil && a.rec.Active()) || (a.replay != nil && a.replay.rec.Active()):
		state = "rec"
	case a.maintRunning():
		state = "maint"
	}
	if h := trayIcons()[state]; h != 0 {
		a.wv.Dispatch(func() { a.tray.SetIcon(h) })
	}
}

func (a *App) maintRunning() bool { return maintBusy.Load() }

// trayLoop keeps the dot up to date.
func (a *App) trayLoop() {
	for !a.quitting.Load() {
		a.trayState()
		time.Sleep(1500 * time.Millisecond)
	}
}
