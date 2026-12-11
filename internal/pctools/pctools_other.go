//go:build !windows

package pctools

import "context"

import "gamebooster/internal/i18n"

// NetworkCheck is unsupported off Windows.
func NetworkCheck() NetworkResult { return NetworkResult{Message: i18n.T("غير مدعوم")} }

// NetAction is unsupported off Windows.
func NetAction(action, server string) NetworkResult {
	return NetworkResult{Message: i18n.T("غير مدعوم")}
}

// NetBackupInfo is unsupported off Windows.
func NetBackupInfo() NetBackup { return NetBackup{} }

// NetLast is unsupported off Windows.
func NetLast() NetworkResult { return NetworkResult{} }

// RunSpeedTest runs the speed test (works anywhere) without saving history.
func RunSpeedTest(ctx context.Context, progress func(stage string, value float64)) (SpeedResult, []SpeedResult) {
	return SpeedTestCtx(ctx, progress), nil
}

// SpeedHistory is empty off Windows.
func SpeedHistory() []SpeedResult { return nil }

// GuardLoad is unsupported off Windows.
func GuardLoad() GuardInfo { return GuardInfo{} }

// GuardInfo mirrors the Windows type.
type GuardInfo struct{}
