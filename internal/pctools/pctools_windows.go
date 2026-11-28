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
	"syscall"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/winsys"
)

//go:embed scripts
var scriptsFS embed.FS

// toolsDir is <appdata>\SmileBooster\tools — where scripts live and write output.
func toolsDir() string { return filepath.Join(config.Dir(), "tools") }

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
		_ = os.WriteFile(filepath.Join(dst, e.Name()), data, 0o644)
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
