package booster

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEmptyDirs(t *testing.T) {
	// The root sits under a folder named Temp, like the test folder on Windows:
	// only names below the root may decide what stays.
	root := filepath.Join(t.TempDir(), "Temp", "root")
	mk := func(p string) { _ = os.MkdirAll(filepath.Join(root, p), 0o755) }
	mk("OldApp/cache/x")      // empty branch: OldApp listed once
	mk("Microsoft/Something") // kept
	mk("Used/sub")            // has a file below
	_ = os.WriteFile(filepath.Join(root, "Used", "sub", "f.txt"), []byte("x"), 0o644)
	mk("Used/emptyone")
	old := time.Now().Add(-60 * 24 * time.Hour)
	for _, p := range []string{"OldApp/cache/x", "OldApp/cache", "OldApp", "Used/emptyone"} {
		_ = os.Chtimes(filepath.Join(root, p), old, old)
	}
	got := FindEmptyDirs([]string{root}, 30*24*time.Hour, 3)
	if len(got) != 2 || filepath.Base(got[0].Path) != "OldApp" || filepath.Base(got[1].Path) != "emptyone" || got[0].Age < 59 {
		t.Fatalf("found: %+v", got)
	}
	_ = os.WriteFile(filepath.Join(root, "OldApp", "cache", "new.txt"), []byte("x"), 0o644)
	if err := RemoveEmptyDir(got[0].Path, []string{root}); err != ErrNotEmpty {
		t.Fatalf("a folder that got a file must stay: %v", err)
	}
	if err := RemoveEmptyDir(got[1].Path, []string{root}); err != nil {
		t.Fatal(err)
	}
	if err := RemoveEmptyDir("/etc", []string{root}); err == nil {
		t.Fatal("outside the roots must be refused")
	}
}
