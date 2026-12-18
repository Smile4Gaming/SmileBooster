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
	if len(p.Markers) != 2 || p.Markers[0] != 2 || p.Music != nil || len(p.Rows) != 1 || p.Rows[0].Volume != 100 {
		t.Fatalf("normalize: markers %v music %+v rows %+v", p.Markers, p.Music, p.Rows)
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
	// one mixer channel per audio track; a muted one makes its sounds silent
	p.AudioTracks = 2
	p.Normalize()
	p.Rows[1].Mute = true
	if len(p.Rows) != 2 || p.RowFor(AudioClip{Track: 1}).Gain() != 0 || p.RowFor(AudioClip{Track: 0}).Gain() != 1 || p.RowFor(AudioClip{Track: 5}) != nil {
		t.Fatal("row gain")
	}
	// an older project's "music" and "effects" channels move to the sounds and tracks
	old := New(in)
	old.Audio = []AudioClip{{ID: "m", Kind: "music", File: "m.mp3", Len: 5, Volume: 80, Track: 0}, {ID: "s", Kind: "sfx", File: "s.wav", Len: 1, Volume: 100, Track: 1}}
	old.AudioTracks = 2
	old.Music = &Bus{Volume: 50}
	old.SFX = &Bus{Volume: 100, Fx: &AudioFx{Echo: 30}}
	old.Normalize()
	if old.Music != nil || old.SFX != nil || old.Audio[0].Volume != 40 || old.Audio[1].Volume != 100 || old.Rows[1].Fx == nil || old.Rows[1].Fx.Echo != 30 || old.Rows[0].Fx != nil {
		t.Fatalf("older channels: %+v %+v %v %v %+v", old.Audio, old.Rows, old.Music, old.SFX, old.Rows[1].Fx)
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
