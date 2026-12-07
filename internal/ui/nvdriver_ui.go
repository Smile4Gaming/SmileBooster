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
	"gamebooster/internal/winsys"
)

// nvState is where the NVIDIA driver check stands.
type nvState struct {
	mu        sync.Mutex
	gpu       string
	installed string
	latest    *nvdriver.Driver
	checking  bool
	err       string
	checked   time.Time
}

// nvidiaSMI reads the installed driver and the card name ("" when there is no NVIDIA card).
func nvidiaSMI() (version, gpu string) {
	smi := filepath.Join(os.Getenv("SystemRoot"), "System32", "nvidia-smi.exe")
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
	m := map[string]any{"gpu": n.gpu, "installed": n.installed, "checking": n.checking, "err": n.err, "auto": !s.NvCheckOff}
	if !n.checked.IsZero() {
		m["checked"] = n.checked.Format("2006-01-02 15:04")
	}
	if n.latest != nil {
		m["latest"], m["name"], m["page"] = n.latest.Version, n.latest.Name, n.latest.Page
		newer := n.installed != "" && nvdriver.Newer(n.latest.Version, n.installed)
		m["newer"] = newer
		m["banner"] = newer && s.NvDismissed != n.latest.Version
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
		done(func(n *nvState) {
			n.gpu, n.installed = "", ""
			if manual {
				n.err = i18n.T("ما لقينا كرت NVIDIA أو تعريفه.")
			}
		})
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
			n.gpu, n.installed = gpu, ver
			if manual {
				n.err = i18n.T("ما قدرنا نوصل لموقع NVIDIA. تأكد من الإنترنت وجرّب مرة ثانية.")
			}
		})
		return
	}
	done(func(n *nvState) { n.gpu, n.installed, n.latest, n.checked = gpu, ver, &d, time.Now() })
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
		}
		a.nv.mu.Unlock()
		a.store.Update(func(s *config.Settings) { s.NvDismissed = v })
		return a.nvInfo()
	})
	b("gbNvOpen", func() {
		a.nv.mu.Lock()
		page := ""
		if a.nv.latest != nil {
			page = a.nv.latest.Page
		}
		a.nv.mu.Unlock()
		if strings.HasPrefix(page, "https://") {
			winsys.OpenURL(page)
		}
	})
}
