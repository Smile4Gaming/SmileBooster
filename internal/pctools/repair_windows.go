//go:build windows

package pctools

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gamebooster/internal/sysdir"
	"gamebooster/internal/winsys"
)

// FileCheck is the result of checking one file.
type FileCheck struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	Defender string `json:"defender"` // clean | threat | unknown
	Signed   string `json:"signed"`   // Valid | NotSigned | HashMismatch | ...
	Signer   string `json:"signer"`
}

// CheckFile hashes a file, asks Windows Defender to scan it (without removing
// anything) and reads its digital signature.
func CheckFile(path string) (FileCheck, error) {
	r := FileCheck{Path: path, Name: filepath.Base(path), Defender: "unknown"}
	f, err := os.Open(path)
	if err != nil {
		return r, err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	f.Close()
	if err != nil {
		return r, err
	}
	r.Size, r.SHA256 = n, hex.EncodeToString(h.Sum(nil))
	mp := filepath.Join(sysdir.ProgramFiles(), "Windows Defender", "MpCmdRun.exe")
	if _, err := os.Stat(mp); err == nil {
		cmd := exec.Command(mp, "-Scan", "-ScanType", "3", "-File", path, "-DisableRemediation")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		done := make(chan error, 1)
		if cmd.Start() == nil {
			go func() { done <- cmd.Wait() }()
			select {
			case err := <-done:
				switch code := exitCode(err); code {
				case 0:
					r.Defender = "clean"
				case 2:
					r.Defender = "threat"
				}
			case <-time.After(3 * time.Minute):
				_ = cmd.Process.Kill()
			}
		}
	}
	script := `$s = Get-AuthenticodeSignature -LiteralPath $env:SB_FILE; @{status = [string]$s.Status; signer = if ($s.SignerCertificate) { $s.SignerCertificate.GetNameInfo('SimpleName', $false) } else { '' } } | ConvertTo-Json -Compress`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.Env = append(os.Environ(), "SB_FILE="+path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if out, err := cmd.Output(); err == nil {
		var sig struct{ Status, Signer string }
		if json.Unmarshal(out, &sig) == nil {
			r.Signed, r.Signer = sig.Status, sig.Signer
		}
	}
	return r, nil
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return -1
}

// RepairResult is what the Windows repair found.
type RepairResult struct {
	Image string    `json:"image"` // DISM: Healthy | Repairable | NonRepairable | "" (didn't finish)
	SFC   SFCResult `json:"sfc"`
	Error string    `json:"error,omitempty"`
}

// RepairWindows runs DISM (repairs Windows' own copy of its files, from
// Windows Update) and then System File Checker (puts back broken system
// files). Each takes several minutes. step is told which one runs.
func RepairWindows(step func(string)) RepairResult {
	var r RepairResult
	step("dism")
	out, err := winsys.RunHidden(90*time.Minute, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
		"$r = Repair-WindowsImage -Online -RestoreHealth -NoRestart; [string]$r.ImageHealthState")
	if err == nil {
		r.Image = strings.TrimSpace(string(out))
		if i := strings.LastIndexAny(r.Image, "\r\n"); i >= 0 {
			r.Image = strings.TrimSpace(r.Image[i+1:])
		}
	}
	step("sfc")
	start := time.Now()
	sfc := filepath.Join(sysdir.Windows(), "Sysnative", "sfc.exe") // the 64-bit one even from a 32-bit view
	if _, err := os.Stat(sfc); err != nil {
		sfc = filepath.Join(sysdir.Windows(), "System32", "sfc.exe")
	}
	if _, err := winsys.RunHidden(90*time.Minute, sfc, "/scannow"); err != nil && err.Error() == "timeout" {
		r.Error = "timeout"
	}
	if b, err := os.ReadFile(filepath.Join(sysdir.Windows(), "Logs", "CBS", "CBS.log")); err == nil {
		r.SFC = ParseCBS(string(b), start)
	}
	return r
}
