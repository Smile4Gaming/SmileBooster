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

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"gamebooster/internal/i18n"
	"gamebooster/internal/pctools"
	"gamebooster/internal/proc"
	"gamebooster/internal/winsys"
)

// preItem is one line of the pre-stream check.
type preItem struct {
	ID       string `json:"id"`
	Group    string `json:"group"` // apps | pc | net
	Title    string `json:"title"`
	State    string `json:"state"` // ok | warn | bad | wait
	Detail   string `json:"detail"`
	Fix      string `json:"fix,omitempty"` // what the fix button does
	FixLabel string `json:"fixLabel,omitempty"`
}

type preState struct {
	mu      sync.Mutex
	running bool
	items   []preItem
	when    time.Time
}

// streaming apps the check knows; an app counts only when it is installed
// (its Start menu shortcut exists) or already running
type preApp struct {
	id, name string
	procs    []string
	links    []string
	main     bool // a streaming app (OBS or Streamlabs)
}

var preApps = []preApp{
	{"obs", "OBS Studio", []string{"obs64.exe", "obs32.exe"}, []string{"OBS Studio*.lnk"}, true},
	{"streamlabs", "Streamlabs", []string{"streamlabs obs.exe", "streamlabs desktop.exe"}, []string{"Streamlabs*.lnk"}, true},
	{"discord", "Discord", []string{"discord.exe"}, []string{"Discord.lnk"}, false},
	{"streamdeck", "Stream Deck", []string{"streamdeck.exe"}, []string{"Stream Deck.lnk", "Elgato Stream Deck.lnk"}, false},
	{"goxlr", "GoXLR", []string{"goxlr app.exe"}, []string{"GoXLR App.lnk"}, false},
}

// startMenuLink finds an app's Start menu shortcut.
func startMenuLink(patterns []string) string {
	roots := []string{
		filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs`),
		filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`),
	}
	found := ""
	for _, root := range roots {
		base := strings.Count(root, string(os.PathSeparator))
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || found != "" {
				return filepath.SkipDir
			}
			if d.IsDir() {
				if strings.Count(p, string(os.PathSeparator))-base > 2 {
					return filepath.SkipDir
				}
				return nil
			}
			for _, pat := range patterns {
				if ok, _ := filepath.Match(strings.ToLower(pat), strings.ToLower(d.Name())); ok && !strings.Contains(strings.ToLower(d.Name()), "uninstall") {
					found = p
					return filepath.SkipAll
				}
			}
			return nil
		})
		if found != "" {
			return found
		}
	}
	return ""
}

func (a *App) preApps() []preItem {
	running := map[string]bool{}
	for _, p := range proc.List() {
		running[p.Name] = true
	}
	var out []preItem
	mainInstalled, mainRunning := false, false
	var mainItems []preItem
	for _, ap := range preApps {
		on := false
		for _, n := range ap.procs {
			on = on || running[n]
		}
		link := startMenuLink(ap.links)
		if !on && link == "" {
			continue // not on this PC
		}
		it := preItem{ID: "app:" + ap.id, Group: "apps", Title: ap.name, State: "ok", Detail: i18n.T("شغّال")}
		if !on {
			it.State, it.Detail = "warn", i18n.T("مقفّل. لو بتستخدمه في البث، شغّله.")
			it.Fix, it.FixLabel = "launch:"+ap.id, i18n.T("شغّله")
		}
		if ap.main {
			mainInstalled = true
			mainRunning = mainRunning || on
			mainItems = append(mainItems, it)
			continue
		}
		out = append(out, it)
	}
	if mainInstalled {
		if mainRunning { // one streaming app running is enough
			for _, it := range mainItems {
				if it.State == "ok" {
					out = append([]preItem{it}, out...)
				}
			}
		} else {
			for i := range mainItems {
				mainItems[i].State, mainItems[i].Detail = "bad", i18n.T("برنامج البث مقفّل.")
			}
			out = append(mainItems, out...)
		}
	}
	return out
}

func diskFree(path string) (free uint64, root string) {
	root = filepath.VolumeName(path) + `\`
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0, root
	}
	var avail, total, totalFree uint64
	if windows.GetDiskFreeSpaceEx(p, &avail, &total, &totalFree) != nil {
		return 0, root
	}
	return avail, root
}

func restartPending() bool {
	for _, k := range []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired`,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`,
	} {
		if key, err := registry.OpenKey(registry.LOCAL_MACHINE, k, registry.QUERY_VALUE); err == nil {
			key.Close()
			return true
		}
	}
	return false
}

func tempState(t, warn, hot float64) string {
	switch {
	case t >= hot:
		return "bad"
	case t >= warn:
		return "warn"
	}
	return "ok"
}

func (a *App) prePC() []preItem {
	s := a.store.Get()
	var out []preItem
	r := a.hub.Last()
	if r.CPUTemp != nil {
		st := tempState(*r.CPUTemp, s.TempWarnCPU, s.TempHotCPU)
		d := fmt.Sprintf(i18n.T("%.0f° وهي طبيعية"), *r.CPUTemp)
		if st != "ok" {
			d = fmt.Sprintf(i18n.T("%.0f° وهي عالية قبل لا تبدأ. شيّك على التبريد والبرامج الشغالة."), *r.CPUTemp)
		}
		out = append(out, preItem{ID: "cpu", Group: "pc", Title: i18n.T("حرارة المعالج"), State: st, Detail: d})
	}
	if r.GPUTemp != nil {
		st := tempState(*r.GPUTemp, s.TempWarnGPU, s.TempHotGPU)
		d := fmt.Sprintf(i18n.T("%.0f° وهي طبيعية"), *r.GPUTemp)
		if st != "ok" {
			d = fmt.Sprintf(i18n.T("%.0f° وهي عالية قبل لا تبدأ. شيّك على التبريد والبرامج الشغالة."), *r.GPUTemp)
		}
		out = append(out, preItem{ID: "gpu", Group: "pc", Title: i18n.T("حرارة كرت الشاشة"), State: st, Detail: d})
	}
	if m := winsys.Memory(); m.TotalMB > 0 {
		it := preItem{ID: "ram", Group: "pc", Title: i18n.T("الرام"), State: "ok",
			Detail: fmt.Sprintf(i18n.T("مستخدم %.0f%%، والفاضي %.1f قيقا"), m.Percent, m.AvailableMB/1024)}
		if m.Percent >= 80 {
			it.State = "warn"
			if m.Percent >= 90 {
				it.State = "bad"
			}
			it.Fix, it.FixLabel = "ram", i18n.T("فضّي الرام")
		}
		out = append(out, it)
	}
	folder := s.Rec.Folder
	if folder == "" {
		home, _ := os.UserHomeDir()
		folder = filepath.Join(home, "Videos")
	}
	if free, root := diskFree(folder); free > 0 {
		gb := float64(free) / (1 << 30)
		it := preItem{ID: "disk", Group: "pc", Title: i18n.T("مساحة التصوير"), State: "ok",
			Detail: fmt.Sprintf(i18n.T("فيه %.0f قيقا فاضية في القرص %s"), gb, root)}
		if gb < 20 {
			it.State, it.Fix, it.FixLabel = "warn", "clean", i18n.T("نظّف الملفات المؤقتة")
			if gb < 5 {
				it.State = "bad"
			}
			it.Detail += i18n.T("، وهي قليلة للتصوير.")
		}
		out = append(out, it)
	}
	game := preItem{ID: "game", Group: "pc", Title: i18n.T("وضع اللعب"), State: "ok"}
	switch {
	case a.ctrl.State().Active:
		game.Detail = i18n.T("شغّال")
	case s.AutoBoost:
		game.Detail = i18n.T("بيشتغل لحاله أول ما تفتح اللعبة")
	default:
		game.State, game.Detail = "warn", i18n.T("مطفي، والتشغيل التلقائي مطفي بعد.")
		game.Fix, game.FixLabel = "game", i18n.T("شغّله")
	}
	out = append(out, game)
	if restartPending() {
		out = append(out, preItem{ID: "restart", Group: "pc", Title: i18n.T("تحديث الويندوز"), State: "warn",
			Detail: i18n.T("الويندوز ينتظر إعادة تشغيل. سوّ ريستارت قبل البث، عشان ما يعيد التشغيل بنصه.")})
	}
	return out
}

func (a *App) preNet(progress func()) preItem {
	r := pctools.SpeedTest(func(string, float64) { progress() })
	it := preItem{ID: "net", Group: "net", Title: i18n.T("الإنترنت")}
	if !r.OK {
		it.State, it.Detail = "bad", i18n.T("ما قدرنا نفحص الإنترنت. تأكد إنك متصل.")
		return it
	}
	it.Detail = fmt.Sprintf(i18n.T("البنج %.0f ms، والرفع %.1f ميقابت"), r.Ping, r.Up)
	it.State = "ok"
	switch {
	case r.Up < 5 || r.Ping >= 100:
		it.State = "bad"
		it.Detail += i18n.T(". الرفع ضعيف للبث، خفّض جودة البث أو سكّر التحميلات.")
	case r.Up < 10 || r.Ping >= 50:
		it.State = "warn"
		it.Detail += i18n.T(". يمشي، بس لو البث قطّع خفّض الجودة.")
	}
	return it
}

func (a *App) preEmit() {
	a.pre.mu.Lock()
	m := map[string]any{"running": a.pre.running, "items": append([]preItem(nil), a.pre.items...)}
	if !a.pre.when.IsZero() {
		m["when"] = a.pre.when.Format("15:04")
	}
	a.pre.mu.Unlock()
	a.emit("prestream", m)
}

// runPreStream checks everything a stream needs, quick checks first, then the internet.
func (a *App) runPreStream() {
	a.pre.mu.Lock()
	if a.pre.running {
		a.pre.mu.Unlock()
		return
	}
	a.pre.running = true
	a.pre.items = nil
	a.pre.mu.Unlock()
	items := append(a.preApps(), a.prePC()...)
	net := preItem{ID: "net", Group: "net", Title: i18n.T("الإنترنت"), State: "wait", Detail: i18n.T("يفحص البنج وسرعة الرفع...")}
	a.pre.mu.Lock()
	a.pre.items = append([]preItem{net}, items...)
	a.pre.mu.Unlock()
	a.preEmit()
	net = a.preNet(func() {})
	a.pre.mu.Lock()
	a.pre.items[0] = net
	a.pre.running, a.pre.when = false, time.Now()
	a.pre.mu.Unlock()
	a.preEmit()
}

func (a *App) preReplace(it preItem) {
	a.pre.mu.Lock()
	for i := range a.pre.items {
		if a.pre.items[i].ID == it.ID {
			a.pre.items[i] = it
		}
	}
	a.pre.mu.Unlock()
	a.preEmit()
}

// preFix runs one fix button, then checks that line again.
func (a *App) preFix(fix string) {
	switch {
	case strings.HasPrefix(fix, "launch:"):
		id := strings.TrimPrefix(fix, "launch:")
		for _, ap := range preApps {
			if ap.id == id {
				if link := startMenuLink(ap.links); link != "" {
					// through Explorer, so the app runs as the user and not as admin
					_ = exec.Command("explorer.exe", link).Start()
				}
			}
		}
		time.Sleep(6 * time.Second)
		for _, it := range a.preApps() {
			a.preReplace(it)
		}
	case fix == "ram":
		a.freeRAM()
		time.Sleep(time.Second)
		for _, it := range a.prePC() {
			if it.ID == "ram" {
				a.preReplace(it)
			}
		}
	case fix == "game":
		if !a.ctrl.State().Active {
			a.ctrl.Toggle()
			a.emit("state", a.ctrl.State())
		}
		for _, it := range a.prePC() {
			if it.ID == "game" {
				a.preReplace(it)
			}
		}
	}
}

func (a *App) bindPreStream(b func(string, any)) {
	b("gbPreStream", func() { go a.runPreStream() })
	b("gbPreFix", func(fix string) { go a.preFix(fix) })
}
