//go:build windows

package updater

import (
	"errors"
	"fmt"
	"gamebooster/internal/i18n"
	"gamebooster/internal/sysdir"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gamebooster/internal/winsys"
)

// packagedWinget is the newest winget.exe in its real package folder, if this
// program runs as administrator and that copy works ("" otherwise).
var packagedWinget = sync.OnceValue(func() string {
	if !winsys.IsAdmin() {
		return ""
	}
	list, _ := filepath.Glob(filepath.Join(sysdir.ProgramFiles(), "WindowsApps", "Microsoft.DesktopAppInstaller_*_x64__8wekyb3d8bbwe", "winget.exe"))
	sort.Slice(list, func(i, j int) bool { return newerPackage(list[i], list[j]) })
	for _, p := range list {
		if out, err := winsys.RunHidden(20*time.Second, p, "--version"); err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "v") {
			return p
		}
	}
	return ""
})

// wingetPath finds winget.exe. The plain "winget" alias is often not on PATH
// for an elevated, non-interactive process, so we also try the per-user
// WindowsApps alias and the real package folder.
func wingetPath() (string, bool) {
	// as administrator, only the real package folder: the other places can be
	// changed by any program of the user
	if p := packagedWinget(); p != "" {
		return p, true
	}
	if p, err := exec.LookPath("winget"); err == nil && p != "" {
		return p, true
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		p := filepath.Join(local, "Microsoft", "WindowsApps", "winget.exe")
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
	}
	return "", false
}

// Version returns winget's version and whether it is available.
func Version() (string, bool) {
	exe, ok := wingetPath()
	if !ok {
		return "", false
	}
	out, err := winsys.RunHidden(20*time.Second, exe, "--version")
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(decodeConsole(out)), true
}

// List returns the installed programs that have an update available.
func List() ([]Upd, error) {
	exe, ok := wingetPath()
	if !ok {
		return nil, errors.New(i18n.T("winget غير موجود"))
	}
	base := []string{"upgrade", "--accept-source-agreements"}
	out, err := winsys.RunHidden(90*time.Second, exe, append(base, "--disable-interactivity")...)
	text := decodeConsole(out)
	if err != nil && strings.Contains(strings.ToLower(text), "disable-interactivity") {
		// older winget without that flag
		out, err = winsys.RunHidden(90*time.Second, exe, base...)
		text = decodeConsole(out)
	}
	list := parseUpgradeList(text)
	if len(list) == 0 && err != nil {
		return nil, fmt.Errorf(i18n.T("تعذر فحص التحديثات: %v"), err)
	}
	return list, nil
}

// Upgrade installs the update for one program silently. source narrows the
// catalog to the one the program was found in (e.g. "winget" or "msstore").
func Upgrade(id, source string) error {
	exe, ok := wingetPath()
	if !ok {
		return errors.New(i18n.T("winget غير موجود"))
	}
	args := []string{"upgrade", "--id", id, "--exact", "--silent",
		"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"}
	if source != "" {
		args = append(args, "--source", source)
	}
	out, err := winsys.RunHidden(15*time.Minute, exe, args...)
	if err == nil {
		return nil
	}
	// surface a short reason: the last meaningful line, plus the exit code
	text := decodeConsole(out)
	reason := lastLine(text)
	if reason == "" {
		reason = err.Error()
	}
	return errors.New(reason)
}

func lastLine(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}
