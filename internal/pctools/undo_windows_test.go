package pctools

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// One thing is put back and the rest stays, with the real script on a real
// (test) startup entry.
func TestUndoOne(t *testing.T) {
	const key = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		t.Skip(err)
	}
	defer k.Close()
	names := []string{"SmileBoosterTestA", "SmileBoosterTestB"}
	off := []byte{3, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1}
	for _, n := range names {
		if err := k.SetBinaryValue(n, off); err != nil {
			t.Skip(err)
		}
		defer k.DeleteValue(n)
	}
	dir := t.TempDir()
	src, err := os.ReadFile(filepath.Join("scripts", "optimizer", "undo.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "undo.ps1")
	_ = os.WriteFile(script, src, 0o644)
	backup := filepath.Join(dir, "backup.json")
	_ = os.WriteFile(backup, []byte(`{"Created":"2026-12-01T10:00:00","Services":[],"Tasks":[],"Store":[],"Startup":[{"Source":"HKCU_Run","Entry":"SmileBoosterTestA","Approved":"AgAAAAAAAAAAAAAA"},{"Source":"HKCU_Run","Entry":"SmileBoosterTestB","Approved":null}]}`), 0o644)
	undo := func(c OptChange) {
		b, _ := json.Marshal([]OptChange{c})
		pick := filepath.Join(dir, "only.json")
		_ = os.WriteFile(pick, b, 0o644)
		cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, "-Only", pick)
		cmd.Env = append(os.Environ(), "SB_HEADLESS=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	left := func() []OptChange {
		b, err := os.ReadFile(backup)
		if err != nil {
			return nil
		}
		return parseOptChanges(b)
	}
	undo(left()[0])
	if v, _, err := k.GetBinaryValue(names[0]); err != nil || v[0] != 2 {
		t.Errorf("the first was not put back: %v %v", v, err)
	}
	if v, _, err := k.GetBinaryValue(names[1]); err != nil || v[0] != 3 {
		t.Errorf("the second was touched: %v %v", v, err)
	}
	l := left()
	if len(l) != 1 || l[0].Show != names[1] {
		t.Fatalf("%+v", l)
	}
	undo(l[0])
	if _, _, err := k.GetBinaryValue(names[1]); err == nil {
		t.Error("the second was not put back")
	}
	if len(left()) != 0 {
		t.Error("the backup still has something")
	}
}
