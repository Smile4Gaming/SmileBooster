//go:build windows

package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/booster"
	"gamebooster/internal/config"
	"gamebooster/internal/display"
	"gamebooster/internal/i18n"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

// Screen colours. What each screen shows is, in this order: the setting being
// edited on the colours page, the profile linked to the game that is running, the
// profile the user chose, or normal colours.

// Commands from a second copy (Stream Deck shortcuts) go through a file and an
// event: "color <name>" or "rec toggle" / "rec marker".
const cmdEventName = `Local\SmileBoosterCmd`

func cmdFile() string { return filepath.Join(config.Dir(), "command.txt") }

type colorState struct {
	mu      sync.Mutex
	preview map[string]config.ColorAdjust // screen -> unsaved setting on the page
	game    map[string]string             // screen -> profile of the running game
	shown   map[string]bool               // screens we changed (so "normal" is put back once)
}

func (a *App) initColor() {
	a.color = &colorState{preview: map[string]config.ColorAdjust{}, game: map[string]string{}, shown: map[string]bool{}}
	display.AllowFullRange()
	go func() {
		a.applyColors()
		a.colorWatch()
	}()
	go a.commands()
}

// colorTarget is what one screen should show.
type colorTarget struct {
	adj  config.ColorAdjust
	ramp *display.Ramp // a Color Management profile's curve (nil = made from adj)
}

func (t colorTarget) neutral() bool { return t.ramp == nil && t.adj.IsNeutral() }

func (t colorTarget) apply(dev string) error {
	if t.ramp != nil {
		return display.ApplyRamp(dev, *t.ramp)
	}
	return display.Apply(dev, t.adj)
}

func (t colorTarget) matches(dev string) bool {
	if t.ramp != nil {
		return display.RampMatches(dev, *t.ramp)
	}
	return display.Matches(dev, t.adj)
}

func profileRamp(p config.ColorProfile) *display.Ramp {
	r, _ := display.RampFromSlice(p.Ramp)
	return r
}

func targetOf(p config.ColorProfile) colorTarget {
	return colorTarget{adj: p.Adjust, ramp: profileRamp(p)}
}

// iccName is the Color Management file of a profile ("" for normal colours).
func iccName(s config.Settings, name string) string {
	p, ok := s.ColorProfileByName(name)
	if !ok {
		return ""
	}
	if p.ICC != "" {
		return p.ICC
	}
	return display.ProfileFileName(p.Name)
}

// allICC lists the profile files taken off a screen for "normal colours": Smile
// Booster's own, and ones from Color Management that weren't linked to it before.
func allICC(s config.Settings, dev string) []string {
	var out []string
	for _, p := range s.ColorProfiles {
		switch {
		case p.ICC == "":
			out = append(out, display.ProfileFileName(p.Name))
		case !p.Linked && strings.EqualFold(p.Monitor, dev):
			out = append(out, p.ICC)
		}
	}
	return out
}

// desired returns what each screen should show now.
func (a *App) desired() map[string]colorTarget {
	s := a.store.Get()
	a.color.mu.Lock()
	defer a.color.mu.Unlock()
	out := map[string]colorTarget{}
	for _, sc := range display.Screens() {
		t := colorTarget{adj: config.NeutralColor()}
		name := s.ColorActive[sc.Device]
		if g := a.color.game[sc.Device]; g != "" {
			name = g
		}
		if p, ok := s.ColorProfileByName(name); ok {
			t = targetOf(p)
		}
		if p, ok := a.color.preview[sc.Device]; ok {
			t = colorTarget{adj: p}
		}
		out[sc.Device] = t
	}
	return out
}

// applyColors puts the desired colours on every screen we need to touch.
func (a *App) applyColors() {
	for dev, t := range a.desired() {
		a.color.mu.Lock()
		touched := a.color.shown[dev]
		a.color.mu.Unlock()
		if t.neutral() && !touched {
			continue // never fight other apps (Night light, f.lux) on screens we never changed
		}
		if err := t.apply(dev); err != nil {
			config.Logf("%s", i18n.T("ما قدرنا نغيّر ألوان الشاشة ")+dev)
		}
		a.color.mu.Lock()
		a.color.shown[dev] = !t.neutral()
		a.color.mu.Unlock()
	}
}

// colorWatch puts a profile back when Windows resets the colours (display change,
// UAC prompt, waking from sleep).
func (a *App) colorWatch() {
	tk := time.NewTicker(3 * time.Second)
	defer tk.Stop()
	for range tk.C {
		if a.quitting.Load() {
			return
		}
		for dev, t := range a.desired() {
			if !t.neutral() && !t.matches(dev) {
				_ = t.apply(dev)
			}
		}
	}
}

// colorOnState switches to a game's profile while it runs and back afterwards.
func (a *App) colorOnState(st booster.State) {
	s := a.store.Get()
	game := map[string]string{}
	if st.Active {
		for _, g := range st.Games {
			if name := s.ColorGames[strings.ToLower(g)]; name != "" {
				if p, ok := s.ColorProfileByName(name); ok {
					game[p.Monitor] = p.Name
				}
			}
		}
	}
	a.color.mu.Lock()
	changed := len(game) != len(a.color.game)
	for k, v := range game {
		if a.color.game[k] != v {
			changed = true
		}
	}
	a.color.game = game
	a.color.mu.Unlock()
	if changed {
		go a.applyColors()
	}
}

// useColor makes a profile the chosen one for its screen ("" for normal on dev).
func (a *App) useColor(name, dev string) bool {
	s := a.store.Get()
	if name != "" {
		p, ok := s.ColorProfileByName(name)
		if !ok {
			return false
		}
		name, dev = p.Name, p.Monitor
	}
	a.store.Update(func(s *config.Settings) { s.ColorActive[dev] = name })
	a.color.mu.Lock()
	delete(a.color.preview, dev)
	a.color.mu.Unlock()
	a.applyColors()
	st := a.store.Get()
	go display.UseProfile(dev, iccName(st, name), allICC(st, dev))
	a.emit("color_changed", a.colorInfo())
	return true
}

// colorCommand runs a command from the Stream Deck / command line:
// a profile name, "normal" (every screen) or "next" (next profile on the main screen).
func (a *App) colorCommand(cmd string) {
	cmd = strings.TrimSpace(cmd)
	s := a.store.Get()
	switch strings.ToLower(cmd) {
	case "":
		return
	case "normal", "default", "reset":
		for _, sc := range display.Screens() {
			a.useColor("", sc.Device)
		}
		return
	case "next":
		dev := ""
		for _, sc := range display.Screens() {
			if sc.Primary || dev == "" {
				dev = sc.Device
			}
		}
		var list []string
		for _, p := range s.ColorProfiles {
			if strings.EqualFold(p.Monitor, dev) {
				list = append(list, p.Name)
			}
		}
		next := ""
		cur := s.ColorActive[dev]
		for i, n := range list {
			if strings.EqualFold(n, cur) {
				if i+1 < len(list) {
					next = list[i+1]
				}
				a.useColor(next, dev)
				return
			}
		}
		if len(list) > 0 {
			next = list[0]
		}
		a.useColor(next, dev)
		return
	}
	if !a.useColor(cmd, "") {
		config.Logf("%s", i18n.T("ما لقينا بروفايل ألوان بهالاسم: ")+cmd)
	}
}

// commands waits for commands from a second copy started by the Stream Deck. A
// recording command left by a copy that had to start the program first is run
// once the program is ready.
func (a *App) commands() {
	sd, err := windows.SecurityDescriptorFromString("D:(A;;GA;;;WD)S:(ML;;NW;;;LW)")
	if err != nil {
		return
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	ev, err := windows.CreateEvent(sa, 0, 0, w32.Str(cmdEventName))
	if err != nil {
		return
	}
	if st, err := os.Stat(cmdFile()); err == nil && time.Since(st.ModTime()) < time.Minute {
		time.Sleep(2 * time.Second) // let the recorder and screens settle
		a.runCommandFile()
	}
	for {
		if r, err := windows.WaitForSingleObject(ev, windows.INFINITE); err != nil || r != windows.WAIT_OBJECT_0 {
			return
		}
		a.runCommandFile()
	}
}

func (a *App) runCommandFile() {
	b, err := os.ReadFile(cmdFile())
	_ = os.Remove(cmdFile())
	if err != nil {
		return
	}
	kind, value, _ := strings.Cut(strings.TrimSpace(string(b)), " ")
	switch kind {
	case "color":
		a.colorCommand(value)
	case "theme": // the studio changed the colours
		a.store.Refresh()
		a.emit("theme", a.store.Get().Theme)
	case "saved": // the studio finished saving a video
		if a.store.Get().Notify {
			a.wv.Dispatch(func() { a.tray.Notify(i18n.T("انحفظ الفيديو ✓"), value) })
		}
	case "lib": // the studio saved a clip
		a.emit("rec_clips", a.rec.Library().List())
	case "rec":
		if value == "replay" {
			go a.replaySave("deck")
			return
		}
		a.wv.Dispatch(func() {
			if value == "marker" {
				a.recMarker()
			} else {
				a.recToggle()
			}
		})
	}
}

// PendingCommand is the kind of a Stream Deck command waiting for the program to
// start ("" when there is none).
func PendingCommand() string {
	st, err := os.Stat(cmdFile())
	if err != nil || time.Since(st.ModTime()) > time.Minute {
		return ""
	}
	b, _ := os.ReadFile(cmdFile())
	kind, _, _ := strings.Cut(strings.TrimSpace(string(b)), " ")
	return kind
}

// SendCommand hands "color <x>" / "rec <x>" to the running program. It returns
// false when the program isn't running; the command stays in the file so the
// program runs it when it starts.
func SendCommand(kind, value string) bool {
	_ = os.WriteFile(cmdFile(), []byte(kind+" "+value), 0o644)
	ev, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, w32.Str(cmdEventName))
	if err != nil {
		return false
	}
	_ = windows.SetEvent(ev)
	windows.CloseHandle(ev)
	return true
}

// NotifyRunning hands a command to the running program and does nothing when
// it isn't running (used by the studio to refresh the clip list).
func NotifyRunning(kind, value string) {
	ev, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, w32.Str(cmdEventName))
	if err != nil {
		return
	}
	defer windows.CloseHandle(ev)
	if os.WriteFile(cmdFile(), []byte(kind+" "+value), 0o644) == nil {
		_ = windows.SetEvent(ev)
	}
}

// ColorCommand is what "SmileBooster.exe --color <name>" does: hand the command to
// the running program, or (when it isn't running) apply it straight away.
func ColorCommand(cmd string) {
	if SendCommand("color", cmd) {
		return
	}
	_ = os.Remove(cmdFile())
	dir := config.Dir()
	store := config.Open(filepath.Join(dir, "settings.json"), config.Defaults(false))
	s := store.Get()
	apply := func(dev, name string) {
		adj := config.NeutralColor()
		if p, ok := s.ColorProfileByName(name); ok {
			adj, name = p.Adjust, p.Name
			if r := profileRamp(p); r != nil {
				_ = display.ApplyRamp(dev, *r)
			} else {
				_ = display.Apply(dev, adj)
			}
		} else {
			_ = display.Apply(dev, adj)
		}
		display.UseProfile(dev, iccName(s, name), allICC(s, dev))
		store.Update(func(st *config.Settings) { st.ColorActive[dev] = name })
	}
	switch strings.ToLower(strings.TrimSpace(cmd)) {
	case "normal", "default", "reset":
		for _, sc := range display.Screens() {
			apply(sc.Device, "")
		}
	case "next":
		// "next" needs the running program to know the order
	default:
		if p, ok := s.ColorProfileByName(cmd); ok {
			apply(p.Monitor, p.Name)
		}
	}
}

// ---------------------------------------------------------------- page bindings

func (a *App) colorInfo() map[string]any {
	s := a.store.Get()
	exe, _ := os.Executable()
	games := append([]string{}, s.Games...)
	for _, g := range a.currentState().Games {
		games = append(games, g)
	}
	for g := range s.ColorGames {
		games = append(games, g)
	}
	return map[string]any{
		"screens":  display.Screens(),
		"profiles": s.ColorProfiles,
		"active":   s.ColorActive,
		"games":    s.ColorGames,
		"known":    games,
		"exe":      exe,
		"current":  a.currentAdjust(),
	}
}

// currentAdjust is the slider position for each screen (normal for a profile
// taken from Color Management, which the sliders can't show).
func (a *App) currentAdjust() map[string]config.ColorAdjust {
	out := map[string]config.ColorAdjust{}
	for dev, t := range a.desired() {
		if t.ramp != nil {
			out[dev] = config.NeutralColor()
		} else {
			out[dev] = t.adj
		}
	}
	return out
}

func (a *App) bindColor(b func(string, any)) {
	b("gbColorLoad", func() map[string]any { return a.colorInfo() })
	b("gbColorPreview", func(dev string, adj config.ColorAdjust) bool {
		adj = adj.Clamp()
		a.color.mu.Lock()
		a.color.preview[dev] = adj
		a.color.shown[dev] = true
		a.color.mu.Unlock()
		return display.Apply(dev, adj) == nil
	})
	b("gbColorEndPreview", func(dev string) {
		a.color.mu.Lock()
		delete(a.color.preview, dev)
		a.color.mu.Unlock()
		a.applyColors()
	})
	b("gbColorSave", func(name, dev, model string, adj config.ColorAdjust) map[string]any {
		name = strings.TrimSpace(strings.NewReplacer(`"`, "", "\n", " ", "\r", " ").Replace(name))
		if name == "" || len([]rune(name)) > 40 {
			return a.colorInfo()
		}
		adj = adj.Clamp()
		a.store.Update(func(s *config.Settings) {
			p := config.ColorProfile{Name: name, Monitor: dev, Model: model, Adjust: adj}
			for i := range s.ColorProfiles {
				if strings.EqualFold(s.ColorProfiles[i].Name, name) {
					s.ColorProfiles[i] = p
					return
				}
			}
			s.ColorProfiles = append(s.ColorProfiles, p)
		})
		if err := display.InstallProfile(dev, name, display.RampFor(adj)); err != nil {
			config.Logf("%s %v", i18n.T("ما قدرنا نضيف البروفايل لإدارة الألوان بالويندوز:"), err)
		}
		a.useColor(name, dev)
		a.syncColorShortcuts()
		config.Logf("%s", i18n.T("انحفظ بروفايل الألوان: ")+name)
		return a.colorInfo()
	})
	b("gbColorUse", func(name string) map[string]any {
		a.useColor(name, "")
		return a.colorInfo()
	})
	b("gbColorNormal", func(dev string) map[string]any {
		a.useColor("", dev)
		return a.colorInfo()
	})
	b("gbColorDelete", func(name string) map[string]any {
		s := a.store.Get()
		p, ok := s.ColorProfileByName(name)
		if !ok {
			return a.colorInfo()
		}
		a.store.Update(func(s *config.Settings) {
			out := s.ColorProfiles[:0]
			for _, x := range s.ColorProfiles {
				if !strings.EqualFold(x.Name, p.Name) {
					out = append(out, x)
				}
			}
			s.ColorProfiles = out
			for dev, n := range s.ColorActive {
				if strings.EqualFold(n, p.Name) {
					s.ColorActive[dev] = ""
				}
			}
			for g, n := range s.ColorGames {
				if strings.EqualFold(n, p.Name) {
					delete(s.ColorGames, g)
				}
			}
		})
		switch {
		case p.ICC == "":
			go display.RemoveProfile(p.Monitor, p.Name)
		case !p.Linked: // a profile from Color Management keeps its file, just unlinked again
			go display.UseProfile(p.Monitor, "", []string{p.ICC})
		}
		a.applyColors()
		a.syncColorShortcuts()
		return a.colorInfo()
	})
	b("gbColorGame", func(exe, name string) map[string]any {
		exe = strings.ToLower(strings.TrimSpace(exe))
		if exe != "" {
			a.store.Update(func(s *config.Settings) {
				if name == "" {
					delete(s.ColorGames, exe)
				} else {
					s.ColorGames[exe] = name
				}
			})
			a.colorOnState(a.currentState())
		}
		return a.colorInfo()
	})
	b("gbColorCMList", func(dev string) []display.ICCInfo { return display.ListProfiles(dev) })
	b("gbColorCMOpen", func() bool { return display.OpenColorManagement() == nil })
	b("gbColorImport", func(dev, file string) map[string]any {
		info, ok := display.ReadProfile(file)
		if !ok {
			return a.colorInfo()
		}
		for _, x := range display.ListProfiles(dev) {
			if strings.EqualFold(x.File, info.File) {
				info.Linked = x.Linked
			}
		}
		model := ""
		for _, sc := range display.Screens() {
			if sc.Device == dev {
				model = sc.Name
			}
		}
		a.store.Update(func(s *config.Settings) {
			name := strings.TrimSpace(strings.ReplaceAll(info.Name, `"`, ""))
			if len([]rune(name)) > 40 {
				name = string([]rune(name)[:40])
			}
			base := name
			for i := 2; ; i++ {
				if _, taken := s.ColorProfileByName(name); !taken {
					break
				}
				name = fmt.Sprintf("%s %d", base, i)
			}
			p := config.ColorProfile{Name: name, Monitor: dev, Model: model, Adjust: config.NeutralColor(), ICC: info.File, Linked: info.Linked}
			if r := info.Curve(); r != nil {
				p.Ramp = display.RampToSlice(*r)
			}
			s.ColorProfiles = append(s.ColorProfiles, p)
		})
		a.syncColorShortcuts()
		config.Logf("%s", i18n.T("انضاف بروفايل من إدارة الألوان: ")+info.Name)
		return a.colorInfo()
	})
	b("gbCopyText", func(text string) bool { return setClipboard(a.hwnd, text) })
	b("gbColorShortcuts", func() string {
		dir := a.syncColorShortcuts()
		_ = exec.Command("explorer.exe", dir).Start()
		return dir
	})
}

// syncColorShortcuts makes one shortcut per profile (plus "normal" and "next") in a
// folder: drag a shortcut onto a Stream Deck key and the key switches to it.
func (a *App) syncColorShortcuts() string {
	dir := filepath.Join(config.Dir(), "Stream Deck")
	_ = os.MkdirAll(dir, 0o755)
	if old, _ := filepath.Glob(filepath.Join(dir, "*.lnk")); len(old) > 0 {
		for _, f := range old {
			_ = os.Remove(f)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return dir
	}
	mk := func(name, args string) {
		clean := strings.Map(func(r rune) rune {
			if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
				return '_'
			}
			return r
		}, name)
		_ = winsys.CreateShortcut(filepath.Join(dir, clean+".lnk"), exe, args, filepath.Dir(exe), exe, "Smile Booster")
	}
	mk(i18n.T("تسجيل - ابدأ أو أوقف"), "--rec toggle")
	mk(i18n.T("تسجيل - علامة"), "--rec marker")
	mk(i18n.T("الإعادة الفورية - احفظ"), "--rec replay")
	mk(i18n.T("ألوان عادية"), "--color normal")
	mk(i18n.T("البروفايل اللي بعده"), "--color next")
	for _, p := range a.store.Get().ColorProfiles {
		mk(p.Name, `--color "`+p.Name+`"`)
	}
	return dir
}

// ---------------------------------------------------------------- clipboard

var (
	procOpenClipboard    = w32.User32.NewProc("OpenClipboard")
	procEmptyClipboard   = w32.User32.NewProc("EmptyClipboard")
	procSetClipboardData = w32.User32.NewProc("SetClipboardData")
	procCloseClipboard   = w32.User32.NewProc("CloseClipboard")
	procGlobalAlloc      = w32.Kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = w32.Kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = w32.Kernel32.NewProc("GlobalUnlock")
	procMoveMemory       = w32.Kernel32.NewProc("RtlMoveMemory")
)

func setClipboard(owner uintptr, text string) bool {
	u, err := windows.UTF16FromString(text)
	if err != nil {
		return false
	}
	if r, _, _ := procOpenClipboard.Call(owner); r == 0 {
		return false
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	h, _, _ := procGlobalAlloc.Call(0x0002, uintptr(len(u)*2)) // GMEM_MOVEABLE
	if h == 0 {
		return false
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return false
	}
	procMoveMemory.Call(p, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	procGlobalUnlock.Call(h)
	r, _, _ := procSetClipboardData.Call(13, h) // CF_UNICODETEXT
	return r != 0
}
