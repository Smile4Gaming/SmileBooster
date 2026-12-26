//go:build windows

// Package ui is the main window (WebView2), the tray icon and the overlay.
package ui

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"gamebooster/internal/hotkey"
	"gamebooster/internal/i18n"
	"gamebooster/internal/pagesrv"
	"gamebooster/internal/play"
	"gamebooster/internal/theme"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"

	"gamebooster/internal/booster"
	"gamebooster/internal/config"
	"gamebooster/internal/crash"
	"gamebooster/internal/fps"
	"gamebooster/internal/pctools"
	"gamebooster/internal/proc"
	"gamebooster/internal/recorder"
	"gamebooster/internal/sensors"
	"gamebooster/internal/sysinfo"
	"gamebooster/internal/updater"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

var (
	//go:embed web/index.html
	indexHTML string
	//go:embed web/app.css
	appCSS string
	//go:embed web/app.js
	appJS string
	//go:embed web/logo.png
	logoPNG []byte
	//go:embed web/tektur.ttf
	fontTTF []byte // Tektur (SIL OFL 1.1), Latin subset: numbers, gauges and the name
)

// Page returns the full UI document in the current language.
func Page(themeJS string) string {
	html := strings.Replace(indexHTML, "/*LOGO*/", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(logoPNG), 1)
	css := strings.Replace(appCSS, "/*FONT*/", "data:font/ttf;base64,"+base64.StdEncoding.EncodeToString(fontTTF), 1)
	html = strings.Replace(html, "/*CSS*/", css, 1)
	js := "window.THEME = " + strconv.Quote(themeJS) + ";\n" + theme.JS + "\n" + appJS
	if i18n.English() {
		html = strings.Replace(html, `<html lang="ar" dir="rtl">`, `<html lang="en" dir="ltr">`, 1)
		dict := strings.ReplaceAll(string(i18n.DictJSON()), "</", `<\/`)
		js = "window.I18N = " + dict + ";\n" + js
	}
	return strings.Replace(html, "/*JS*/", js, 1)
}

const (
	hkOverlay  = 1
	hkGameMode = 2
	hkMoveOvl  = 3
	hkRecord   = 4 // Ctrl+Alt+R start/stop recording
	hkMarker   = 5 // Ctrl+Alt+B marker
	hkShot     = 7 // Ctrl+Alt+P picture of the screen
	hkTrans    = 8 // Ctrl+Alt+T the screen in Arabic
	wmShowMain = w32.WM_APP + 20
	wmQuitApp  = w32.WM_APP + 21

	trayOpen    = 1
	trayToggle  = 2
	trayOverlay = 3
	trayRAM     = 4
	trayQuit    = 5
	trayRecord  = 6

	trayColorNormal = 99
	trayColorFirst  = 100 // + profile index
)

// App ties everything together.
type App struct {
	store   *config.Store
	ctrl    *booster.Controller
	scanner *booster.Scanner
	hub     *sensors.Hub
	fps     *fps.Counter
	wv      webview2.WebView
	hwnd    uintptr
	overlay *Overlay
	tray    *Tray
	hotkeys *winsys.Hotkeys
	admin   bool
	dataDir string

	stateMu  sync.Mutex
	state    booster.State
	targetMu sync.Mutex
	targets  []*booster.CleanTarget
	updMu    sync.Mutex
	updList  map[string]updater.Upd

	visible   atomic.Bool
	quitting  atomic.Bool
	light     lightState
	speedStop atomic.Pointer[context.CancelFunc]
	procBusy  atomic.Bool
	cleanBusy atomic.Bool
	specsBusy atomic.Bool
	updBusy   atomic.Bool
	netBusy   atomic.Bool
	toolBusy  atomic.Bool   // a protection / optimizer job is running
	color     *colorState   // screen colours
	upd       *updState     // GitHub update check
	nv        *nvState      // NVIDIA driver check
	pre       preState      // pre-stream check
	meters    recMeters     // level bars on the Recording page
	replay    *replayState  // instant replay
	preview   recPreview    // picture of the recorded screen
	notes     notesState    // the notifications centre
	lib       launcher      // the game library
	play      *play.Tracker // play time and the frame-limit check per game
	page      *pagesrv.Server
	temps     pctools.TempWatch
	rec       *recorder.Recorder
	markAt    atomic.Int64 // when the last marker was set (for the overlay flash)

	recHotkeyFailed bool
	stopWatch       chan struct{}
	watchDone       chan struct{}
	origProc        uintptr
	taskbarCreated  uintptr
	trayHint        bool
}

// Run shows the window and blocks until the program exits.
func Run(store *config.Store, dataDir string, admin, minimized bool) {
	if v, err := webviewloader.GetInstalledVersion(); err != nil || v == "" {
		if w32.MessageBox(0, i18n.T("البرنامج يحتاج Microsoft Edge WebView2 Runtime (موجود عادةً في ويندوز 10 و 11).\n\nتبي تفتح صفحة التحميل من مايكروسوفت؟"),
			config.AppTitle, w32.MB_YESNO|w32.MB_ICONWARNING) == w32.IDYES {
			winsys.OpenURL("https://go.microsoft.com/fwlink/p/?LinkId=2124703")
		}
		return
	}
	a := &App{store: store, admin: admin, dataDir: dataDir, stopWatch: make(chan struct{}), watchDone: make(chan struct{})}
	a.targets = booster.BuildTargets()
	booster.RecycleBinSize = winsys.RecycleBinSize
	booster.EmptyRecycleBin = winsys.EmptyRecycleBin

	plat := booster.Platform{
		VisibleWindowPIDs: winsys.VisibleWindowPIDs,
		FullscreenPID:     winsys.FullscreenPID,
		FreeMemory:        winsys.FreeMemory,
		ShouldAutoPurge:   winsys.ShouldAutoPurge,
		PurgeStandby:      winsys.PurgeStandby,
		PowerActive:       winsys.PowerActive,
		PowerEnsureHigh:   winsys.PowerEnsureHigh,
		PowerSet:          winsys.PowerSet,
		HighPerfGUID:      winsys.HighPerformanceGUID,
	}
	a.ctrl = booster.NewController(store, plat, dataDir)
	a.ctrl.OnChange = a.onState
	a.scanner = booster.NewScanner()
	if n := a.ctrl.Suspender.Recover(); n > 0 {
		config.Logf(i18n.T("تم إرجاع %d برنامج كان موقوف من تشغيل سابق"), n)
	}
	a.state = a.ctrl.State()

	// window size in physical pixels: scale for the display (125%, 150%, 4K ...)
	scale := 1.0
	if p := w32.User32.NewProc("GetDpiForSystem"); p.Find() == nil {
		if d, _, _ := p.Call(); d > 0 {
			scale = float64(d) / 96
		}
	}
	sw, _, _ := w32.GetSystemMetrics.Call(0)
	sh, _, _ := w32.GetSystemMetrics.Call(1)
	winW := min(int(1220*scale), int(float64(sw)*0.94))
	winH := min(int(800*scale), int(float64(sh)*0.90))

	// live in-game FPS (needs admin for a real-time ETW session)
	a.fps = fps.New()
	if admin {
		if err := a.fps.Start(); err != nil {
			config.Logf(i18n.T("قياس الفريمات (FPS) غير متاح: %v"), err)
		} else {
			config.Logf("%s", i18n.T("قياس الفريمات (FPS) شغّال"))
		}
	}

	a.hub = sensors.NewHub(func() time.Duration {
		return a.sensorPace()
	}, func() string { return a.store.Get().CPUSensor })
	a.hub.OnReading = func(r sensors.Reading) {
		a.addFPS(&r)
		a.temps.Add(r.CPUTemp, r.GPUTemp, r.CPULoad, r.GPULoad)
		a.playSample(r)
		if a.overlay != nil {
			a.overlay.SetReading(r)
		}
		if a.visible.Load() {
			a.emit("reading", r)
		}
	}

	a.wv = webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  filepath.Join(localAppData(), config.AppName, "WebView2"),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title: config.AppTitle, Width: uint(winW), Height: uint(winH), IconId: 2, Center: true,
		},
	})
	if a.wv == nil {
		w32.MessageBox(0, i18n.T("تعذر تشغيل واجهة البرنامج (WebView2)."), config.AppTitle, w32.MB_OK|w32.MB_ICONERROR)
		return
	}
	a.hwnd = uintptr(a.wv.Window())
	a.wv.SetSize(min(int(1000*scale), winW), min(int(660*scale), winH), webview2.HintMin)
	a.darkTitleBar()
	a.subclass()
	if minimized {
		w32.ShowWindow.Call(a.hwnd, w32.SW_HIDE)
	} else {
		a.visible.Store(true)
	}

	a.overlay = NewOverlay(store, func(int) { a.emit("settings", a.store.Get()) })
	a.tray = NewTray(a.hwnd, a.smallIcon(), config.AppTitle)
	a.initRecorder()
	a.initColor()
	a.initUpdate()
	go a.watchGames()
	go func() { // RivaTuner's overlay crashes WebView2 (black window): keep it out (needs admin)
		if winsys.IsAdmin() {
			if p, err := winsys.RTSSKeepOut(); err == nil && p != "" {
				config.Logf(i18n.T("RivaTuner ما راح يدخل على واجهة البرنامج بعد اليوم (عشان الشاشة ما تصير سودة): %s"), p)
			}
		}
	}()
	a.initNvDriver()
	a.initMaint()
	a.initReplay()
	a.initPlay()
	a.initReady()
	go a.trayLoop()

	a.bind()
	// the page comes from the program itself (like the studio window), so it
	// can show the live recording preview as a stream
	if srv, err := pagesrv.Start(func() []byte { return []byte(Page(a.store.Get().Theme)) }); err == nil {
		a.page = srv
		srv.File = a.libFile
	}
	a.loadPage()
	if store.Get().UIScale != 1 {
		a.wv.SetZoom(store.Get().UIScale)
	}
	if minimized {
		a.scheduleSleep(15 * time.Second) // let the page load first
	}
	go func() { time.Sleep(45 * time.Second); trimMemory() }()

	config.Log.OnLine(func(line string) { a.emit("log", line) })
	go func() {
		a.ctrl.Watch(a.stopWatch)
		close(a.watchDone)
	}()
	a.hub.Run(sensors.Open)
	if store.Get().HotkeysEnabled {
		mods := uint32(winsys.ModControl | winsys.ModShift)
		keys := []winsys.Hotkey{
			{ID: hkOverlay, Mods: mods, Key: 'O'},
			{ID: hkGameMode, Mods: mods, Key: 'G'},
			{ID: hkMoveOvl, Mods: mods, Key: 'M'}}
		for _, k := range []struct {
			id    int
			combo string
		}{{hkRecord, store.Get().RecHotkey}, {hkMarker, store.Get().MarkerHotkey}, {hkReplay, store.Get().Replay.Hotkey}, {hkShot, store.Get().Clips.ShotHotkey}, {hkTrans, store.Get().ScreenTr.Hotkey}} {
			if (k.id == hkTrans && !store.Get().ScreenTr.On) || (k.id == hkReplay && !store.Get().Replay.UseHotkey) || (k.id == hkShot && !store.Get().Clips.ShotKey) {
				continue
			}
			if m, vk, ok := hotkey.Parse(k.combo); ok {
				keys = append(keys, winsys.Hotkey{ID: k.id, Mods: m, Key: vk})
			}
		}
		a.hotkeys = winsys.StartHotkeys(keys,
			func(id int) {
				a.wv.Dispatch(func() {
					switch id {
					case hkOverlay:
						a.toggleOverlay()
					case hkGameMode:
						go a.ctrl.Toggle()
					case hkMoveOvl:
						a.overlay.ToggleMove()
					case hkRecord:
						a.recToggle()
					case hkMarker:
						a.recMarker()
					case hkShot:
						go a.screenshot()
					case hkTrans:
						go a.translateScreen()
					case hkReplay:
						go a.replaySave("key")
					}
				})
			})
		if len(a.hotkeys.Failed) > 0 {
			a.recHotkeyFailed = slices.Contains(a.hotkeys.Failed, hkRecord) || slices.Contains(a.hotkeys.Failed, hkMarker)
			go a.freeHotkeys(a.hotkeys.Failed)
		}
	}
	winsys.WaitSignals(
		func() { w32.PostMessageW.Call(a.hwnd, wmShowMain, 0, 0) },
		func() { w32.PostMessageW.Call(a.hwnd, wmQuitApp, 0, 0) })
	if store.Get().ShowConsole {
		winsys.ShowLogPowerShell(true, config.Log.Path())
	}
	a.overlay.UpdateVisibility(a.state.Active)
	if !store.Get().PawnIOAsked && winsys.PawnIOVersion() == "" && admin && !minimized {
		store.Update(func(s *config.Settings) { s.PawnIOAsked = true })
		go func() {
			time.Sleep(1500 * time.Millisecond)
			a.emit("toast", map[string]string{"text": i18n.T("حرارة المعالج تحتاج تعريف PawnIO — تقدر تثبته من صفحة الحرارة"), "kind": "warn"})
		}()
	}

	a.wv.Run()
	a.shutdown()
}

func localAppData() string {
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		return v
	}
	return config.Dir()
}

func (a *App) shutdown() {
	a.phoneStop()
	if a.replay != nil { // the replay buffer is thrown away
		a.replay.dropMic()
		a.replay.rec.Stop()
		for i := 0; i < 50 && a.replay.rec.Active(); i++ {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if a.rec != nil && a.rec.Active() { // save the recording before closing
		a.rec.Stop()
		for i := 0; i < 600 && a.rec.Active(); i++ {
			time.Sleep(100 * time.Millisecond)
		}
	}
	close(a.stopWatch)
	select {
	case <-a.watchDone:
	case <-time.After(8 * time.Second):
	}
	a.ctrl.Shutdown() // resume everything we froze + restore the power plan
	a.hub.Stop()
	if a.play != nil {
		a.play.Flush(time.Now()) // a game still open: its time so far counts
	}
	a.fps.Stop()
	a.hotkeys.Stop()
	a.tray.Remove()
	winsys.ShowLogPowerShell(false, "")
	config.Logf("%s", i18n.T("تم إغلاق البرنامج"))
}

// emit pushes an event to the page (any thread).
// loadPage (re)loads the window's page: from the program's own address, or
// handed over directly if that couldn't start.
func (a *App) loadPage() {
	if a.page != nil {
		a.wv.Navigate(a.page.Base())
		return
	}
	a.wv.SetHtml(Page(a.store.Get().Theme))
}

func (a *App) emit(name string, payload any) {
	if a.wv == nil || a.quitting.Load() {
		return
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	n, _ := json.Marshal(name)
	js := "window.gbEvent&&gbEvent(" + string(n) + "," + string(data) + ")"
	if !a.visible.Load() {
		a.light.hold(name, js) // handed over when the window opens again
		return
	}
	a.wv.Dispatch(func() { a.wv.Eval(js) })
}

func (a *App) onState(st booster.State) {
	a.stateMu.Lock()
	prev := a.state
	a.state = st
	a.stateMu.Unlock()
	a.emit("state", st)
	if a.color != nil {
		a.colorOnState(st)
	}
	if st.Active != prev.Active {
		go a.librarySession(st.Active)
	}
	a.wv.Dispatch(func() {
		a.overlay.UpdateVisibility(st.Active)
		tip := config.AppTitle + i18n.T(" — جاهز")
		if st.Active {
			tip = config.AppTitle + i18n.T(" — وضع اللعب شغّال")
		}
		a.tray.SetTip(tip)
		if a.store.Get().Notify {
			if st.Active && !prev.Active {
				a.tray.Notify(i18n.T("وضع اللعب اشتغل 🎮"), fmt.Sprintf(i18n.T("تم إيقاف %d عملية مؤقتاً"), st.Suspended))
			} else if !st.Active && prev.Active {
				a.tray.Notify(i18n.T("وضع اللعب طفى"), fmt.Sprintf(i18n.T("رجعت %d عملية تشتغل طبيعي"), st.Resumed))
			}
		}
	})
}

// sensorPace is how long to wait between sensor readings. While a game runs
// and nothing on screen shows them, they are only kept for the averages.
func (a *App) sensorPace() time.Duration {
	s := a.store.Get()
	d := time.Duration(s.SensorIntervalSec * float64(time.Second))
	if a.currentState().Active && !a.visible.Load() && !s.OverlayEnabled {
		d = max(d, 4*time.Second)
	}
	return d
}

// applyScale sets the size of the texts and buttons the user chose.
func (a *App) applyScale() {
	z := a.store.Get().UIScale
	a.wv.Dispatch(func() { a.wv.SetZoom(z) })
}

func (a *App) currentState() booster.State {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	return a.state
}

// addFPS fills r.FPS with the frame rate of the running game, when one is
// active and actually presenting frames.
func (a *App) addFPS(r *sensors.Reading) {
	if a.fps == nil {
		return
	}
	st := a.currentState()
	if !st.Active || len(st.Games) == 0 {
		return
	}
	pids := make(map[uint32]bool, len(st.Games))
	for pid := range st.Games {
		pids[pid] = true
	}
	if f, ok := a.fps.FPS(pids); ok {
		r.FPS = sensors.F(f)
	}
}

// ---------------------------------------------------------------- window plumbing

func (a *App) smallIcon() uintptr {
	cx, _, _ := w32.GetSystemMetrics.Call(49) // SM_CXSMICON
	cy, _, _ := w32.GetSystemMetrics.Call(50)
	h, _, _ := w32.LoadImageW.Call(w32.HInstance(), 2, 1, cx, cy, 0)
	if h == 0 {
		h, _, _ = w32.LoadIconW.Call(0, 32512)
	}
	return h
}

func (a *App) darkTitleBar() { w32.BrandTitleBar(a.hwnd) }

var appInstance *App

var subclassProc = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	a := appInstance
	switch {
	case msg == w32.WM_CLOSE:
		if !a.quitting.Load() && a.store.Get().MinimizeToTray {
			a.hide()
			if !a.trayHint {
				a.trayHint = true
				a.tray.Notify(config.AppTitle, i18n.T("البرنامج شغال بجنب الساعة ويراقب الألعاب. كليك يمين على الأيقونة للخروج."))
			}
			return 0
		}
		a.quitting.Store(true)
	case msg == w32.WM_ENDSESSION && wp != 0:
		crash.End() // Windows is shutting down: it closes the program, that is no crash
	case msg == wmTray:
		switch uint32(w32.LoWord(lp)) {
		case w32.WM_LBUTTONUP, w32.WM_LBUTTONDBLCLK, ninSelect, ninKeySelect:
			a.show()
		case w32.WM_RBUTTONUP, wmContextMenu:
			a.trayMenu()
		}
		return 0
	case msg == wmShowMain:
		a.show()
		return 0
	case msg == wmQuitApp:
		a.quit()
		return 0
	case a.taskbarCreated != 0 && msg == a.taskbarCreated:
		a.tray.Add(config.AppTitle) // Explorer restarted
		return 0
	}
	r, _, _ := w32.CallWindowProcW.Call(a.origProc, hwnd, msg, wp, lp)
	return r
})

func (a *App) subclass() {
	appInstance = a
	reg := w32.User32.NewProc("RegisterWindowMessageW")
	a.taskbarCreated, _, _ = reg.Call(w32.StrPtr("TaskbarCreated"))
	idx := int32(w32.GWLP_WNDPROC)
	a.origProc, _, _ = w32.SetWindowLongPtrW.Call(a.hwnd, uintptr(idx), subclassProc)
}

func (a *App) show() {
	wasHidden := !a.visible.Swap(true)
	if wasHidden {
		a.light.hideGen.Add(1) // cancels a pending sleep
		a.wv.Dispatch(a.wakeAndFlush)
	}
	w32.ShowWindow.Call(a.hwnd, w32.SW_RESTORE)
	w32.ShowWindow.Call(a.hwnd, w32.SW_SHOW)
	w32.SetForegroundWindow.Call(a.hwnd)
	if wasHidden {
		a.emit("state", a.currentState())
		a.emit("reading", a.hub.Last())
	}
}

func (a *App) hide() {
	w32.ShowWindow.Call(a.hwnd, w32.SW_HIDE)
	a.visible.Store(false)
	a.scheduleSleep(sleepAfter)
}

func (a *App) quit() {
	a.quitting.Store(true)
	w32.DestroyWindow.Call(a.hwnd) // -> WM_DESTROY -> the message loop ends
}

func (a *App) trayMenu() {
	toggle := i18n.T("تفعيل وضع اللعب")
	if a.currentState().Active {
		toggle = i18n.T("إيقاف وضع اللعب")
	}
	recLabel := i18n.T("ابدأ التسجيل") + " (" + a.store.Get().RecHotkey + ")"
	if a.rec.Active() {
		recLabel = i18n.T("أوقف التسجيل واحفظه")
	}
	// screen colour profiles: "normal" for every screen, then each saved profile
	s := a.store.Get()
	colors := []MenuItem{{ID: trayColorNormal, Text: i18n.T("ألوان عادية (بدون تغيير)")}}
	for i, p := range s.ColorProfiles {
		if i >= 50 {
			break
		}
		colors = append(colors, MenuItem{ID: trayColorFirst + i, Text: p.Name, Checked: strings.EqualFold(s.ColorActive[p.Monitor], p.Name)})
	}
	cmd := Menu(a.hwnd, []MenuItem{
		{ID: trayOpen, Text: i18n.T("فتح البرنامج")},
		{ID: trayToggle, Text: toggle},
		{ID: trayOverlay, Text: i18n.T("إظهار/إخفاء النافذة العائمة"), Checked: s.OverlayEnabled},
		{ID: trayRAM, Text: i18n.T("فضّي الرام")},
		{ID: trayRecord, Text: recLabel},
		{Text: i18n.T("ألوان الشاشة"), Sub: colors},
		{},
		{ID: trayQuit, Text: i18n.T("خروج")},
	})
	if cmd == trayColorNormal {
		go a.colorCommand("normal")
		return
	}
	if i := cmd - trayColorFirst; i >= 0 && i < len(s.ColorProfiles) {
		go a.useColor(s.ColorProfiles[i].Name, "")
		return
	}
	switch cmd {
	case trayRecord:
		a.recToggle()
	case trayOpen:
		a.show()
	case trayToggle:
		go a.ctrl.Toggle()
	case trayOverlay:
		a.toggleOverlay()
	case trayRAM:
		go a.freeRAM()
	case trayQuit:
		a.quit()
	}
}

func (a *App) toggleOverlay() {
	a.store.Update(func(s *config.Settings) {
		s.OverlayEnabled = !s.OverlayEnabled
		if s.OverlayEnabled && s.OverlayMode == "game" && !a.currentState().Active {
			s.OverlayMode = "always" // the user asked to see it now
		}
	})
	a.overlay.Refresh()
	a.emit("settings", a.store.Get())
}

func (a *App) freeRAM() {
	st := a.currentState()
	pids := make([]uint32, 0, len(st.Games)+1)
	for pid := range st.Games {
		pids = append(pids, pid)
	}
	pids = append(pids, proc.Self())
	exclude := proc.List().Tree(pids)
	r := winsys.FreeMemory(exclude, a.store.Get().TrimBackgroundOnStart)
	a.emit("ram_done", r)
}

// ---------------------------------------------------------------- bindings (JS -> Go)

func (a *App) bind() {
	b := func(name string, fn any) {
		if err := a.wv.Bind(name, fn); err != nil {
			config.Logf("bind %s: %v", name, err)
		}
	}
	b("gbInit", func() map[string]any {
		rep.watch.Do(func() { go func() { time.Sleep(2 * time.Second); a.crashWatch() }() }) // the page is up: it can be told
		lines := config.Log.Lines()
		if len(lines) > 400 {
			lines = lines[len(lines)-400:]
		}
		a.targetMu.Lock()
		targets := a.targets
		a.targetMu.Unlock()
		var reading any
		if r := a.hub.Last(); r.Time != 0 {
			reading = r
		}
		// asking Task Scheduler takes a moment, so that answer arrives as an event
		go func() { a.emit("startup", map[string]bool{"ok": true, "on": winsys.TaskExists(winsys.StartupTask)}) }()
		return map[string]any{
			"settings": a.store.Get(), "state": a.currentState(), "admin": a.admin,
			"version": config.Version, "targets": targets, "log": lines,
			"pawnio": winsys.PawnIOVersion(), "startup": false,
			"reading": reading,
		}
	})

	// gbSetLang switches the language: saves it, then reloads the page in that language.
	b("gbSetLang", func(lang string) bool {
		lang = i18n.Normalize(lang)
		a.store.Update(func(s *config.Settings) { s.Lang = lang })
		i18n.SetLang(lang)
		a.wv.Dispatch(func() {
			a.loadPage()
			a.overlay.Refresh()
			a.stateMu.Lock()
			active := a.state.Active
			a.stateMu.Unlock()
			tip := config.AppTitle + i18n.T(" — جاهز")
			if active {
				tip = config.AppTitle + i18n.T(" — وضع اللعب شغّال")
			}
			a.tray.SetTip(tip)
		})
		return true
	})
	// gbSetHotkey changes the recording ("rec") or marker ("marker") shortcut.
	b("gbSetHotkey", func(which, combo string) map[string]any {
		combo = hotkey.Normalize(combo)
		id := map[string]int{"rec": hkRecord, "marker": hkMarker, "shot": hkShot, "tr": hkTrans}[which]
		if combo == "" || id == 0 {
			return map[string]any{"ok": false, "reason": "invalid"}
		}
		cur := a.store.Get()
		same := (which != "rec" && strings.EqualFold(combo, cur.RecHotkey)) || (which != "marker" && strings.EqualFold(combo, cur.MarkerHotkey)) ||
			(which != "shot" && cur.Clips.ShotKey && strings.EqualFold(combo, cur.Clips.ShotHotkey)) ||
			(which != "tr" && cur.ScreenTr.On && strings.EqualFold(combo, cur.ScreenTr.Hotkey))
		if same || (cur.Replay.UseHotkey && strings.EqualFold(combo, cur.Replay.Hotkey)) {
			return map[string]any{"ok": false, "reason": "same"}
		}
		if a.hotkeys != nil {
			m, vk, _ := hotkey.Parse(combo)
			if !a.hotkeys.Rebind(winsys.Hotkey{ID: id, Mods: m, Key: vk}) {
				return map[string]any{"ok": false, "reason": "taken"}
			}
		}
		a.store.Update(func(s *config.Settings) {
			switch which {
			case "rec":
				s.RecHotkey = combo
			case "marker":
				s.MarkerHotkey = combo
			case "tr":
				s.ScreenTr = config.ScreenTr{On: true, Hotkey: combo}
			default:
				s.Clips.ShotHotkey, s.Clips.ShotKey = combo, true
			}
		})
		a.recHotkeyFailed = false
		config.Logf("%s %s", i18n.T("اختصار جديد للتصوير:"), combo)
		return map[string]any{"ok": true, "settings": a.store.Get(), "active": a.hotkeys != nil}
	})
	b("gbSetSetting", func(key string, value json.RawMessage) (config.Settings, error) {
		if key == "suspend_list" || key == "games" {
			return a.store.Get(), fmt.Errorf("%s", i18n.T("غير مسموح"))
		}
		a.store.Refresh() // the studio may have saved something
		cur := a.store.Get()
		raw, _ := json.Marshal(cur)
		m := map[string]json.RawMessage{}
		_ = json.Unmarshal(raw, &m)
		if _, ok := m[key]; !ok {
			return cur, fmt.Errorf(i18n.T("إعداد غير معروف: %s"), key)
		}
		m[key] = value
		raw, _ = json.Marshal(m)
		next := cur
		if err := json.Unmarshal(raw, &next); err != nil {
			return cur, err
		}
		a.store.Replace(next)
		if key == "ui_scale" {
			a.applyScale()
		}
		return a.store.Get(), nil
	})
	b("gbProcesses", func() {
		if !a.procBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer a.procBusy.Store(false)
			s := a.store.Get()
			exclude := map[uint32]bool{proc.Self(): true}
			groups := a.scanner.Scan(s.ShowSystemProcesses, a.ctrl.Suspender.PIDs(), config.NameSet(s.SuspendList), exclude)
			a.emit("procs", groups)
		}()
	})
	b("gbSetSuspend", func(name string, on bool) {
		go func() {
			a.ctrl.SetSuspendChoice(name, on)
			a.emit("settings", a.store.Get())
		}()
	})
	b("gbToggle", func() {
		go func() {
			a.ctrl.Toggle()
			a.emit("state", a.ctrl.State())
		}()
	})
	b("gbResumeAll", func() {
		go func() {
			a.ctrl.Deactivate()
			n := a.ctrl.Suspender.ResumeAll()
			a.emit("state", a.ctrl.State())
			a.emit("toast", map[string]string{"text": i18n.T("رجعت كل البرامج تشتغل طبيعي")})
			if n > 0 {
				config.Logf(i18n.T("طوارئ: رجعت %d عملية"), n)
			}
		}()
	})
	b("gbAddGame", func(name string) config.Settings {
		name = strings.ToLower(strings.TrimSpace(filepath.Base(name)))
		if strings.HasSuffix(name, ".exe") {
			a.store.SetName("games", name, true)
			config.Logf(i18n.T("تمت إضافة اللعبة: %s"), name)
		}
		return a.store.Get()
	})
	b("gbRemoveGame", func(name string) config.Settings {
		a.store.SetName("games", name, false)
		return a.store.Get()
	})
	b("gbRunningApps", func() {
		go func() {
			pids := winsys.WindowedAppPIDs()
			seen := map[string]string{}
			for _, p := range proc.List() {
				if pids[p.PID] && p.Name != "" && !booster.IsProtected(p.Name) && !booster.FullscreenIgnore[p.Name] {
					if _, ok := seen[p.Name]; !ok {
						seen[p.Name] = p.Exe
					}
				}
			}
			type app struct {
				Name string `json:"name"`
				Exe  string `json:"exe"`
			}
			list := make([]app, 0, len(seen))
			for n, e := range seen {
				list = append(list, app{n, e})
			}
			sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
			a.emit("apps", list)
		}()
	})
	b("gbCleanScan", func() {
		if !a.cleanBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer a.cleanBusy.Store(false)
			age := a.store.Get().CleanMinAgeHours
			a.targetMu.Lock()
			targets := a.targets
			a.targetMu.Unlock()
			for _, t := range targets {
				t.Scan(age)
			}
			a.emit("clean_scan", targets)
		}()
	})
	b("gbClean", func(keys []string) {
		if !a.cleanBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer a.cleanBusy.Store(false)
			want := config.NameSet(keys)
			age := a.store.Get().CleanMinAgeHours
			var total booster.CleanResult
			a.targetMu.Lock()
			targets := a.targets
			a.targetMu.Unlock()
			for _, t := range targets {
				if !want[t.Key] {
					continue
				}
				a.emit("clean_progress", i18n.T("جاري تنظيف: ")+t.Title+" ...")
				r := t.Clean(age, func(s string) { a.emit("clean_progress", s) })
				config.Logf(i18n.T("تنظيف [%s]: حذف %d ملف، تحرر %s، تم تخطي %d"), t.Title, r.Deleted, booster.HumanSize(r.Freed), r.Skipped)
				total.Deleted += r.Deleted
				total.Freed += r.Freed
				total.Skipped += r.Skipped
			}
			a.emit("clean_done", total)
		}()
	})
	b("gbSpecs", func(force bool) {
		if !a.specsBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer a.specsBusy.Store(false)
			a.emit("specs", sysinfo.Collect(force))
		}()
	})
	b("gbUpdInit", func() {
		go func() {
			v, ok := updater.Version()
			a.emit("upd_ready", map[string]any{"available": ok, "version": v})
		}()
	})
	b("gbUpdScan", func() {
		if !a.updBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer a.updBusy.Store(false)
			list, err := updater.List()
			if err != nil {
				a.emit("upd_list", map[string]any{"error": err.Error()})
				return
			}
			m := make(map[string]updater.Upd, len(list))
			for _, u := range list {
				m[u.ID] = u
			}
			a.updMu.Lock()
			a.updList = m
			a.updMu.Unlock()
			a.emit("upd_list", map[string]any{"items": list})
		}()
	})
	b("gbUpdRun", func(ids []string) {
		if !a.updBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer a.updBusy.Store(false)
			type fail struct {
				Name   string `json:"name"`
				Reason string `json:"reason"`
			}
			var done []string
			var failed []fail
			for _, id := range ids {
				a.updMu.Lock()
				u, found := a.updList[id]
				a.updMu.Unlock()
				if !found {
					continue
				}
				a.emit("upd_item", map[string]string{"id": id, "status": "run"})
				config.Logf(i18n.T("تحديث %s من %s إلى %s ..."), u.Name, u.Current, u.Available)
				if err := updater.Upgrade(id, u.Source); err != nil {
					a.emit("upd_item", map[string]string{"id": id, "status": "fail", "reason": err.Error()})
					failed = append(failed, fail{u.Name, err.Error()})
					config.Logf(i18n.T("فشل تحديث %s: %v"), u.Name, err)
				} else {
					a.emit("upd_item", map[string]string{"id": id, "status": "ok"})
					done = append(done, u.Name)
					config.Logf(i18n.T("تم تحديث %s ✓"), u.Name)
				}
			}
			a.emit("upd_done", map[string]any{"ok": done, "failed": failed})
			a.wv.Dispatch(func() {
				if !a.store.Get().Notify {
					return
				}
				switch {
				case len(failed) == 0 && len(done) > 0:
					a.tray.Notify(i18n.T("تم تحديث البرامج ✓"), fmt.Sprintf(i18n.T("تحدّث %d برنامج بنجاح"), len(done)))
				case len(done) == 0 && len(failed) > 0:
					a.tray.Notify(i18n.T("ما تم التحديث"), fmt.Sprintf(i18n.T("فشل تحديث %d برنامج — شوف التفاصيل"), len(failed)))
				case len(done) > 0 && len(failed) > 0:
					a.tray.Notify(i18n.T("خلص التحديث"), fmt.Sprintf(i18n.T("تحدّث %d، وفشل %d — شوف التفاصيل"), len(done), len(failed)))
				}
			})
		}()
	})
	b("gbSpecsExport", func() {
		go func() {
			text := sysinfo.ExportText(sysinfo.Collect(false))
			dest := filepath.Join(winsys.DesktopDir(), "SmileBooster-Specs.txt")
			if err := os.WriteFile(dest, append([]byte{0xEF, 0xBB, 0xBF}, text...), 0o644); err != nil {
				a.emit("toast", map[string]string{"text": i18n.T("تعذر حفظ الملف"), "kind": "err"})
				return
			}
			winsys.OpenURL(dest)
			a.emit("toast", map[string]string{"text": i18n.T("تم حفظ المواصفات على سطح المكتب ✓")})
		}()
	})
	b("gbSettingsBackup", func() {
		go func() {
			data, err := os.ReadFile(a.store.Path())
			if err != nil {
				data, err = json.MarshalIndent(a.store.Get(), "", "  ")
			}
			if err != nil {
				a.emit("toast", map[string]string{"text": i18n.T("تعذر قراءة الإعدادات"), "kind": "err"})
				return
			}
			dest := filepath.Join(winsys.DesktopDir(), "SmileBooster-settings-backup.json")
			if err := os.WriteFile(dest, data, 0o644); err != nil {
				a.emit("toast", map[string]string{"text": i18n.T("تعذر حفظ النسخة"), "kind": "err"})
				return
			}
			winsys.OpenURL(winsys.DesktopDir())
			a.emit("toast", map[string]string{"text": i18n.T("تم حفظ نسخة من الإعدادات على سطح المكتب ✓")})
		}()
	})
	b("gbSettingsImport", func() {
		go func() {
			path, ok := winsys.PickOpenFile(i18n.T("اختر ملف نسخة الإعدادات"), i18n.T("ملف الإعدادات"), "*.json")
			if !ok {
				return
			}
			data, err := os.ReadFile(path)
			if err != nil {
				a.emit("toast", map[string]string{"text": i18n.T("تعذر فتح الملف"), "kind": "err"})
				return
			}
			var ns config.Settings
			if json.Unmarshal(data, &ns) != nil {
				a.emit("toast", map[string]string{"text": i18n.T("الملف غير صالح"), "kind": "err"})
				return
			}
			a.store.Replace(ns)
			a.wv.Dispatch(func() { a.overlay.Refresh() })
			a.emit("settings", a.store.Get())
			a.emit("toast", map[string]string{"text": i18n.T("تم استرجاع الإعدادات ✓")})
			config.Logf(i18n.T("تم استرجاع الإعدادات من %s"), filepath.Base(path))
		}()
	})
	b("gbNetCheck", func() {
		if !a.netBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer a.netBusy.Store(false)
			a.emit("net_result", map[string]any{"action": "check", "result": pctools.NetworkCheck()})
		}()
	})
	b("gbNetFix", func(action, server string) {
		if !a.netBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer a.netBusy.Store(false)
			a.emit("net_result", map[string]any{"action": action, "result": pctools.NetAction(action, server)})
		}()
	})
	b("gbNetLast", func() map[string]any {
		return map[string]any{"result": pctools.NetLast(), "speeds": pctools.SpeedHistory(), "busy": a.netBusy.Load()}
	})
	b("gbNetSpeed", func() {
		if !a.netBusy.CompareAndSwap(false, true) {
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		a.speedStop.Store(&cancel)
		go func() {
			defer a.netBusy.Store(false)
			defer cancel()
			var last time.Time
			r, hist := pctools.RunSpeedTest(ctx, func(stage string, v float64) {
				if time.Since(last) < 200*time.Millisecond {
					return
				}
				last = time.Now()
				a.emit("net_speed_progress", map[string]any{"stage": stage, "value": v})
			})
			if ctx.Err() != nil {
				r = pctools.SpeedResult{Err: i18n.T("وقف الاختبار لأنك طلعت من صفحته.")}
			}
			a.emit("net_speed", map[string]any{"result": r, "history": hist})
		}()
	})
	// The speed test and the line watch only run while their page is open.
	b("gbNetLeave", func() {
		if c := a.speedStop.Swap(nil); c != nil {
			(*c)()
		}
		if lineMon.on.Load() {
			a.lineWatchStop()
		}
	})
	a.bindRecorder(b)
	a.bindTools(b)
	a.bindColor(b)
	a.bindUpdate(b)
	a.bindNvDriver(b)
	a.bindPreStream(b)
	a.bindMaint(b)
	a.bindMeters(b)
	a.bindReplay(b)
	a.bindLibrary(b)
	a.bindMoments(b)
	a.bindScreenTr(b)
	a.bindPhone(b)
	a.bindMontage(b)
	a.bindGameTools(b)
	a.bindReport(b)
	a.bindChanges(b)
	a.bindPreview(b)
	a.bindEase(b)
	a.bindLauncher(b)
	a.bindPlay(b)
	a.bindReady(b)
	a.bindTwitchTest(b)
	a.bindRepair(b)
	a.bindLineMon(b)
	b("gbMemory", func() winsys.MemStatus { return winsys.Memory() })
	b("gbFreeRAM", func() { go a.freeRAM() })
	b("gbUsage", func() Usage { return measureUsage() })
	b("gbOverlay", func(action string) {
		switch action {
		case "toggle":
			a.toggleOverlay()
		case "reset":
			a.overlay.ResetPosition()
		case "move":
			a.overlay.ToggleMove()
		default:
			a.overlay.Refresh()
		}
	})
	b("gbPowerShell", func(admin bool) { winsys.OpenPowerShell(admin, "") })
	b("gbShowLog", func(on bool) config.Settings {
		a.store.Update(func(s *config.Settings) { s.ShowConsole = on })
		winsys.ShowLogPowerShell(on, config.Log.Path())
		return a.store.Get()
	})
	b("gbStartup", func(on bool) {
		go func() {
			ok := winsys.SetStartup(on)
			a.emit("startup", map[string]bool{"ok": ok, "on": winsys.TaskExists(winsys.StartupTask)})
			if ok {
				config.Logf(i18n.T("التشغيل مع ويندوز: %v"), on)
			}
		}()
	})
	b("gbInstallPawnIO", func() {
		go func() {
			setup := filepath.Join(filepath.Dir(winsys.ExePath()), "PawnIO_setup.exe")
			if _, err := os.Stat(setup); err != nil {
				winsys.OpenURL("https://pawnio.eu/")
				return
			}
			cmd := exec.Command(setup, "-install")
			if err := cmd.Run(); err != nil {
				config.Logf(i18n.T("تثبيت PawnIO: %v"), err)
			}
			v := winsys.PawnIOVersion()
			config.Logf("PawnIO: %s", v)
			a.emit("pawnio", v)
		}()
	})
	b("gbOpen", func(what string) {
		switch what {
		case "data":
			winsys.OpenURL(config.Dir())
		case "log":
			winsys.OpenURL(config.Log.Path())
		}
	})
	b("gbOpenURL", func(u string) {
		if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "ms-windows-store:") {
			winsys.OpenURL(u)
		}
	})
	b("gbRestartAdmin", func() {
		if winsys.RelaunchAsAdmin([]string{"--no-single"}) {
			a.quit()
		}
	})
	b("gbQuit", func() { a.quit() })
}
