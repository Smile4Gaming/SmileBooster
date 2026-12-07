//go:build windows

package ui

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"sync/atomic"
	"time"
	"unsafe"

	"gamebooster/internal/recorder"
	"gamebooster/internal/w32"
)

var (
	procGetDC             = w32.User32.NewProc("GetDC")
	procReleaseDC         = w32.User32.NewProc("ReleaseDC")
	procStretchBlt        = w32.Gdi32.NewProc("StretchBlt")
	procSetStretchBltMode = w32.Gdi32.NewProc("SetStretchBltMode")
	procGetDIBits         = w32.Gdi32.NewProc("GetDIBits")
)

type bitmapInfoHeader struct {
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

// screenShot takes a small picture of one screen (for the preview on the
// Recording page). Exclusive full-screen games may show as black here; the
// recording itself is not affected.
func screenShot(m recorder.Monitor, width int) ([]byte, bool) {
	if m.W <= 0 || m.H <= 0 {
		return nil, false
	}
	h := width * m.H / m.W
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return nil, false
	}
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := w32.CreateCompatibleDC.Call(screen)
	if mem == 0 {
		return nil, false
	}
	defer w32.DeleteDC.Call(mem)
	bmp, _, _ := w32.CreateCompatibleBitmap.Call(screen, uintptr(width), uintptr(h))
	if bmp == 0 {
		return nil, false
	}
	defer w32.DeleteObject.Call(bmp)
	old, _, _ := w32.SelectObject.Call(mem, bmp)
	procSetStretchBltMode.Call(mem, 4) // HALFTONE: smooth scaling
	r, _, _ := procStretchBlt.Call(mem, 0, 0, uintptr(width), uintptr(h), screen, uintptr(m.X), uintptr(m.Y), uintptr(m.W), uintptr(m.H), 0x00CC0020)
	w32.SelectObject.Call(mem, old)
	if r == 0 {
		return nil, false
	}
	bi := bitmapInfoHeader{Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(width), Height: -int32(h), Planes: 1, BitCount: 32}
	buf := make([]byte, width*h*4)
	if n, _, _ := procGetDIBits.Call(mem, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0); n == 0 {
		return nil, false
	}
	img := image.NewRGBA(image.Rect(0, 0, width, h))
	for i := 0; i < len(buf); i += 4 { // BGRA -> RGBA
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = buf[i+2], buf[i+1], buf[i], 255
	}
	var out bytes.Buffer
	if jpeg.Encode(&out, img, &jpeg.Options{Quality: 72}) != nil {
		return nil, false
	}
	return out.Bytes(), true
}

// recPreview sends a picture of the recorded screen about once a second while
// the Recording page is open.
type recPreview struct{ on atomic.Bool }

func (a *App) previewLoop() {
	for a.preview.on.Load() && !a.quitting.Load() {
		cfg := a.store.Get().Rec
		if m, ok := recorder.PickMonitor(recorder.Monitors(), cfg.Monitor); ok && a.visible.Load() {
			if b, ok := screenShot(m, 640); ok {
				x, y, w, h := recorder.CamRect(cfg.Cam.Pos, cfg.Cam.Size, m.W, m.H)
				a.emit("rec_preview", map[string]any{"img": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b),
					"w": m.W, "h": m.H, "cam": cfg.Cam.Device != "", "cx": x, "cy": y, "cw": w, "ch": h})
			}
		}
		time.Sleep(1200 * time.Millisecond)
	}
}

func (a *App) bindPreview(b func(string, any)) {
	b("gbRecPreview", func(on bool) {
		if on && a.preview.on.CompareAndSwap(false, true) {
			go a.previewLoop()
		} else if !on {
			a.preview.on.Store(false)
		}
	})
	b("gbRecCameras", func() {
		go func() { a.emit("rec_cameras", recorder.Cameras()) }()
	})
	b("gbRecCameraTest", func(name string) {
		go func() {
			err := recorder.CameraOK(name)
			a.emit("rec_camera_test", map[string]any{"name": name, "ok": err == nil})
		}()
	})
}
