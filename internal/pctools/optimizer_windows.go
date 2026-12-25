//go:build windows

package pctools

import (
	"encoding/json"
	"gamebooster/internal/i18n"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gamebooster/internal/winsys"
)

func optDir() string { return filepath.Join(toolsDir(), "optimizer") }

var migrateOptOnce sync.Once

// migrateOptimizer brings the backup of the first optimization (made with the
// PC Optimizer folder on the Desktop) into the app, so "restore" can undo it too.
func migrateOptimizer() {
	migrateOptOnce.Do(func() {
		_ = os.MkdirAll(optDir(), 0o755)
		dst := filepath.Join(optDir(), "backup.json")
		if fileExists(dst) {
			return
		}
		desk := winsys.DesktopDir()
		for _, old := range []string{filepath.Join(desk, "PC", "PC Optimizer", "backup.json"), filepath.Join(desk, "PC Optimizer", "backup.json")} {
			if b, err := os.ReadFile(old); err == nil && parseOptBackup(b).Has {
				_ = os.WriteFile(dst, b, 0o644)
				return
			}
		}
	})
}

// OptInfo is what the page shows when it opens.
type OptInfo struct {
	Scan   *OptScan    `json:"scan"`
	Backup OptBackup   `json:"backup"`
	Perf   []PerfCheck `json:"perf"`
	PerfAt string      `json:"perfAt"`
}

func optBackupInfo() OptBackup {
	b, err := os.ReadFile(filepath.Join(optDir(), "backup.json"))
	if err != nil {
		return OptBackup{}
	}
	return parseOptBackup(b)
}

func lastOptScan() (OptScan, bool) {
	b, err := os.ReadFile(filepath.Join(optDir(), "report.json"))
	if err != nil {
		return OptScan{}, false
	}
	s := AnalyzeOptimizer(b)
	return s, s.OK
}

// OptLoad returns the last scan, the backup and the last performance check.
func OptLoad() OptInfo {
	migrateOptimizer()
	in := OptInfo{Backup: optBackupInfo()}
	if s, ok := lastOptScan(); ok {
		in.Scan = &s
	}
	pp := filepath.Join(optDir(), "perf-report.json")
	if b, err := os.ReadFile(pp); err == nil {
		in.Perf = AnalyzePerf(b)
		if st, err := os.Stat(pp); err == nil {
			in.PerfAt = st.ModTime().Format("2006-01-02 15:04")
		}
	}
	return in
}

// OptScanRun runs the read-only scan (about 30 seconds).
func OptScanRun() OptScan {
	migrateOptimizer()
	dst, err := ensure("optimizer")
	if err != nil {
		return OptScan{Message: i18n.T("تعذّر تجهيز الأداة: ") + err.Error()}
	}
	rep := filepath.Join(dst, "report.json")
	_ = os.Remove(rep)
	_ = runPSEnv(dst, "scan.ps1", 5*time.Minute, []string{"SB_HEADLESS=1"})
	b, err := os.ReadFile(rep)
	if err != nil {
		return OptScan{Message: i18n.T("ما قدرنا نكمّل الفحص. جرّب مرة ثانية.")}
	}
	return AnalyzeOptimizer(b)
}

// OptApply turns off the ticked items (the original state is saved first).
func OptApply(keys []string) OptResult {
	scan, ok := lastOptScan()
	if !ok {
		return OptResult{Message: i18n.T("سوّ فحص أول.")}
	}
	items := optApplyList(scan, keys)
	if len(items) == 0 {
		return OptResult{Message: i18n.T("ما حددت شي."), Backup: optBackupInfo()}
	}
	dst, err := ensure("optimizer")
	if err != nil {
		return OptResult{Message: err.Error()}
	}
	list := filepath.Join(dst, "items.json")
	b, _ := json.Marshal(items)
	if err := os.WriteFile(list, b, 0o644); err != nil {
		return OptResult{Message: err.Error()}
	}
	res := filepath.Join(dst, "apply-result.json")
	_ = os.Remove(res)
	_ = runPSEnv(dst, "apply-selected.ps1", 10*time.Minute, []string{"SB_HEADLESS=1"}, "-ItemsFile", list)
	out, err := os.ReadFile(res)
	if err != nil {
		return OptResult{Message: i18n.T("ما اشتغل التطبيق. جرّب مرة ثانية."), Backup: optBackupInfo()}
	}
	r := parseApplyResult(out)
	r.Backup = optBackupInfo()
	return r
}

// OptChanges lists what the optimizer turned off and can put back.
func OptChanges() []OptChange {
	migrateOptimizer()
	b, err := os.ReadFile(filepath.Join(optDir(), "backup.json"))
	if err != nil {
		return nil
	}
	return parseOptChanges(b)
}

// OptUndo puts everything the optimizer changed back as it was, or only the
// things given.
func OptUndo(only ...OptChange) OptResult {
	migrateOptimizer()
	if !optBackupInfo().Has {
		return OptResult{OK: true, Message: i18n.T("ما فيه شي يحتاج رجوع.")}
	}
	dst, err := ensure("optimizer")
	if err != nil {
		return OptResult{Message: err.Error()}
	}
	res := filepath.Join(dst, "undo-result.json")
	_ = os.Remove(res)
	var args []string
	if len(only) > 0 {
		pick := filepath.Join(dst, "undo-only.json")
		b, _ := json.Marshal(only)
		if err := os.WriteFile(pick, b, 0o644); err != nil {
			return OptResult{Message: err.Error(), Backup: optBackupInfo()}
		}
		args = []string{"-Only", pick}
	}
	_ = runPSEnv(dst, "undo.ps1", 10*time.Minute, []string{"SB_HEADLESS=1"}, args...)
	out, err := os.ReadFile(res)
	if err != nil {
		return OptResult{Message: i18n.T("ما اشتغل الرجوع. جرّب مرة ثانية."), Backup: optBackupInfo()}
	}
	r := parseUndoResult(out)
	r.Backup = optBackupInfo()
	return r
}

// OptPerf runs the read-only performance check.
func OptPerf() ([]PerfCheck, string) {
	dst, err := ensure("optimizer")
	if err != nil {
		return []PerfCheck{{Level: "warn", Title: err.Error()}}, ""
	}
	rep := filepath.Join(dst, "perf-report.json")
	_ = os.Remove(rep)
	_ = runPSEnv(dst, "perf.ps1", 5*time.Minute, []string{"SB_HEADLESS=1"})
	b, err := os.ReadFile(rep)
	if err != nil {
		return []PerfCheck{{Level: "warn", Title: i18n.T("ما قدرنا نكمّل فحص الأداء.")}}, ""
	}
	return AnalyzePerf(b), time.Now().Format("2006-01-02 15:04")
}

// RestartToBIOS restarts straight into the BIOS (UEFI settings).
func RestartToBIOS() error {
	_, err := winsys.RunHidden(20*time.Second, "shutdown.exe", "/r", "/fw", "/t", "3")
	return err
}
