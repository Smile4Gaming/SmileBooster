//go:build windows

package ui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"gamebooster/internal/config"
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

// screenShot takes a small picture of one screen: the preview's fallback when
// the live picture can't run on this PC. Exclusive full-screen games may show
// as black here; the recording itself is not affected.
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

// recPreview is the live preview on the Recording page: a moving picture of
// the recorded screen (same capture as the recording) with the real camera
// where the recording puts it. It runs only while the page is open and seen.
type recPreview struct {
	on       atomic.Bool   // the Recording page is open and seen
	gen      atomic.Uint64 // each start gets its own number; an older loop ends
	mu       sync.Mutex
	run      *recorder.Preview
	runCam   bool      // the running preview has the camera open
	camHold  time.Time // don't open the camera before this (a recording is taking it)
	lastMeta string    // what the page was last told about the picture
	sentAt   atomic.Int64
}

// prevFrame is one picture for the page, with what it shows.
type prevFrame struct {
	img  []byte
	meta map[string]any
}

// captureKey changes when a recording or the instant replay starts or stops
// (the camera may then be taken or free again).
func (a *App) captureKey() string {
	rp := a.replay != nil && a.replay.rec != nil && a.replay.rec.Active()
	return fmt.Sprint(a.rec != nil && a.rec.Active(), rp)
}

// previewReleaseCamera stops a preview that holds the camera and keeps it off
// the camera for a few seconds, so the recording (or the camera test) can open it.
func (a *App) previewReleaseCamera() {
	a.preview.mu.Lock()
	a.preview.camHold = time.Now().Add(6 * time.Second)
	run, hasCam := a.preview.run, a.preview.runCam
	a.preview.mu.Unlock()
	if run != nil && hasCam {
		run.Stop()
	}
}

// previewSend hands a picture to the page's picture stream, which the page
// shows by itself; the page is told only when what it shows changes (screen
// size, camera). Without the stream, pictures go as messages, ten a second.
func (a *App) previewSend(f *prevFrame) {
	if !a.visible.Load() || !a.preview.on.Load() {
		return
	}
	if a.page != nil {
		a.page.Frame(f.img)
		meta := fmt.Sprint(f.meta)
		a.preview.mu.Lock()
		changed := meta != a.preview.lastMeta
		a.preview.lastMeta = meta
		a.preview.mu.Unlock()
		if changed {
			a.emit("rec_preview", f.meta)
		}
		return
	}
	now := time.Now().UnixMilli()
	if now-a.preview.sentAt.Load() < 100 {
		return
	}
	a.preview.sentAt.Store(now)
	m := map[string]any{"img": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(f.img)}
	for k, v := range f.meta {
		m[k] = v
	}
	a.emit("rec_preview", m)
}

// previewMeta tells the page the screen size and where the camera goes;
// cam is "" (no camera), "live" (in the picture) or "busy" (shown as a box).
func previewMeta(m recorder.Monitor, cfg config.RecSettings, cam string, live bool) map[string]any {
	x, y, w, h := recorder.CamRect(cfg.Cam.Pos, cfg.Cam.Size, m.W, m.H)
	return map[string]any{"w": m.W, "h": m.H, "cam": cam, "live": live, "cx": x, "cy": y, "cw": w, "ch": h}
}

func (a *App) previewLoop(gen uint64) {
	var (
		cur     *recorder.Preview
		sig     string    // what the running preview was started with
		started time.Time // when it was started
		camUsed string    // the camera it opened ("" = none)
		camBusy string    // camera + capture state where the camera couldn't be opened
		fails   int       // quick ends in a row: after 3, still pictures instead
	)
	forget := func(p *recorder.Preview) { // only ours: a newer loop may run already
		a.preview.mu.Lock()
		if a.preview.run == p {
			a.preview.run, a.preview.runCam = nil, false
		}
		a.preview.mu.Unlock()
	}
	stop := func() {
		if cur != nil {
			cur.Stop()
			forget(cur)
			cur = nil
		}
	}
	defer stop()
	for a.preview.on.Load() && a.preview.gen.Load() == gen && !a.quitting.Load() {
		cfg := a.store.Get().Rec
		m, ok := recorder.PickMonitor(recorder.Monitors(), cfg.Monitor)
		if !ok || !a.visible.Load() {
			stop()
			time.Sleep(500 * time.Millisecond)
			continue
		}
		key := a.captureKey()
		a.preview.mu.Lock()
		held := time.Now().Before(a.preview.camHold)
		a.preview.mu.Unlock()
		// held is part of it: when the hold ends, the camera is tried again
		fps := recorder.PreviewRate(cfg.FPS)
		want := fmt.Sprint(m.Output, m.W, m.H, fps, cfg.Cursor, cfg.Cam.Device, cfg.Cam.Pos, cfg.Cam.Size, key, held)
		if cur != nil && want != sig {
			stop()
			fails = 0
		}
		if cur == nil && fails >= 3 {
			// the live picture doesn't work on this PC: a still picture a few
			// times a second, as before
			if want != sig {
				fails, sig = 0, ""
				continue
			}
			if b, ok := screenShot(m, 640); ok {
				cam := ""
				if cfg.Cam.Device != "" {
					cam = "busy"
				}
				a.previewSend(&prevFrame{img: b, meta: previewMeta(m, cfg, cam, false)})
			}
			time.Sleep(330 * time.Millisecond)
			continue
		}
		if cur == nil {
			var cam *recorder.CamIn
			camState := ""
			if dev := cfg.Cam.Device; dev != "" {
				camState = "busy"
				if !held && camBusy != dev+key {
					pw, ph := recorder.PreviewSize(m.W, m.H)
					x, y, w, h := recorder.CamRect(cfg.Cam.Pos, cfg.Cam.Size, pw, ph)
					cam = &recorder.CamIn{Device: dev, X: x, Y: y, W: w, H: h}
					camState = "live"
				}
			}
			meta := previewMeta(m, cfg, camState, true)
			p, err := recorder.StartPreview(m.Output, m.W, m.H, fps, cfg.Cursor, cam, func(b []byte) {
				a.previewSend(&prevFrame{img: b, meta: meta})
			})
			sig, started, camUsed = want, time.Now(), ""
			if cam != nil {
				camUsed = cam.Device
			}
			if err != nil {
				fails = 3
				continue
			}
			cur = p
			a.preview.mu.Lock()
			a.preview.run, a.preview.runCam = p, cam != nil
			a.preview.mu.Unlock()
		}
		select {
		case <-cur.Done():
			quick := time.Since(started) < 5*time.Second
			a.preview.mu.Lock()
			released := time.Now().Before(a.preview.camHold)
			a.preview.mu.Unlock()
			switch {
			case released && camUsed != "": // stopped on purpose for the recording: start again without the camera
			case quick && camUsed != "":
				camBusy = camUsed + key // the camera is taken: go on without it
			case quick:
				fails++
				time.Sleep(time.Second)
			default:
				fails = 0
			}
			forget(cur)
			cur = nil
		case <-time.After(time.Second):
		}
	}
}

func (a *App) bindPreview(b func(string, any)) {
	recorder.BeforeCamera = a.previewReleaseCamera
	b("gbRecPreview", func(on bool) {
		if on && a.preview.on.CompareAndSwap(false, true) {
			a.preview.mu.Lock()
			a.preview.lastMeta = "" // the page shows it again from the start
			a.preview.mu.Unlock()
			go a.previewLoop(a.preview.gen.Add(1))
		} else if !on {
			a.preview.on.Store(false)
			a.preview.gen.Add(1)
		}
	})
	b("gbRecCameras", func() {
		go func() { a.emit("rec_cameras", recorder.Cameras()) }()
	})
	b("gbRecCameraTest", func(name string) {
		go func() {
			a.previewReleaseCamera() // the preview may hold it
			err := recorder.CameraOK(name)
			a.emit("rec_camera_test", map[string]any{"name": name, "ok": err == nil})
		}()
	})
}
