//go:build windows

// Package pctools runs the user's own PowerShell maintenance tools (Network Fix,
// PC Optimizer, PCGuard) from inside Smile Booster. The scripts are embedded in
// the program and extracted into the app-data folder, so the original Desktop\PC
// folder is no longer needed. Each script writes its result files next to itself
// in that folder, and the app reads them back to show the results in its own UI.
package pctools

import (
	"bytes"
	"embed"
	"gamebooster/internal/i18n"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/winsys"
)

//go:embed scripts
var scriptsFS embed.FS

// userTools is <appdata>\SmileBooster\tools, where these files were kept up to
// 3.0.0, and still are for a copy that isn't installed or isn't administrator.
func userTools() string { return filepath.Join(config.Dir(), "tools") }

// toolsDir is where scripts live and write output. They run as administrator,
// so they are kept where only administrators can change them.
var toolsDir = sync.OnceValue(func() string {
	dir, ok := winsys.SafeDir("tools")
	if !ok {
		return userTools()
	}
	if done := filepath.Join(dir, "moved.txt"); !fileExists(done) {
		if err := moveTools(userTools(), dir); err != nil {
			config.Logf("tools: %v", err)
		} else {
			_ = os.WriteFile(done, []byte(time.Now().Format(time.RFC3339)), 0o644)
		}
	}
	return dir
})

// moveTools copies the reports and backups from one tools folder to another
// (files already there are kept), points the backups' paths at the new place,
// and then deletes the old folder. Scripts aren't copied: the program's own are
// written before each use.
func moveTools(from, to string) error {
	if !fileExists(from) {
		return nil
	}
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if !d.Type().IsRegular() || strings.EqualFold(filepath.Ext(p), ".ps1") || fileExists(dst) {
			return nil // links are never followed
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.EqualFold(d.Name(), "fix_results.json") {
			b = []byte(rewriteRoot(string(b), filepath.Join(from, "guard"), filepath.Join(to, "guard")))
		}
		return os.WriteFile(dst, b, 0o644)
	})
	if err != nil {
		return err // the old folder stays
	}
	return os.RemoveAll(from)
}

// KeepForUninstall puts the reports and backups back in the user's folder, so
// they stay when the program is deleted but its settings are kept.
func KeepForUninstall() {
	if dir, ok := winsys.SafeDir("tools"); ok && fileExists(filepath.Join(dir, "moved.txt")) {
		if err := moveTools(dir, userTools()); err != nil {
			config.Logf("tools: %v", err)
		}
		_ = os.Remove(filepath.Join(userTools(), "moved.txt"))
	}
}

// ensure extracts one tool's embedded scripts (e.g. "network") into the app-data
// folder, refreshing them so the versions shipped with the app are always used.
func ensure(tool string) (string, error) {
	dst := filepath.Join(toolsDir(), tool)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	entries, err := scriptsFS.ReadDir("scripts/" + tool)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := scriptsFS.ReadFile("scripts/" + tool + "/" + e.Name())
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), data, 0o644); err != nil {
			return "", err // never run a script that isn't the program's own
		}
	}
	return dst, nil
}

// runPS runs one script hidden (the app is already elevated, so no UAC prompt),
// waiting for it to finish. The script writes its own output files into dst.
func runPS(dst, script string, timeout time.Duration, args ...string) error {
	path := filepath.Join(dst, script)
	argv := append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", path}, args...)
	_, err := winsys.RunHidden(timeout, "powershell.exe", argv...)
	return err
}

// readText reads a result file, stripping the UTF-8 BOM the scripts write.
func readText(dst, name string) string {
	b, err := os.ReadFile(filepath.Join(dst, name))
	if err != nil {
		return ""
	}
	return string(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
}

// runPSEnv runs a script hidden in a single-threaded apartment (the PCGuard and
// optimizer scripts use COM objects) with extra environment variables, e.g.
// SB_HEADLESS=1 so the scripts show no windows of their own.
func runPSEnv(dst, script string, timeout time.Duration, env []string, args ...string) error {
	argv := append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-STA", "-WindowStyle", "Hidden",
		"-File", filepath.Join(dst, script)}, args...)
	cmd := exec.Command("powershell.exe", argv...)
	cmd.Env = append(append(os.Environ(), "SB_LANG="+i18n.Lang()), env...) // scripts write their text in this language
	cmd.Dir = dst
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		return os.ErrDeadlineExceeded
	}
}

// copyTree copies a folder (files and sub-folders), skipping files that exist.
func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if _, err := os.Stat(target); err == nil {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		return os.WriteFile(target, b, 0o644)
	})
}
