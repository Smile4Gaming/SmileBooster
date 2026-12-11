package studio

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProjectFile(t *testing.T) {
	dir := t.TempDir()
	in := Info{File: `C:\Clips\Tarkov 2026-12-11.mp4`, Duration: 60, Width: 1920, Height: 1080, FPS: 60, Tracks: []string{"Mic", "Game"}}
	p := New(in)
	p.Segments[0].Out = 30
	p.Markers = []float64{5, 5.01, 2}
	p.Normalize()
	if len(p.Markers) != 2 || p.Markers[0] != 2 || p.Music == nil || p.Music.Volume != 100 {
		t.Fatalf("normalize: markers %v music %+v", p.Markers, p.Music)
	}
	path := filepath.Join(dir, "Tarkov"+ProjectExt)
	now := time.Unix(1_800_000_000, 0)
	if err := WriteProjectFile(path, "Tarkov", p, now); err != nil {
		t.Fatal(err)
	}
	f, err := ReadProjectFile(path)
	if err != nil || f.Title != "Tarkov" || f.Project.Source != in.File {
		t.Fatalf("read: %v %+v", err, f)
	}
	got, err := f.ForClip(in)
	if err != nil || got.Segments[0].Out != 30 {
		t.Fatalf("for clip: %v", err)
	}
	if _, err := f.ForClip(Info{File: in.File, Duration: 90}); err == nil {
		t.Fatal("another length is another clip")
	}
	_ = os.WriteFile(filepath.Join(dir, "x.sbproj"), []byte(`{"hello":1}`), 0o644)
	if _, err := ReadProjectFile(filepath.Join(dir, "x.sbproj")); err != ErrNotProject {
		t.Fatalf("not a project: %v", err)
	}
	// a bus that is muted makes its sounds silent in the export
	p.Music.Mute = true
	if p.BusFor(AudioClip{Kind: "music"}).Gain() != 0 || p.BusFor(AudioClip{Kind: "sfx"}).Gain() != 1 {
		t.Fatal("bus gain")
	}
}

func TestVersions(t *testing.T) {
	data := t.TempDir()

	in := Info{File: `C:\Clips\clip.mp4`, Duration: 40, Width: 1920, Height: 1080, FPS: 60}
	p := New(in)
	t0 := time.Unix(1_800_000_000, 0)
	for i := 0; i < MaxVersions+5; i++ {
		p.Segments[0].Out = float64(10 + i%20)
		if err := AddVersion(data, p, "auto", t0.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	v := Versions(data, in.File)
	if len(v) != MaxVersions || v[0].At <= v[1].At {
		t.Fatalf("versions: %d %+v", len(v), v[:2])
	}
	back, err := LoadVersion(data, in, v[0].ID)
	if err != nil || back.Segments[0].Out != float64(10+(MaxVersions+4)%20) {
		t.Fatalf("load: %v %+v", err, back)
	}
	if _, err := LoadVersion(data, in, "../../x"); err == nil {
		t.Fatal("a bad id must be refused")
	}
}
