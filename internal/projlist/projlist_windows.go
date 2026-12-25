//go:build windows

package projlist

import (
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/winsys"
)

// Dir is where project files are saved by default: Documents\Smile Booster\Projects.
func Dir() string {
	docs, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil || docs == "" {
		docs = filepath.Join(os.Getenv("USERPROFILE"), "Documents")
	}
	return filepath.Join(docs, "Smile Booster", "Projects")
}

// Launch opens a project file in its own studio window.
func Launch(path string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return startStudio(exe, "--project", path)
}

// StartStudio opens the studio with these arguments in its own process.
func StartStudio(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return startStudio(exe, args...)
}

// The studio opens videos and projects from anywhere and needs nothing from
// the administrator, so it runs with the user's normal rights.
func startStudio(exe string, args ...string) error {
	if winsys.IsAdmin() {
		err := winsys.StartAsUser(exe, args, filepath.Dir(exe))
		if err == nil {
			return nil
		}
		config.Logf("studio: %v", err)
	}
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// Pick asks for a project file to open.
func Pick() (string, bool) {
	dir := Dir()
	if _, err := os.Stat(dir); err != nil {
		dir = winsys.DesktopDir()
	}
	return winsys.PickOpenFileIn(i18n.T("افتح مشروع"), i18n.T("مشروع Smile Booster"), "*"+Ext, dir)
}
