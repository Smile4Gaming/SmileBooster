//go:build windows

package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/nvdriver"
	"gamebooster/internal/sysdir"
	"gamebooster/internal/winsys"
)

// nvState is where the NVIDIA driver check stands.
type nvState struct {
	mu        sync.Mutex
	vendor    string // nvidia | amd | intel ("" = none found)
	gpu       string
	installed string
	latest    *nvdriver.Driver
	ageDays   int    // AMD / Intel: how old the installed driver is (-1 unknown)
	page      string // AMD / Intel: the official driver page
	checking  bool
	err       string
	checked   time.Time
}

// otherAdapters lists the graphics cards Windows knows (for AMD and Intel).
func otherAdapters() []nvdriver.Adapter {
	script := `Get-CimInstance Win32_VideoController | ForEach-Object { [pscustomobject]@{ n = [string]$_.Name; v = [string]$_.DriverVersion; ` +
		`d = $(if ($_.DriverDate) { $_.DriverDate.ToString('yyyy-MM-dd') } else { '' }); c = [string]$_.AdapterCompatibility } } | ConvertTo-Json -Compress`
	out, err := winsys.RunHidden(30*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	if err != nil {
		return nil
	}
	return nvdriver.ParseAdapters([]byte(strings.TrimSpace(string(out))))
}

// oldDismissKey marks "don't remind me" for an AMD / Intel driver that is only old.
func oldDismissKey(version string) string { return "old:" + version }

// nvidiaSMI reads the installed driver and the card name ("" when there is no NVIDIA card).
func nvidiaSMI() (version, gpu string) {
	smi := filepath.Join(sysdir.System(), "nvidia-smi.exe")
	if _, err := os.Stat(smi); err != nil {
		return "", ""
	}
	out, err := winsys.RunHidden(15*time.Second, smi, "--query-gpu=driver_version,name", "--format=csv,noheader")
	if err != nil {
		return "", ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	v, name, _ := strings.Cut(line, ",")
	return nvdriver.ParseSMI(v), strings.TrimSpace(name)
}

func (a *App) initNvDriver() {
	a.nv = &nvState{}
	go func() {
		time.Sleep(90 * time.Second)
		for !a.quitting.Load() {
			if !a.store.Get().NvCheckOff {
				a.checkNvDriver(false)
			}
			time.Sleep(24 * time.Hour)
		}
	}()
}

func (a *App) nvInfo() map[string]any {
	n := a.nv
	n.mu.Lock()
	defer n.mu.Unlock()
	s := a.store.Get()
	m := map[string]any{"gpu": n.gpu, "installed": n.installed, "checking": n.checking, "err": n.err, "auto": !s.NvCheckOff,
		"vendor": n.vendor, "age_days": n.ageDays}
	if !n.checked.IsZero() {
		m["checked"] = n.checked.Format("2006-01-02 15:04")
	}
	switch {
	case n.latest != nil:
		m["latest"], m["name"], m["page"] = n.latest.Version, n.latest.Name, n.latest.Page
		newer := n.installed != "" && n.newer()
		m["newer"] = newer
		m["banner"] = newer && s.NvDismissed != n.latest.Version
	case n.vendor == "amd" || n.vendor == "intel": // no newest version known: an old driver is pointed out
		old := n.ageDays >= int(nvdriver.OldAfter.Hours()/24)
		m["old"], m["page"] = old, n.page
		m["banner"] = old && s.NvDismissed != oldDismissKey(n.installed)
	}
	return m
}

// checkNvDriver compares the installed NVIDIA driver with the newest one. A check
// the owner didn't ask for stays quiet when it fails and announces a version once.
func (a *App) checkNvDriver(manual bool) {
	a.nv.mu.Lock()
	if a.nv.checking {
		a.nv.mu.Unlock()
		return
	}
	a.nv.checking, a.nv.err = true, ""
	a.nv.mu.Unlock()
	a.emit("nv_state", a.nvInfo())
	done := func(f func(n *nvState)) {
		a.nv.mu.Lock()
		a.nv.checking = false
		f(a.nv)
		a.nv.mu.Unlock()
		a.emit("nv_state", a.nvInfo())
	}
	ver, gpu := nvidiaSMI()
	if ver == "" {
		a.checkOtherDriver(manual, done)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	s := a.store.Get()
	p := nvdriver.Product{PSID: s.NvPSID, PFID: s.NvPFID}
	if p.PSID == 0 || p.PFID == 0 {
		p = nvdriver.FindProduct(ctx, gpu)
		a.store.Update(func(s *config.Settings) { s.NvPSID, s.NvPFID = p.PSID, p.PFID })
	}
	d, err := nvdriver.Latest(ctx, p)
	if err != nil {
		done(func(n *nvState) {
			n.vendor, n.gpu, n.installed = "nvidia", gpu, ver
			if manual {
				n.err = i18n.T("ما قدرنا نوصل لموقع NVIDIA. تأكد من الإنترنت وجرّب مرة ثانية.")
			}
		})
		return
	}
	done(func(n *nvState) {
		n.vendor, n.gpu, n.installed, n.latest, n.checked, n.page = "nvidia", gpu, ver, &d, time.Now(), ""
	})
	if nvdriver.Newer(d.Version, ver) && !manual && a.store.Get().NvNotified != d.Version {
		a.store.Update(func(s *config.Settings) { s.NvNotified = d.Version })
		config.Logf("%s", fmt.Sprintf(i18n.T("فيه تعريف NVIDIA جديد: %s (عندك %s)"), d.Version, ver))
		a.wv.Dispatch(func() {
			a.tray.Notify(i18n.T("تعريف NVIDIA جديد"), fmt.Sprintf(i18n.T("النسخة %s نزلت، وعندك %s. افتح البرنامج عشان تحمّلها."), d.Version, ver))
		})
	}
}

func (a *App) bindNvDriver(b func(string, any)) {
	b("gbNvState", func() map[string]any { return a.nvInfo() })
	b("gbNvCheck", func() { go a.checkNvDriver(true) })
	b("gbNvAuto", func(on bool) map[string]any {
		a.store.Update(func(s *config.Settings) { s.NvCheckOff = !on })
		if on {
			go a.checkNvDriver(false)
		}
		return a.nvInfo()
	})
	b("gbNvDismiss", func() map[string]any {
		a.nv.mu.Lock()
		v := ""
		if a.nv.latest != nil {
			v = a.nv.latest.Version
		} else if a.nv.installed != "" {
			v = oldDismissKey(a.nv.installed)
		}
		a.nv.mu.Unlock()
		a.store.Update(func(s *config.Settings) { s.NvDismissed = v })
		return a.nvInfo()
	})
	b("gbNvOpen", func() {
		a.nv.mu.Lock()
		page := a.nv.page
		if a.nv.latest != nil {
			page = a.nv.latest.Page
		}
		a.nv.mu.Unlock()
		if strings.HasPrefix(page, "https://") {
			winsys.OpenURL(page)
		}
	})
}

// newer reports whether the newest driver is newer than the installed one.
func (n *nvState) newer() bool {
	if n.latest == nil || n.installed == "" {
		return false
	}
	if n.vendor == "intel" {
		return nvdriver.NewerDotted(n.latest.Version, n.installed)
	}
	return nvdriver.Newer(n.latest.Version, n.installed)
}

// checkOtherDriver is the check for AMD and Intel graphics: Intel Arc is
// compared with Intel's newest driver; others are pointed out when old.
func (a *App) checkOtherDriver(manual bool, done func(func(n *nvState))) {
	card, ok := nvdriver.PickOther(otherAdapters())
	if !ok {
		done(func(n *nvState) {
			n.vendor, n.gpu, n.installed, n.latest = "", "", "", nil
			if manual {
				n.err = i18n.T("ما لقينا كرت شاشة نقدر نشيّك على تعريفه.")
			}
		})
		return
	}
	age := nvdriver.AgeDays(card.Date, time.Now())
	var latest *nvdriver.Driver
	page := nvdriver.AMDPage
	if card.Vendor() == "intel" {
		page = nvdriver.IntelDetectPage
		if nvdriver.IntelArc(card.Name) {
			page = nvdriver.IntelArcPage
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			if v, err := nvdriver.IntelLatest(ctx); err == nil {
				latest = &nvdriver.Driver{Version: v, Name: "Intel Arc Graphics", Page: nvdriver.IntelArcPage}
			}
			cancel()
		}
	}
	done(func(n *nvState) {
		n.vendor, n.gpu, n.installed, n.latest, n.ageDays, n.page, n.checked = card.Vendor(), card.Name, card.Version, latest, age, page, time.Now()
	})
	a.nv.mu.Lock()
	newer, old := a.nv.newer(), latest == nil && age >= int(nvdriver.OldAfter.Hours()/24)
	a.nv.mu.Unlock()
	key := card.Version
	if latest != nil {
		key = latest.Version
	}
	if manual || (!newer && !old) || a.store.Get().NvNotified == key {
		return
	}
	a.store.Update(func(s *config.Settings) { s.NvNotified = key })
	title, body := i18n.T("تعريف كرت الشاشة قديم"), fmt.Sprintf(i18n.T("تعريف %s عمره %d يوم، وغالباً فيه أجدد. افتح البرنامج عشان تروح لصفحة التحميل الرسمية."), card.Name, age)
	if newer {
		title, body = i18n.T("تعريف Intel جديد"), fmt.Sprintf(i18n.T("النسخة %s نزلت، وعندك %s. افتح البرنامج عشان تحمّلها."), latest.Version, card.Version)
	}
	config.Logf("%s", body)
	a.wv.Dispatch(func() { a.tray.Notify(title, body) })
}
