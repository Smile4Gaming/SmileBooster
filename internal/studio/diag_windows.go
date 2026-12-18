//go:build windows

package studio

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The studio keeps a short log of how its window behaves (sizes, a page
// that stops answering, WebView2 processes that fail), and wakes a page that
// went blank: first it asks WebView2 to draw it again, then it reloads it
// (edits are saved as they happen, so nothing is lost).

var (
	user32d           = windows.NewLazySystemDLL("user32.dll")
	procIsIconic      = user32d.NewProc("IsIconic")
	procGetClientRect = user32d.NewProc("GetClientRect")
	procGetDpiForWnd  = user32d.NewProc("GetDpiForWindow")
)

type watch struct {
	mu      sync.Mutex
	path    string
	beat    time.Time // the page's last "still here"
	ui      time.Time // the window thread's last turn
	silent  bool      // the page is not answering (logged once)
	kicked  bool
	uiStuck bool
	jsLines int
	sizeWas int
	reloads int
}

func (a *app) dlog(format string, args ...any) {
	w := a.watch
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05.000"), fmt.Sprintf(format, args...))
	_ = f.Close()
}

// winInfo is the window's client size and DPI, for the log.
func (a *app) winInfo() string {
	h := uintptr(a.wv.Window())
	var r struct{ L, T, R, B int32 }
	_, _, _ = procGetClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	dpi, _, _ := procGetDpiForWnd.Call(h)
	return fmt.Sprintf("%dx%d dpi %d", r.R-r.L, r.B-r.T, dpi)
}

// watchStart begins the log and the watch over the page. Call it before Run.
func (a *app) watchStart() {
	p := filepath.Join(a.dataDir, "studio-log.txt")
	if st, err := os.Stat(p); err == nil && st.Size() > 256<<10 { // keep it small
		if b, err := os.ReadFile(p); err == nil {
			_ = os.WriteFile(p, b[len(b)-96<<10:], 0o644)
		}
	}
	a.watch = &watch{path: p, ui: time.Now()}
	a.dlog("---- studio started (%s)", a.info.File)
	a.wv.OnProcessFailed(func(kind int) {
		names := map[int]string{0: "browser exited", 1: "page exited", 2: "page not answering", 3: "frame exited", 4: "utility exited", 5: "sandbox helper exited", 6: "graphics exited", 7: "PPAPI plugin exited", 8: "PPAPI broker exited", 9: "unknown process exited"}
		a.dlog("WebView2 process failed: %d %s (%s)", kind, names[kind], a.winInfo())
		if kind == 0 {
			a.dlog("starting WebView2 again in the same window")
		}
	})
	a.wv.OnRecreated(func(ok bool) {
		if ok {
			a.dlog("WebView2 started again, page loading (%s)", a.winInfo())
		} else {
			a.dlog("WebView2 could not be started again")
		}
	})
	a.wv.OnSize(func(state int) {
		w := a.watch
		w.mu.Lock()
		was := w.sizeWas
		w.sizeWas = state
		w.mu.Unlock()
		if state == was && state != 2 {
			return
		}
		names := map[int]string{0: "restored", 1: "minimized", 2: "maximized"}
		a.dlog("window %s %s", names[state], a.winInfo())
		// after maximizing (or back from it) ask WebView2 to draw the page anew
		if state == 2 || (state == 0 && was == 2) {
			go func() {
				time.Sleep(300 * time.Millisecond)
				a.wv.Dispatch(func() { a.wv.Kick() })
			}()
		}
	})
	go a.watchLoop()
}

func (a *app) watchLoop() {
	w := a.watch
	for range time.Tick(time.Second) {
		a.wv.Dispatch(func() { w.mu.Lock(); w.ui = time.Now(); w.mu.Unlock() })
		h := uintptr(a.wv.Window())
		icon, _, _ := procIsIconic.Call(h)
		front := windows.HWND(h) == windows.GetForegroundWindow()
		w.mu.Lock()
		now := time.Now()
		beat, ui := w.beat, w.ui
		w.mu.Unlock()
		if uiLate := now.Sub(ui); uiLate > 3*time.Second && !w.uiStuck {
			w.uiStuck = true
			a.dlog("window thread busy for %s", uiLate.Round(time.Second))
		} else if uiLate <= 3*time.Second && w.uiStuck {
			w.uiStuck = false
			a.dlog("window thread free again")
		}
		// only a page in front of the user that stops answering counts
		// (a hidden or minimized page is slowed down by WebView2 on purpose)
		if beat.IsZero() || icon != 0 || !front {
			continue
		}
		late := now.Sub(beat)
		switch {
		case late > 3*time.Second && !w.silent:
			w.silent = true
			a.dlog("page not answering for %s (%s), drawing it again", late.Round(time.Second), a.winInfo())
			if !w.kicked {
				w.kicked = true
				a.wv.Dispatch(func() { a.wv.Kick() })
			}
		case late > 12*time.Second && w.reloads < 3:
			w.reloads++
			a.dlog("page still not answering after %s, loading it again (%d)", late.Round(time.Second), w.reloads)
			w.mu.Lock()
			w.beat = now // give it time to come back
			w.mu.Unlock()
			a.wv.Dispatch(func() { a.wv.Reload() })
		}
	}
}

func (a *app) bindWatch(b func(string, any)) {
	// stBeat: the page says it is still drawing (with what it sees).
	b("stBeat", func(vis string, w, h int, dpr float64) {
		x := a.watch
		x.mu.Lock()
		first := x.beat.IsZero()
		was := x.silent
		late := time.Since(x.beat)
		x.beat = time.Now()
		x.silent, x.kicked = false, false
		x.mu.Unlock()
		if first {
			a.dlog("page up: WebView2 %s, page %dx%d @%.2f, window %s", a.wv.BrowserVersion(), w, h, dpr, a.winInfo())
		}
		if was {
			a.dlog("page answering again after %s (page %dx%d @%.2f %s)", late.Round(time.Second), w, h, dpr, vis)
		}
	})
	// stLog: a script error on the page (the first 40 of a run).
	b("stLog", func(msg string) {
		x := a.watch
		x.mu.Lock()
		x.jsLines++
		n := x.jsLines
		x.mu.Unlock()
		if n <= 40 {
			if len(msg) > 600 {
				msg = msg[:600]
			}
			a.dlog("page error: %s", msg)
		}
	})
}
