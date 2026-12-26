//go:build windows

package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
	"unsafe"

	"gamebooster/internal/config"
	"gamebooster/internal/hotkey"
	"gamebooster/internal/i18n"
	"gamebooster/internal/projlist"
	"gamebooster/internal/recorder"
	"gamebooster/internal/screentr"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

// Translating the game's screen: a picture of the screen is taken, and a small
// window of its own reads it, translates it and shows it over the screen.

var screenTr struct {
	busy, down atomic.Bool
	stop       context.CancelFunc
}

func trState() map[string]any {
	return map[string]any{"ready": screentr.Ready(screentr.Dir(config.Dir())), "size": screentr.ModelSize, "busy": screenTr.down.Load()}
}

// frontMonitor is the screen the window in front is on.
func frontMonitor(list []recorder.Monitor) (recorder.Monitor, bool) {
	h, _, _ := w32.GetForegroundWindow.Call()
	mon, _, _ := w32.MonitorFromWindow.Call(h, 2) // the nearest
	var mi w32.MonitorInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	if r, _, _ := w32.GetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r != 0 {
		for _, m := range list {
			if m.X == int(mi.Monitor.Left) && m.Y == int(mi.Monitor.Top) {
				return m, true
			}
		}
	}
	return recorder.PickMonitor(list, "")
}

// translateScreen is the shortcut: it opens the translation, or closes it.
func (a *App) translateScreen() {
	if screentr.Close() {
		return
	}
	if !screentr.Ready(screentr.Dir(config.Dir())) {
		a.flashOverlay(i18n.T("نزّل الترجمة أول من أدوات الألعاب"))
		a.emit("toast", map[string]string{"text": i18n.T("نزّل الترجمة أول من «أدوات الألعاب» ثم «ترجمة الشاشة»."), "kind": "warn"})
		return
	}
	if !screenTr.busy.CompareAndSwap(false, true) {
		return
	}
	defer screenTr.busy.Store(false)
	fail := func(err error) {
		config.Logf("%s %v", i18n.T("ترجمة الشاشة ما كملت:"), err)
		a.flashOverlay(i18n.T("ما قدرنا نترجم الشاشة"))
		a.emit("toast", map[string]string{"text": i18n.T("ما قدرنا ناخذ صورة الشاشة. التفاصيل بالسجل."), "kind": "err"})
	}
	m, ok := frontMonitor(recorder.Monitors())
	if !ok {
		fail(recorder.ErrNoScreen)
		return
	}
	trSweep()
	pic := filepath.Join(os.TempDir(), fmt.Sprintf("SmileBooster-tr-%d.png", time.Now().UnixNano()))
	var err error = recorder.ErrNoEngine
	if m.Capturable && recorder.EngineReady() {
		ctx, stop := context.WithTimeout(context.Background(), 12*time.Second)
		_, err = recorder.RunFFmpeg(ctx, recorder.ShotArgs(m.Output, false, pic), nil)
		stop()
	}
	if st, e := os.Stat(pic); err != nil || e != nil || st.Size() == 0 { // the simple way: enough for a game in a window
		b, ok := screenShot(m, m.W)
		if !ok {
			fail(err)
			return
		}
		pic = pic[:len(pic)-4] + ".jpg"
		if err := os.WriteFile(pic, b, 0o600); err != nil {
			fail(err)
			return
		}
	}
	a.flashOverlay(i18n.T("نترجم الشاشة..."))
	if err := projlist.StartStudio("--screen-tr", pic, fmt.Sprintf("%d,%d,%d,%d", m.X, m.Y, m.W, m.H)); err != nil {
		_ = os.Remove(pic)
		fail(err)
		return
	}
	for i := 0; i < 40 && screentr.Find() == 0; i++ { // a second press meanwhile does nothing
		time.Sleep(100 * time.Millisecond)
	}
}

// trSweep removes pictures a closed-down translation left behind.
func trSweep() {
	l, _ := filepath.Glob(filepath.Join(os.TempDir(), "SmileBooster-tr-*"))
	for _, f := range l {
		if st, err := os.Stat(f); err == nil && time.Since(st.ModTime()) > 10*time.Minute {
			_ = os.Remove(f)
		}
	}
}

func (a *App) bindScreenTr(b func(string, any)) {
	b("gbTrState", trState)
	b("gbTrGet", func() {
		if !screenTr.down.CompareAndSwap(false, true) {
			return
		}
		ctx, stop := context.WithCancel(context.Background())
		screenTr.stop = stop
		go func() {
			defer stop()
			var last time.Time
			err := screentr.Download(ctx, screentr.ModelURL, screentr.Dir(config.Dir()), config.AppName+"/"+config.Version, func(done, total int64) {
				if time.Since(last) > 200*time.Millisecond {
					last = time.Now()
					a.emit("tr_get", map[string]any{"done": done, "total": total})
				}
			})
			screenTr.down.Store(false)
			d := map[string]any{"state": trState()}
			if err != nil && ctx.Err() == nil {
				config.Logf("%s %v", i18n.T("تنزيل الترجمة ما كمل:"), err)
				d["error"] = i18n.T("التنزيل ما كمل. تأكد من الإنترنت وجرّب مرة ثانية.")
			} else if err == nil {
				config.Logf("%s", i18n.T("ترجمة الشاشة جاهزة"))
				a.trKey(true, a.store.Get().ScreenTr.Hotkey)
				a.emit("settings", a.store.Get())
			}
			a.emit("tr_get", d)
		}()
	})
	b("gbTrStop", func() {
		if screenTr.stop != nil {
			screenTr.stop()
		}
	})
	b("gbTrRemove", func() map[string]any {
		screentr.Close()
		_ = os.RemoveAll(screentr.Dir(config.Dir()))
		a.trKey(false, a.store.Get().ScreenTr.Hotkey)
		return trState()
	})
	b("gbTrKey", func(on bool) map[string]any {
		ok := a.trKey(on, a.store.Get().ScreenTr.Hotkey)
		return map[string]any{"ok": ok, "settings": a.store.Get()}
	})
	b("gbTrNow", func() { // from the page: time to go to the game first
		go func() {
			time.Sleep(4 * time.Second)
			a.translateScreen()
		}()
	})
}

// trKey turns the shortcut on or off.
func (a *App) trKey(on bool, combo string) bool {
	if a.hotkeys != nil {
		if !on {
			a.hotkeys.Unbind(hkTrans)
		} else if m, vk, ok := hotkey.Parse(combo); !ok || !a.hotkeys.Rebind(winsys.Hotkey{ID: hkTrans, Mods: m, Key: vk}) {
			return false
		}
	}
	a.store.Update(func(s *config.Settings) { s.ScreenTr.On = on })
	return true
}
