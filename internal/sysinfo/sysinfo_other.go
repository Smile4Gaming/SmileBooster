//go:build !windows

package sysinfo

import "gamebooster/internal/i18n"

// Collect returns an empty inventory off Windows (the app is Windows-only).
func Collect(force bool) Specs {
	return Specs{Error: i18n.T("غير مدعوم على هذا النظام")}
}
