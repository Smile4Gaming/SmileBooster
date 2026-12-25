//go:build windows

// Package sysdir gives Windows' own folders from Windows itself. The
// environment variables with the same names can be changed by any program of
// the user, so they are not used for anything that runs as administrator.
package sysdir

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Windows is the Windows folder (C:\Windows).
func Windows() string {
	if d, err := windows.GetSystemWindowsDirectory(); err == nil && d != "" {
		return d
	}
	return `C:\Windows`
}

// System is the system folder (C:\Windows\System32).
func System() string {
	if d, err := windows.GetSystemDirectory(); err == nil && d != "" {
		return d
	}
	return filepath.Join(Windows(), "System32")
}

// ProgramFiles is the folder programs are installed in.
func ProgramFiles() string {
	if d, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0); err == nil && d != "" {
		return d
	}
	return `C:\Program Files`
}
