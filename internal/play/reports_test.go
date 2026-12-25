package play

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReports(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.json")
	if l := Reports(p); l == nil || len(l) != 0 {
		t.Fatal(l)
	}
	for i := range KeepReports + 5 {
		if err := AddReport(p, Report{Exe: "a.exe", At: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if l := Reports(p); len(l) != KeepReports || l[0].At != KeepReports+4 {
		t.Fatal(len(l), l[0])
	}
	_ = os.WriteFile(p, []byte("null"), 0o644)
	if Reports(p) == nil {
		t.Fatal("null")
	}
}
