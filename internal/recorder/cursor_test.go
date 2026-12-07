package recorder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCursorTrail(t *testing.T) {
	c := CursorTrail{W: 1920, H: 1080}
	c.Add(0, 100, 100)
	c.Add(0.04, 100, 100) // same place: skipped
	c.Add(0.08, 200, 150)
	c.Add(0.12, 5000, 10) // other screen
	c.Add(1.5, 5000, 10)  // still away, but a second later: kept
	c.Add(2.0, 300, 300)
	if len(c.T) != 5 || c.X[2] != -1 {
		t.Fatalf("points: %v %v", c.T, c.X)
	}
	w := c.Window(1.0, 2.5)
	if len(w.T) != 3 || w.T[0] != 0 || w.X[0] != -1 || w.X[2] != 300 {
		t.Fatalf("window: %v %v", w.T, w.X)
	}
	c.DropBefore(1.0)
	if c.T[0] != 0.12 {
		t.Fatalf("drop: %v", c.T)
	}
	p := filepath.Join(t.TempDir(), "c.json.gz")
	if err := c.Save(p); err != nil {
		t.Fatal(err)
	}
	back, err := LoadCursor(p)
	if err != nil || len(back.T) != len(c.T) || back.W != 1920 {
		t.Fatalf("load: %v %+v", err, back)
	}
	if (&CursorTrail{X: []int16{-1, -1}}).Empty() != true || back.Empty() {
		t.Fatal("empty")
	}
}

func TestLibraryRename(t *testing.T) {
	dir := t.TempDir()
	l := NewLibrary(dir)
	f := filepath.Join(dir, "a.mp4")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	l.Add(Clip{File: f, Title: "a", Date: "2026-12-07 10:00"})
	if _, err := l.Rename(f, "bad:name"); err != ErrBadName {
		t.Fatalf("bad name: %v", err)
	}
	c, err := l.Rename(f, "  أفضل لقطة .mp4")
	if err != nil || c.Title != "أفضل لقطة" || filepath.Base(c.File) != "أفضل لقطة.mp4" {
		t.Fatalf("rename: %v %+v", err, c)
	}
	if list := l.List(); len(list) != 1 || list[0].File != c.File {
		t.Fatalf("list: %+v", list)
	}
}
