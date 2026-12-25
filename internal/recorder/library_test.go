package recorder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLibraryAddListDelete(t *testing.T) {
	dir := t.TempDir()
	l := NewLibrary(dir)
	a := filepath.Join(dir, "a.mp4")
	b := filepath.Join(dir, "b.mp4")
	_ = os.WriteFile(a, []byte("aaaa"), 0o644)
	_ = os.WriteFile(b, []byte("bb"), 0o644)
	l.Add(Clip{File: a, Date: "2026-11-27 10:00"})
	l.Add(Clip{File: b, Date: "2026-11-27 11:00"})
	l.Add(Clip{File: filepath.Join(dir, "gone.mp4"), Date: "2026-11-27 12:00"}) // file missing
	got := l.List()
	if len(got) != 2 || got[0].File != b || got[1].Size != 4 {
		t.Fatalf("list = %+v", got)
	}
	if err := l.Delete(filepath.Join(dir, "../../etc/passwd")); err == nil {
		t.Fatal("must refuse paths that are not clips")
	}
	if err := l.Delete(a); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Error("file should be deleted")
	}
	if got := l.List(); len(got) != 1 || got[0].File != b {
		t.Errorf("after delete = %+v", got)
	}
}

func TestNamesAndLeftovers(t *testing.T) {
	if g := GameLabel(`C:\Games\EscapeFromTarkov.exe`); g != "EscapeFromTarkov" {
		t.Errorf("label = %q", g)
	}
	if g := GameLabel(`bad:na*me?.exe`); g != "bad na me" {
		t.Errorf("label = %q", g)
	}
	tm := time.Date(2026, 11, 27, 23, 40, 5, 0, time.Local)
	if n := BaseName("", tm); n != "Smile Booster 2026-11-27 23-40-05" {
		t.Errorf("base = %q", n)
	}
	dir := t.TempDir()
	base := filepath.Join(dir, "Tarkov 2026-11-27 23-40-05")
	for _, n := range []int{2, 1, 10} {
		_ = os.WriteFile(PartPath(base, n), []byte("x"), 0o644)
	}
	_ = os.WriteFile(filepath.Join(dir, "other.mkv"), []byte("x"), 0o644)
	got := LeftoverParts(dir)
	if len(got) != 1 || len(got[base]) != 3 || !strings.HasSuffix(got[base][2], "recording-10.mkv") || !strings.HasSuffix(got[base][0], "recording-1.mkv") {
		t.Errorf("leftovers = %v", got)
	}
	p := filepath.Join(dir, "x.mp4")
	if UniquePath(p) != p {
		t.Error("free name should be kept")
	}
	_ = os.WriteFile(p, nil, 0o644)
	if UniquePath(p) != filepath.Join(dir, "x (2).mp4") {
		t.Errorf("unique = %s", UniquePath(p))
	}
}

func TestProgressAndLog(t *testing.T) {
	var ot float64
	var sz int64
	for _, l := range []string{"frame=120", "out_time_us=2500000", "total_size=1048576", "progress=continue", "out_time_us=N/A"} {
		ParseProgress(l, &ot, &sz)
	}
	if ot != 2.5 || sz != 1048576 {
		t.Errorf("progress = %v %v", ot, sz)
	}
	log := "[in#1 @ 0x1] Ignoring maximum wav data size, file may be invalid\r\n[aist#1] Guessed Channel Layout: stereo\n[hevc_nvenc @ 0x2] OpenEncodeSessionEx failed\n"
	if c := CleanLog(log); c != "[hevc_nvenc @ 0x2] OpenEncodeSessionEx failed" {
		t.Errorf("clean = %q", c)
	}
}

func TestGameFolders(t *testing.T) {
	GameFolder = func(exe string) string {
		return map[string]string{"r6.exe": "Tom Clancy's Rainbow Six: Siege", "dots.exe": "..", "v.exe": "Half-Life 2.5"}[exe]
	}
	defer func() { GameFolder = nil }()
	for exe, want := range map[string]string{"r6.exe": "Tom Clancy's Rainbow Six Siege", "dots.exe": "dots", "v.exe": "Half-Life 2.5", "cod.exe": "cod", "": ""} {
		if got := SaveDir("/clips", exe, true); filepath.Clean(got) != filepath.Join("/clips", want) {
			t.Errorf("%s: %s", exe, got)
		}
	}
	if SaveDir("/clips", "r6.exe", false) != "/clips" || SaveDir("", "r6.exe", true) != "" {
		t.Error("off, or no folder")
	}
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "Siege"), 0o755)
	for _, f := range []string{"a.recording-1.mkv", "Siege/b.recording-1.mkv", "Siege/b.recording-2.mkv"} {
		_ = os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644)
	}
	if m := LeftoverParts(dir); len(m) != 2 || len(m[filepath.Join(dir, "Siege", "b")]) != 2 {
		t.Errorf("%v", m)
	}
}
