//go:build windows

package winsys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"gamebooster/internal/sysdir"
)

func TestLockedTemp(t *testing.T) {
	p, release, err := LockedTemp("a.xml", []byte("mine"))
	if err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(p, []byte("theirs"), 0o644) == nil {
		t.Error("the file could be changed")
	}
	if os.Remove(p) == nil || os.Rename(p, p+"2") == nil {
		t.Error("the file could be taken away")
	}
	if os.Rename(filepath.Dir(p), filepath.Dir(p)+"2") == nil {
		t.Error("its folder could be swapped")
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "mine" {
		t.Error("others can't read it", err)
	}
	release()
	if _, err := os.Stat(filepath.Dir(p)); err == nil {
		t.Error("left behind")
	}
}

func TestProtectDir(t *testing.T) {
	if !IsAdmin() {
		t.Skip("needs an administrator")
	}
	dir := t.TempDir()
	if err := ProtectDir(dir); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "x.ps1")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{dir, f} {
		sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.OWNER_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		s := sd.String()
		t.Log(s)
		if strings.Contains(s, ";;;WD)") || strings.Contains(s, ";;;BU)") || strings.Contains(s, ";;;AU)") || !strings.Contains(s, ";;;BA)") {
			t.Error("wrong rights", s)
		}
	}
	if err := os.WriteFile(f, []byte("y"), 0o644); err != nil {
		t.Error("the program itself must be able to write", err)
	}
}

func TestRunLocked(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(sysdir.System(), "whoami.exe"))
	if err != nil {
		t.Skip(err)
	}
	p, release, err := LockedTemp("who.exe", b)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if out, err := RunHidden(20*time.Second, p); err != nil || len(out) == 0 {
		t.Fatal("a held program must still start", err)
	}
	t.Log("as user:", StartAsUser(p, nil, ""))
}

func TestTaskFromLockedFile(t *testing.T) {
	if !IsAdmin() {
		t.Skip("needs an administrator")
	}
	name := `\SmileBoosterTest\t1`
	if !CreateTask(name, filepath.Join(sysdir.System(), "whoami.exe"), "", false, "") {
		t.Fatal("not created")
	}
	defer DeleteTask(name)
	if !TaskExists(name) {
		t.Fatal("not there")
	}
}
