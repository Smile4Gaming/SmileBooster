//go:build windows

package pctools

import (
	"context"
	"gamebooster/internal/i18n"
	"gamebooster/internal/winsys"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// NetworkCheck runs the ~4-minute read-only diagnostics (adapters, routes, ping,
// jitter, DNS speed, region latency) and returns the report with its analysis.
func NetworkCheck() NetworkResult {
	dst, err := ensure("network")
	if err != nil {
		return NetworkResult{Text: i18n.T("تعذّر تجهيز الأداة: ") + err.Error(), Message: i18n.T("تعذّر تجهيز أداة الفحص.")}
	}
	_ = runPS(dst, "Network-Check.ps1", 10*time.Minute)
	report := readText(dst, "Network-Report.txt")
	if report == "" {
		return NetworkResult{Message: i18n.T("ما قدرنا نكمّل الفحص."), Backup: NetBackupInfo()}
	}
	return NetworkResult{Text: report, OK: true, Message: i18n.T("خلص الفحص ✓"),
		Analysis: analyzeNetwork(report), Backup: NetBackupInfo(), When: time.Now().Format("2006-01-02 15:04")}
}

// NetAction runs one in-app network fix (see Net-Action.ps1). Every change saves
// the original settings first, so NetAction("restore", "") can always undo it.
func NetAction(action, server string) NetworkResult {
	args, ok := netActionArgs(action, server)
	if !ok {
		return NetworkResult{Message: i18n.T("طلب غير معروف.")}
	}
	dst, err := ensure("network")
	if err != nil {
		return NetworkResult{Text: err.Error(), Message: i18n.T("تعذّر تجهيز الأداة.")}
	}
	logPath := filepath.Join(dst, "net-action-log.txt")
	_ = os.Remove(logPath) // never show a stale log from an earlier run
	_ = runPS(dst, "Net-Action.ps1", 4*time.Minute, args...)
	log := readText(dst, "net-action-log.txt")
	r := NetworkResult{Text: log, Backup: NetBackupInfo()}
	r.OK, r.Reboot = strings.Contains(log, "RESULT: OK"), strings.Contains(log, "NEEDS_REBOOT")
	r.Message = netActionMessage(action, server, log, r.OK)
	return r
}

// NetBackupInfo describes what "restore" would put back.
func NetBackupInfo() NetBackup {
	b, err := os.ReadFile(filepath.Join(toolsDir(), "network", "net-backup.json"))
	if err != nil {
		return NetBackup{}
	}
	return parseNetBackup(b)
}

// migrateNetwork copies the original network card settings saved by the old
// Desktop\PC\Network Fix tool, so "restore" still knows them after that folder is
// deleted. It copies (never moves) and never overwrites.
func migrateNetwork(dst string) {
	_ = os.MkdirAll(dst, 0o755)
	desk := winsys.DesktopDir()
	for _, name := range []string{"NIC-Fix-Backup.csv", "Backup-NIC-Settings.csv"} {
		to := filepath.Join(dst, name)
		if fileExists(to) {
			continue
		}
		for _, dir := range []string{filepath.Join(desk, "PC", "Network Fix"), filepath.Join(desk, "Network Fix")} {
			if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil && len(b) > 0 {
				_ = os.WriteFile(to, b, 0o644)
				break
			}
		}
	}
}

// NetLast returns the last saved scan (if any) with its analysis, plus the backup
// info, so the page shows the previous result when the app is reopened.
func NetLast() NetworkResult {
	dst := filepath.Join(toolsDir(), "network")
	migrateNetwork(dst)
	r := NetworkResult{Backup: NetBackupInfo()}
	if report := readText(dst, "Network-Report.txt"); report != "" {
		r.Text, r.OK, r.Analysis = report, true, analyzeNetwork(report)
		if st, err := os.Stat(filepath.Join(dst, "Network-Report.txt")); err == nil {
			r.When = st.ModTime().Format("2006-01-02 15:04")
		}
	}
	return r
}

func speedHistoryPath() string { return filepath.Join(toolsDir(), "network", "speed-history.json") }

// RunSpeedTest runs a speed test and saves it to the history (last 20 runs).
func RunSpeedTest(ctx context.Context, progress func(stage string, value float64)) (SpeedResult, []SpeedResult) {
	r := SpeedTestCtx(ctx, progress)
	r.When = time.Now().Format("2006-01-02 15:04")
	if !r.OK || ctx.Err() != nil {
		return r, SpeedHistory()
	}
	return r, appendSpeedHistory(speedHistoryPath(), r, 20)
}

// SpeedHistory returns the saved speed tests, newest first.
func SpeedHistory() []SpeedResult { return loadSpeedHistory(speedHistoryPath()) }
