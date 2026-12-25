//go:build windows

package pctools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoveTools(t *testing.T) {
	from, to := filepath.Join(t.TempDir(), "old"), filepath.Join(t.TempDir(), "new")
	put := func(rel, body string) {
		p := filepath.Join(from, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(`guard\Scan.ps1`, "changed by someone")
	put(`guard\Reports\a\report.json`, "r")
	put(`network\net-backup.json`, "n")
	put(`guard\Quarantine\f1\fix_results.json`, `{"p":"`+strings.ReplaceAll(filepath.Join(from, "guard"), `\`, `\\`)+`\\Quarantine\\f1\\x.reg"}`)
	if err := moveTools(from, to); err != nil {
		t.Fatal(err)
	}
	if fileExists(filepath.Join(to, `guard\Scan.ps1`)) || fileExists(from) {
		t.Error("scripts must not be kept, and the old folder must go")
	}
	b, _ := os.ReadFile(filepath.Join(to, `guard\Quarantine\f1\fix_results.json`))
	if !strings.Contains(string(b), strings.ReplaceAll(filepath.Join(to, "guard"), `\`, `\\`)) || !fileExists(filepath.Join(to, `network\net-backup.json`)) {
		t.Error("backups", string(b))
	}
}
