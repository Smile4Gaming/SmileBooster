//go:build windows

package pctools

import (
	"gamebooster/internal/i18n"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gamebooster/internal/proc"
	"gamebooster/internal/winsys"
)

func guardDir() string        { return filepath.Join(toolsDir(), "guard") }
func guardReports() string    { return filepath.Join(guardDir(), "Reports") }
func guardQuarantine() string { return filepath.Join(guardDir(), "Quarantine") }

var migrateGuardOnce sync.Once

// migrateGuard copies the reports and quarantine of the old PCGuard folder on the
// Desktop into the app (once per run; existing items are kept), and points the
// old backups' paths at the new place, so the Desktop folder can be deleted.
func migrateGuard() {
	migrateGuardOnce.Do(func() {
		desk := winsys.DesktopDir()
		for _, old := range []string{filepath.Join(desk, "PC", "PCGuard"), filepath.Join(desk, "PCGuard")} {
			if st, err := os.Stat(old); err != nil || !st.IsDir() {
				continue
			}
			_ = os.MkdirAll(guardReports(), 0o755)
			_ = os.MkdirAll(guardQuarantine(), 0o755)
			for _, sub := range []struct{ from, to string }{{"Reports", guardReports()}, {"Quarantine", guardQuarantine()}} {
				entries, _ := os.ReadDir(filepath.Join(old, sub.from))
				for _, e := range entries {
					src := filepath.Join(old, sub.from, e.Name())
					dst := filepath.Join(sub.to, e.Name())
					if _, err := os.Stat(dst); err == nil {
						continue
					}
					if e.IsDir() {
						_ = copyTree(src, dst)
						if fr := filepath.Join(dst, "fix_results.json"); fileExists(fr) {
							if b, err := os.ReadFile(fr); err == nil {
								_ = os.WriteFile(fr, []byte(rewriteRoot(string(b), old, guardDir())), 0o644)
							}
						}
					} else if b, err := os.ReadFile(src); err == nil {
						_ = os.WriteFile(dst, b, 0o644)
					}
				}
			}
		}
	})
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// GuardInfo is everything the page shows when it opens.
type GuardInfo struct {
	Scans     []GuardScanInfo    `json:"scans"`
	Latest    *GuardReport       `json:"latest"`
	Runs      []GuardFixRun      `json:"runs"`
	AntiCheat bool               `json:"antiCheat"`
	Ignore    []GuardIgnoreEntry `json:"ignore"`
}

// GuardLoad returns the history, the latest report and the fix runs.
func GuardLoad() GuardInfo {
	migrateGuard()
	in := GuardInfo{Scans: listGuardScans(guardReports()), Runs: listFixRuns(guardQuarantine()), AntiCheat: AntiCheatRunning(),
		Ignore: readIgnore(ignorePath(guardReports()))}
	if len(in.Scans) > 0 {
		if r, ok := loadGuardReport(guardReports(), in.Scans[0].Name); ok {
			in.Latest = &r
		}
	}
	return in
}

// GuardIgnore adds (on) or removes a finding from the ignore list.
func GuardIgnore(key, title, item string, on bool) ([]GuardIgnoreEntry, error) {
	_ = os.MkdirAll(filepath.Dir(ignorePath(guardReports())), 0o755)
	return setIgnore(ignorePath(guardReports()), GuardIgnoreEntry{Key: key, Title: title, Item: item}, on)
}

// GuardReportByName returns one scan.
func GuardReportByName(name string) (GuardReport, bool) { return loadGuardReport(guardReports(), name) }

// GuardCompare compares two scans (older, newer).
func GuardCompare(older, newer string) (GuardDiff, bool) {
	a, ok1 := loadGuardReport(guardReports(), older)
	b, ok2 := loadGuardReport(guardReports(), newer)
	if !ok1 || !ok2 {
		return GuardDiff{}, false
	}
	return compareGuard(a, b), true
}

// AntiCheatRunning reports a game with anti-cheat running (the page asks first).
func AntiCheatRunning() bool {
	for _, p := range proc.List() {
		switch p.Name {
		case "beservice.exe", "beservice_x64.exe", "easyanticheat.exe", "easyanticheat_eos.exe", "escapefromtarkov.exe", "escapefromtarkov_be.exe":
			return true
		}
	}
	return false
}

// GuardScanResult is the outcome of a scan.
type GuardScanResult struct {
	OK      bool         `json:"ok"`
	Message string       `json:"message"`
	Report  *GuardReport `json:"report"`
	Info    GuardInfo    `json:"info"`
}

func latestScanName() string {
	b, err := os.ReadFile(filepath.Join(guardReports(), "LATEST.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(trimBOM(b)))
}

// GuardScan runs the full read-only scan (1-15 minutes) and reports progress.
func GuardScan(withDefender bool, progress func(pct int, text string)) GuardScanResult {
	migrateGuard()
	dst, err := ensure("guard")
	if err != nil {
		return GuardScanResult{Message: i18n.T("تعذّر تجهيز أداة الحماية: ") + err.Error()}
	}
	prog := filepath.Join(dst, "progress.txt")
	_ = os.Remove(prog)
	before := latestScanName()
	args := []string{}
	if !withDefender {
		args = append(args, "-NoDefenderScan")
	}
	done := make(chan error, 1)
	go func() {
		done <- runPSEnv(dst, "Scan.ps1", 45*time.Minute, []string{"SB_HEADLESS=1", "SB_PROGRESS=" + prog}, args...)
	}()
	last := ""
	tick := time.NewTicker(700 * time.Millisecond)
	defer tick.Stop()
wait:
	for {
		select {
		case <-done:
			break wait
		case <-tick.C:
			if b, err := os.ReadFile(prog); err == nil && string(b) != last {
				last = string(b)
				if pct, text, ok := strings.Cut(last, "|"); ok {
					n, _ := strconv.Atoi(pct)
					progress(n, text)
				}
			}
		}
	}
	after := latestScanName()
	if after == "" || after == before {
		return GuardScanResult{Message: i18n.T("ما قدرنا نكمّل الفحص. جرّب مرة ثانية."), Info: GuardLoad()}
	}
	r, ok := loadGuardReport(guardReports(), after)
	if !ok {
		return GuardScanResult{Message: i18n.T("خلص الفحص بس ما قدرنا نقرا التقرير."), Info: GuardLoad()}
	}
	return GuardScanResult{OK: true, Message: i18n.T("خلص الفحص ✓"), Report: &r, Info: GuardLoad()}
}

// GuardFixResult is the outcome of fixing the ticked findings.
type GuardFixResult struct {
	OK           bool           `json:"ok"`
	Message      string         `json:"message"`
	Items        []GuardFixItem `json:"items"`
	NeedRestart  bool           `json:"needRestart"`
	BrowsersOpen []string       `json:"browsersOpen"`
	Info         GuardInfo      `json:"info"`
}

// GuardFix fixes the chosen findings of one scan (every change backed up first).
func GuardFix(scan string, ids []string, closeBrowsers bool) GuardFixResult {
	ids = validFixIDs(ids)
	if !scanNameRx.MatchString(scan) || len(ids) == 0 {
		return GuardFixResult{Message: i18n.T("ما حددت شي يتصلّح.")}
	}
	dst, err := ensure("guard")
	if err != nil {
		return GuardFixResult{Message: err.Error()}
	}
	out := filepath.Join(dst, "fix-result.json")
	_ = os.Remove(out)
	args := []string{"-ScanDir", filepath.Join(guardReports(), scan), "-Ids", strings.Join(ids, ","), "-ResultFile", out}
	if closeBrowsers {
		args = append(args, "-CloseBrowsers")
	}
	_ = runPSEnv(dst, "Fix-Selected.ps1", 40*time.Minute, []string{"SB_HEADLESS=1"}, args...)
	b, err := os.ReadFile(out)
	if err != nil {
		return GuardFixResult{Message: i18n.T("ما اشتغل الإصلاح. جرّب مرة ثانية."), Info: GuardLoad()}
	}
	run, _ := parseFixRun("", b, false)
	var raw struct{ BrowsersOpen []string }
	_ = jsonUnmarshalLoose(b, &raw)
	r := GuardFixResult{Items: run.Items, NeedRestart: run.NeedRestart, BrowsersOpen: raw.BrowsersOpen, Info: GuardLoad()}
	fail := len(run.Items) - run.OK
	r.OK = run.OK > 0
	switch {
	case fail == 0:
		r.Message = i18n.T("تم إصلاح كل اللي حددته ✓ وانحفظ له نسخة احتياطية.")
	case run.OK == 0:
		r.Message = i18n.T("ما تم الإصلاح. التفاصيل تحت.")
	default:
		r.Message = i18n.T("تم إصلاح ") + strconv.Itoa(run.OK) + i18n.T("، وما تم ") + strconv.Itoa(fail) + i18n.T(". التفاصيل تحت.")
	}
	if r.NeedRestart {
		r.Message += i18n.T(" بعض الإصلاحات تحتاج إعادة تشغيل الجهاز.")
	}
	return r
}

// GuardRestore puts back everything one fix run changed.
func GuardRestore(run string) GuardRestoreResult {
	if !fixNameRx.MatchString(run) {
		return GuardRestoreResult{Message: i18n.T("طلب غير معروف.")}
	}
	dst, err := ensure("guard")
	if err != nil {
		return GuardRestoreResult{Message: err.Error()}
	}
	out := filepath.Join(dst, "restore-result.json")
	_ = os.Remove(out)
	_ = runPSEnv(dst, "Restore.ps1", 20*time.Minute, []string{"SB_HEADLESS=1"},
		"-Dir", filepath.Join(guardQuarantine(), run), "-ResultFile", out)
	b, err := os.ReadFile(out)
	if err != nil {
		return GuardRestoreResult{Message: i18n.T("ما اشتغل الرجوع. جرّب مرة ثانية.")}
	}
	return parseRestoreResult(b)
}
