package studio

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestStartWith(t *testing.T) {
	list := []MediaItem{{Kind: "image", File: "p.png"}, {Kind: "video", File: "silent.mp4", Len: 4, W: 640, H: 360, FPS: 30},
		{Kind: "video", File: "b.mp4", Len: 10, W: 1920, H: 1080, FPS: 60, Audio: 1}, {Kind: "video", File: "c.mp4", Len: 3, W: 720, H: 1280, FPS: 30, Audio: 1}}
	base := baseVideo(list)
	if base != 2 || baseVideo(list[:1]) != -1 || baseVideo(list[:2]) != 1 {
		t.Fatal(base)
	}
	p := New(Info{File: "b.mp4", Duration: 10, Width: 1920, Height: 1080, FPS: 60, Tracks: []string{"x"}})
	p.startWith(list, base)
	if len(p.Media) != 4 || len(p.Segments) != 3 || p.Segments[0].Src != "silent.mp4" || p.Segments[1].Src != "" || p.OutDuration() != 17 {
		t.Fatalf("%+v", p)
	}
	// saved, then opened from outside
	f := filepath.Join(t.TempDir(), "x.sbproj")
	if err := WriteProjectFile(f, "x", p, time.Now()); err != nil {
		t.Fatal(err)
	}
	pf, err := ReadProjectFile(f)
	if err != nil {
		t.Fatal(err)
	}
	q, err := pf.ForClip(Info{File: "b.mp4", Duration: 10})
	if err != nil || len(q.Segments) != 3 || q.OutDuration() != 17 || q.Segments[2].Src != "c.mp4" {
		t.Fatalf("%v %+v", err, q)
	}
}

func TestProbeUpright(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	d := t.TempDir()
	a, b := filepath.Join(d, "a.mp4"), filepath.Join(d, "b.mp4")
	if o, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=320x180:r=30:d=0.5", "-c:v", "mpeg4", a).CombinedOutput(); err != nil {
		t.Skipf("%v %s", err, o)
	}
	if o, err := exec.Command(ff, "-v", "error", "-display_rotation", "90", "-i", a, "-c", "copy", b).CombinedOutput(); err != nil {
		t.Skipf("%v %s", err, o)
	}
	log, _ := exec.Command(ff, "-hide_banner", "-i", b).CombinedOutput()
	if p := ParseProbe(string(log)); p.Width != 180 || p.Height != 320 {
		t.Fatalf("%+v\n%s", p, log)
	}
}
