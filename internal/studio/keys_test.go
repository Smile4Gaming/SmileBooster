package studio

import (
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

func TestNormKeys(t *testing.T) {
	k := normKeys([]Key{{At: 2, X: 9, Scale: 0}, {At: 1, Rot: 5000}, {At: 1.01, Y: -0.2, Scale: 20}, {At: math.NaN()}}, -1.5, 1.5, 5)
	if len(k) != 2 {
		t.Fatalf("keys %+v", k)
	}
	if k[0].At != 1.01 || k[0].Scale != 5 || k[0].Y != -0.2 { // the later of two close points wins
		t.Fatalf("first %+v", k[0])
	}
	if k[1].X != 1.5 || k[1].Scale != 1 {
		t.Fatalf("second %+v", k[1])
	}
}

func TestKeyExpr(t *testing.T) {
	if e := keyExpr([]float64{0, 1}, []float64{5, 5}, false, "t"); e != "5.000" {
		t.Fatalf("still value: %s", e)
	}
	e := keyExpr([]float64{0, 2}, []float64{0, 10}, true, "t")
	if e != "0.000+(10.000)*clip((t-0.000)/2.000,0,1)" {
		t.Fatalf("straight: %s", e)
	}
}

// a piece that grows, moves and turns over time, and a sticker that moves
func TestExportWithKeys(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	sq := filepath.Join(dir, "square.mp4")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=red:s=400x400:r=30:d=3",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", sq)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30,
		Tracks: []string{"Mix", "Game", "Mic", "Discord"}, Kinds: []string{"mix", "allbut", "input", "app"}})
	p.Media = []MediaItem{{ID: "m1", Kind: "video", File: sq, Name: "square", Len: 3, W: 400, H: 400, FPS: 30}}
	p.Segments = []Segment{
		// small on the left at the start, whole and in the middle at 2 s (source time 2.5)
		{ID: "a", In: 0.5, Out: 2.9, Speed: 1, Src: sq, Keys: []Key{{At: 0.5, X: -0.35, Scale: 0.3}, {At: 2.5, Scale: 1, Rot: 45}}, KeyLin: true},
		{ID: "b", In: 3, Out: 4, Speed: 1},
	}
	p.Normalize()
	if p.OnlyCuts() {
		t.Fatal("keys are not only cuts")
	}
	o := testOpts(dir, 640, 360)
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	px := func(at string, x, y int) (int, int, int) {
		out, err := exec.Command("ffmpeg", "-v", "error", "-ss", at, "-i", o.Out, "-frames:v", "1",
			"-vf", "crop=1:1:"+strconv.Itoa(x)+":"+strconv.Itoa(y)+",format=rgb24", "-f", "rawvideo", "-").Output()
		if err != nil || len(out) < 3 {
			t.Fatalf("pixel at %s: %v", at, err)
		}
		return int(out[0]), int(out[1]), int(out[2])
	}
	isRed := func(r, g, b int) bool { return r > 180 && g < 70 && b < 70 }
	// at the start: a small square left of the middle (320-0.35*640 = 96)
	if r, g, b := px("0.05", 96, 180); !isRed(r, g, b) {
		t.Fatalf("start, left: %d %d %d", r, g, b)
	}
	if r, g, b := px("0.05", 320, 180); isRed(r, g, b) {
		t.Fatal("start: the middle should be empty")
	}
	// at 2 s: whole size in the middle, turned 45° (a corner reaches far up)
	if r, g, b := px("2.1", 320, 180); !isRed(r, g, b) {
		t.Fatalf("end, middle: %d %d %d", r, g, b)
	}
	if r, g, b := px("2.1", 320, 4); !isRed(r, g, b) { // the turned square's top corner
		t.Fatalf("end, turned top: %d %d %d", r, g, b)
	}
	if r, g, b := px("2.1", 140, 20); isRed(r, g, b) { // but not a straight square's corner
		t.Fatalf("end, not turned: %d %d %d", r, g, b)
	}
}
