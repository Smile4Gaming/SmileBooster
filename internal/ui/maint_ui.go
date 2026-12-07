//go:build windows

package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"gamebooster/internal/booster"
	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/maint"
	"gamebooster/internal/pctools"
	"gamebooster/internal/updater"
)

var maintBusy atomic.Bool

func maintPath() string { return filepath.Join(config.Dir(), "maintenance.json") }

// programs maintenance never updates: they must not be closed by an installer
// while the owner streams (Discord, OBS) or he wants them left alone (MSI Center)
var maintKeepApps = []string{"discord", "obsproject", "obs studio", "streamlabs", "elgato", "goxlr", "tc-helicon", "msi", "nvidia"}

func keepApp(u updater.Upd) bool {
	k := strings.ToLower(u.ID + " " + u.Name)
	for _, x := range maintKeepApps {
		if strings.Contains(k, x) {
			return true
		}
	}
	return false
}

// initMaint checks every minute whether a scheduled run is owed. A run waits
// while a game is on or a recording is running.
func (a *App) initMaint() {
	go func() {
		time.Sleep(2 * time.Minute)
		tk := time.NewTicker(time.Minute)
		defer tk.Stop()
		for ; !a.quitting.Load(); <-tk.C {
			m := a.store.Get().Maint
			if !m.On || len(m.Tasks) == 0 {
				continue
			}
			last, _ := time.Parse(time.RFC3339, m.Last)
			if !maint.Due(time.Now(), last, m.Days, m.Time) {
				continue
			}
			if a.ctrl.State().Active || a.rec.Active() || a.toolBusy.Load() {
				continue // after the game / recording
			}
			a.runMaint(false)
		}
	}()
}

func (a *App) maintInfo() map[string]any {
	m := a.store.Get().Maint
	out := map[string]any{"settings": m, "busy": maintBusy.Load(), "reports": maint.Load(maintPath())}
	if n := maint.Next(time.Now(), m.Days, m.Time); m.On && !n.IsZero() {
		out["next"] = n.Format("2006-01-02 15:04")
		out["nextDay"] = int(n.Weekday())
	}
	return out
}

func (a *App) maintStep(text string) { a.emit("maint_progress", text) }

// runMaint does the chosen tasks one after another and saves a simple report.
func (a *App) runMaint(manual bool) {
	if !maintBusy.CompareAndSwap(false, true) {
		return
	}
	defer maintBusy.Store(false)
	start := time.Now()
	s := a.store.Get()
	want := config.NameSet(s.Maint.Tasks)
	rep := maint.Report{When: start.Format("2006-01-02 15:04"), Manual: manual}
	a.emit("maint_state", a.maintInfo())
	config.Logf("%s", i18n.T("الصيانة بدت"))

	if want[maint.TaskClean] {
		a.maintStep(i18n.T("ينظّف الملفات المؤقتة..."))
		a.targetMu.Lock()
		targets := a.targets
		a.targetMu.Unlock()
		var total booster.CleanResult
		for _, t := range targets {
			if !t.DefaultOn || t.Special == "recycle" { // never empties the Recycle Bin by itself
				continue
			}
			t.Scan(s.CleanMinAgeHours)
			r := t.Clean(s.CleanMinAgeHours, func(string) {})
			total.Deleted += r.Deleted
			total.Freed += r.Freed
			total.Skipped += r.Skipped
		}
		d := fmt.Sprintf(i18n.T("تحرر %s (%d ملف)."), booster.HumanSize(total.Freed), total.Deleted)
		if total.Skipped > 0 {
			d += fmt.Sprintf(i18n.T(" %d ملف ما انحذف لأن برامج تستخدمه، وعادي."), total.Skipped)
		}
		rep.Lines = append(rep.Lines, maint.Line{Task: maint.TaskClean, OK: true, Title: i18n.T("تنظيف الملفات المؤقتة"), Detail: d})
	}

	if want[maint.TaskGuard] {
		a.maintStep(i18n.T("يسوي فحص الحماية..."))
		line := maint.Line{Task: maint.TaskGuard, Title: i18n.T("فحص الحماية")}
		if a.toolBusy.CompareAndSwap(false, true) {
			r := pctools.GuardScan(false, func(int, string) {})
			a.toolBusy.Store(false)
			switch {
			case !r.OK || r.Report == nil:
				line.Detail = i18n.T("الفحص ما كمل: ") + r.Message
			case r.Report.Counts.Critical+r.Report.Counts.High > 0:
				line.Detail = fmt.Sprintf(i18n.T("لقى %d تنبيه مهم. افتح صفحة الحماية وشوفها، لأن الإصلاح يحتاج موافقتك."), r.Report.Counts.Critical+r.Report.Counts.High)
			default:
				line.OK, line.Detail = true, i18n.T("ما فيه شي مهم ✓")
			}
		} else {
			line.Detail = i18n.T("كان فيه فحص ثاني شغّال، فتخطيناه هالمرة.")
		}
		rep.Lines = append(rep.Lines, line)
	}

	if want[maint.TaskNetwork] {
		a.maintStep(i18n.T("يفحص الشبكة..."))
		line := maint.Line{Task: maint.TaskNetwork, Title: i18n.T("فحص الشبكة")}
		r := pctools.NetworkCheck()
		switch {
		case !r.OK:
			line.Detail = i18n.T("الفحص ما كمل: ") + r.Message
		case r.Analysis.Level == "good":
			line.OK, line.Detail = true, r.Analysis.Summary
		default:
			line.Detail = r.Analysis.Summary + i18n.T(" افتح صفحة الشبكة عشان تشوف الحل.")
		}
		rep.Lines = append(rep.Lines, line)
	}

	if want[maint.TaskApps] {
		a.maintStep(i18n.T("يحدّث البرامج..."))
		line := maint.Line{Task: maint.TaskApps, Title: i18n.T("تحديث البرامج")}
		list, err := updater.List()
		if err != nil {
			line.Detail = i18n.T("ما قدرنا نجيب قائمة التحديثات: ") + err.Error()
		} else {
			var done, failed, kept []string
			for _, u := range list {
				if keepApp(u) {
					kept = append(kept, u.Name)
					continue
				}
				a.maintStep(i18n.T("يحدّث: ") + u.Name)
				if updater.Upgrade(u.ID, u.Source) == nil {
					done = append(done, u.Name)
				} else {
					failed = append(failed, u.Name)
				}
			}
			line.OK = len(failed) == 0
			switch {
			case len(list) == 0:
				line.Detail = i18n.T("كل برامجك محدّثة ✓")
			default:
				var parts []string
				if len(done) > 0 {
					parts = append(parts, fmt.Sprintf(i18n.T("تحدّث %d: %s."), len(done), strings.Join(done, "، ")))
				}
				if len(failed) > 0 {
					parts = append(parts, fmt.Sprintf(i18n.T("ما تحدّث %d: %s. جرّبها من صفحة تحديث البرامج."), len(failed), strings.Join(failed, "، ")))
				}
				if len(kept) > 0 {
					parts = append(parts, fmt.Sprintf(i18n.T("تركنا %s، لأن تحديثها ممكن يسكّرها. حدّثها بنفسك."), strings.Join(kept, "، ")))
				}
				line.Detail = strings.Join(parts, " ")
			}
		}
		rep.Lines = append(rep.Lines, line)
	}

	rep.Minutes = int(time.Since(start).Minutes() + 0.5)
	maint.Save(maintPath(), rep, 10)
	a.store.Update(func(s *config.Settings) { s.Maint.Last = time.Now().Format(time.RFC3339) })
	okN, badN := 0, 0
	for _, l := range rep.Lines {
		if l.OK {
			okN++
		} else {
			badN++
		}
	}
	msg := fmt.Sprintf(i18n.T("خلصت الصيانة: %d تمام، و %d تحتاج نظرة."), okN, badN)
	config.Logf("%s", msg)
	a.wv.Dispatch(func() { a.tray.Notify(i18n.T("الصيانة"), msg) })
	a.emit("maint_state", a.maintInfo())
}

func (a *App) bindMaint(b func(string, any)) {
	b("gbMaintLoad", func() map[string]any { return a.maintInfo() })
	b("gbMaintSave", func(m config.MaintSettings) map[string]any {
		var days []int
		for _, d := range m.Days {
			if d >= 0 && d <= 6 {
				days = append(days, d)
			}
		}
		var tasks []string
		for _, t := range m.Tasks {
			for _, k := range maint.AllTasks {
				if t == k {
					tasks = append(tasks, t)
				}
			}
		}
		a.store.Update(func(s *config.Settings) {
			last := s.Maint.Last
			if m.On && !s.Maint.On {
				last = time.Now().Format(time.RFC3339) // count from now: don't run a "missed" one at once
			}
			s.Maint = config.MaintSettings{On: m.On, Days: days, Time: m.Time, Tasks: tasks, Last: last}
		})
		return a.maintInfo()
	})
	b("gbMaintRun", func() { go a.runMaint(true) })
}
