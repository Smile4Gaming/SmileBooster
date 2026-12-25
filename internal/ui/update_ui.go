//go:build windows

package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/selfupdate"
	"gamebooster/internal/winsys"
)

// updState is where the GitHub update check stands.
type updState struct {
	mu      sync.Mutex
	state   string // idle | checking | latest | available | downloading | installing | error
	rel     *selfupdate.Release
	pct     int
	err     string
	checked time.Time
}

// initUpdate reports the result of an update started last time, then checks
// GitHub shortly after start and twice a day.
func (a *App) initUpdate() {
	a.upd = &updState{state: "idle"}
	if p := a.store.Get().UpdatePending; p != "" {
		a.store.Update(func(s *config.Settings) { s.UpdatePending = "" })
		selfupdate.Cleanup(os.TempDir())
		if dir, ok := winsys.SafeDir("update"); ok {
			selfupdate.Cleanup(dir)
		}
		if old, _ := filepath.Glob(filepath.Join(os.TempDir(), "smilebooster-update-*")); len(old) > 0 {
			for _, d := range old {
				_ = os.RemoveAll(d)
			}
		}
		go func() {
			time.Sleep(3 * time.Second)
			a.wv.Dispatch(func() {
				if p == config.Version {
					a.tray.Notify(i18n.T("تم التحديث ✓"), fmt.Sprintf(i18n.T("Smile Booster صار على النسخة %s."), config.Version))
				} else {
					a.tray.Notify(i18n.T("التحديث ما كمل"), i18n.T("تقدر تحمّل النسخة الجديدة من صفحة «عني»."))
				}
			})
		}()
		config.Logf("%s", i18n.T("تحديث البرنامج: ")+p+" → "+config.Version)
	}
	go func() {
		time.Sleep(40 * time.Second)
		for !a.quitting.Load() {
			if !a.store.Get().UpdateCheckOff {
				a.checkUpdate(false)
			}
			time.Sleep(12 * time.Hour)
		}
	}()
}

func (a *App) updInfo() map[string]any {
	u := a.upd
	u.mu.Lock()
	defer u.mu.Unlock()
	m := map[string]any{"state": u.state, "current": config.Version, "pct": u.pct, "err": u.err,
		"auto": !a.store.Get().UpdateCheckOff, "install": a.store.Get().UpdateAuto}
	if !u.checked.IsZero() {
		m["checked"] = u.checked.Format("2006-01-02 15:04")
	}
	if u.rel != nil {
		m["version"], m["page"], m["installable"], m["size"] = u.rel.Version, u.rel.Page, u.rel.Installable(), u.rel.Size
	}
	return m
}

func (a *App) setUpd(f func(u *updState)) {
	a.upd.mu.Lock()
	f(a.upd)
	a.upd.mu.Unlock()
	a.emit("update_state", a.updInfo())
}

// checkUpdate asks GitHub for the newest version. A check the owner didn't ask
// for stays quiet when it fails, and announces each new version once.
func (a *App) checkUpdate(manual bool) {
	a.upd.mu.Lock()
	busy := a.upd.state == "checking" || a.upd.state == "downloading" || a.upd.state == "installing"
	a.upd.mu.Unlock()
	if busy {
		return
	}
	a.setUpd(func(u *updState) { u.state, u.err = "checking", "" })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rel, err := selfupdate.Latest(ctx, config.Version)
	if err != nil {
		a.setUpd(func(u *updState) {
			u.state, u.err = "idle", ""
			if manual {
				u.state, u.err = "error", i18n.T("ما قدرنا نوصل لـ GitHub. تأكد من الإنترنت وجرّب مرة ثانية.")
			}
		})
		return
	}
	newer := selfupdate.Newer(rel.Version, config.Version)
	a.setUpd(func(u *updState) {
		u.checked = time.Now()
		u.state, u.rel = "latest", nil
		if newer {
			u.state, u.rel = "available", &rel
		}
	})
	// the owner chose "update by itself": install when nothing important runs
	if newer && !manual && a.store.Get().UpdateAuto && rel.Installable() {
		go a.autoInstall(rel.Version)
		return
	}
	if newer && !manual && a.store.Get().UpdateNotified != rel.Version {
		a.store.Update(func(s *config.Settings) { s.UpdateNotified = rel.Version })
		a.wv.Dispatch(func() {
			a.tray.Notify(i18n.T("فيه تحديث جديد لـ Smile Booster"),
				fmt.Sprintf(i18n.T("النسخة %s جاهزة. افتح البرنامج واضغط «حدّث الحين»."), rel.Version))
		})
		config.Logf("%s", i18n.T("فيه نسخة جديدة على GitHub: ")+rel.Version)
	}
}

// autoInstall waits until no game, recording or instant replay is running,
// tells the owner, then installs.
func (a *App) autoInstall(version string) {
	for i := 0; i < 24*60 && !a.quitting.Load(); i++ { // give up after a day; the next check tries again
		busy := a.currentState().Active || (a.rec != nil && a.rec.Active()) || (a.replay != nil && a.replay.rec.Active()) || maintBusy.Load()
		if !busy {
			break
		}
		time.Sleep(time.Minute)
	}
	if a.quitting.Load() || a.currentState().Active || (a.rec != nil && a.rec.Active()) {
		return
	}
	config.Logf("%s", i18n.T("تحديث تلقائي للنسخة: ")+version)
	a.wv.Dispatch(func() {
		a.tray.Notify(i18n.T("يتحدّث Smile Booster"), fmt.Sprintf(i18n.T("نسخة %s بتنزل وتتركّب بروحها، والبرنامج بيرجع يفتح."), version))
	})
	time.Sleep(10 * time.Second)
	a.installUpdate()
}

// installUpdate downloads the installer, checks it, and starts it. The installer
// closes this program (a recording is saved first) and opens it again.
func (a *App) installUpdate() {
	a.upd.mu.Lock()
	rel := a.upd.rel
	ok := a.upd.state == "available" || a.upd.state == "error"
	a.upd.mu.Unlock()
	if rel == nil || !ok || !rel.Installable() {
		return
	}
	a.setUpd(func(u *updState) { u.state, u.pct, u.err = "downloading", 0, "" })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	last := -1
	dir, err := updateDir()
	if err != nil {
		dir = os.TempDir()
	}
	path, err := selfupdate.Download(ctx, *rel, dir, config.Version, func(pct int) {
		if pct >= last+2 || pct == 100 {
			last = pct
			a.setUpd(func(u *updState) { u.pct = pct })
		}
	})
	if err != nil {
		config.Logf("%s", i18n.T("تنزيل التحديث فشل: ")+err.Error())
		a.setUpd(func(u *updState) {
			u.state, u.err = "error", i18n.T("التنزيل ما كمل أو الملف خربان، فما ثبّتناه. جرّب مرة ثانية.")
		})
		return
	}
	a.setUpd(func(u *updState) { u.state = "installing" })
	a.store.Update(func(s *config.Settings) { s.UpdatePending = rel.Version })
	config.Logf("%s", i18n.T("يثبّت التحديث: ")+rel.Version)
	// held from the last check until Windows has started it
	unlock, err := winsys.LockFile(path, rel.Matches)
	if err != nil || !winsys.RunAsAdmin(path, "--update") {
		a.store.Update(func(s *config.Settings) { s.UpdatePending = "" })
		a.setUpd(func(u *updState) {
			u.state, u.err = "error", i18n.T("ما قدرنا نشغّل ملف التحديث.")
		})
	}
	if unlock != nil {
		unlock()
	}
}

// updateDir is a folder for the new installer that other programs can't
// prepare in advance, and can't write to when this program is administrator.
func updateDir() (string, error) {
	if dir, ok := winsys.SafeDir("update"); ok {
		return dir, nil
	}
	return os.MkdirTemp("", "smilebooster-update-")
}

func (a *App) bindUpdate(b func(string, any)) {
	b("gbUpdateState", func() map[string]any { return a.updInfo() })
	b("gbUpdateCheck", func() { go a.checkUpdate(true) })
	b("gbUpdateInstall", func() { go a.installUpdate() })
	b("gbChangelog", func() map[string]any {
		return map[string]any{"current": config.Version, "log": selfupdate.Changelog()}
	})
	// what the owner gets by updating: every version between his and the newest
	b("gbUpdateNews", func() map[string]any {
		a.upd.mu.Lock()
		rel := a.upd.rel
		a.upd.mu.Unlock()
		if rel == nil {
			return map[string]any{"ok": false}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		list, err := selfupdate.FetchChangelog(ctx, rel.Version, config.Version)
		if err != nil {
			return map[string]any{"ok": false, "version": rel.Version, "page": rel.Page}
		}
		return map[string]any{"ok": true, "version": rel.Version, "page": rel.Page,
			"news": selfupdate.Between(list, config.Version, rel.Version)}
	})
	b("gbUpdateInstallAuto", func(on bool) map[string]any {
		a.store.Update(func(s *config.Settings) {
			s.UpdateAuto = on
			if on {
				s.UpdateCheckOff = false
			}
		})
		return a.updInfo()
	})
	b("gbUpdateAuto", func(on bool) map[string]any {
		a.store.Update(func(s *config.Settings) { s.UpdateCheckOff = !on })
		if on {
			go a.checkUpdate(false)
		}
		return a.updInfo()
	})
}
