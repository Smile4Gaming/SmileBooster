package studio

import (
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

// coverClip is a fine black and white pattern: what a cover leaves of it shows.
func coverClip(t *testing.T, dir string) string {
	t.Helper()
	f := filepath.Join(dir, "fine.mp4")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=black:s=640x360:r=30:d=8", "-f", "lavfi", "-i", "sine=d=8",
		"-vf", "geq=lum='if(mod(floor(X/4)+floor(Y/4),2),235,16)':cb=128:cr=128", "-c:v", "libx264", "-crf", "8", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", f)
	return f
}

// spread says how much a part of a frame differs from its own average.
func spread(t *testing.T, file, at, crop string) (avg, dev float64) {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-ss", at, "-i", file, "-frames:v", "1", "-vf", "crop="+crop+",format=gray", "-f", "rawvideo", "-").Output()
	if err != nil || len(out) == 0 {
		t.Fatalf("frame at %s: %v", at, err)
	}
	for _, v := range out {
		avg += float64(v)
	}
	avg /= float64(len(out))
	for _, v := range out {
		dev += math.Abs(float64(v) - avg)
	}
	return avg, dev / float64(len(out))
}

func TestCoverHides(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := coverClip(t, dir)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30, Tracks: []string{"Mix"}, Kinds: []string{"mix"}})
	p.Overlays = []Overlay{
		{ID: "blur", Kind: "cover", Start: 1, End: 7, X: 0, Y: 0, W: 0.25, H: 0.25, In: "pop", Rot: 30, Style: map[string]any{"mode": "blur", "amt": 0.0}},
		{ID: "pix", Kind: "cover", Start: 1, End: 7, X: 1, Y: 1, W: 0.25, H: 0.25, Style: map[string]any{"mode": "pixel", "amt": 60.0}},
		{ID: "one", Kind: "cover", Start: 1, End: 7, X: 0.5, Y: 1, W: 0.2, H: 0.2, Style: map[string]any{"mode": "solid", "color": "#ffffff;drawtext"}},
		{ID: "move", Kind: "cover", Start: 1, End: 7, X: 0.2, Y: 0.5, W: 0.2, H: 0.2, KeyLin: true, Style: map[string]any{"mode": "solid", "color": "#ffffff"},
			Keys: []Key{{At: 0, X: 0.2, Y: 0.5, Scale: 3, Rot: 90}, {At: 4, X: 0.8, Y: 0.5}}},
	}
	p.Normalize()
	if o := p.Overlays[0]; o.X != 0.125 || o.Y != 0.125 || o.In != "none" || o.Rot != 0 || p.Overlays[3].Keys[0].Scale != 1 {
		t.Fatalf("not kept inside the frame: %+v", o)
	}
	if p.OnlyCuts() {
		t.Fatal("a cover needs the picture made again")
	}
	check := func(file string) {
		t.Helper()
		if _, d := spread(t, file, "0.5", "150:80:4:4"); d < 80 {
			t.Fatalf("covered before its time: %v", d)
		}
		if _, d := spread(t, file, "4", "150:80:4:4"); d > 12 { // even at its weakest
			t.Fatalf("the blur lets it show: %v", d)
		}
		if _, d := spread(t, file, "4", "150:80:484:274"); d > 25 {
			t.Fatalf("the squares let it show: %v", d)
		}
		if a, d := spread(t, file, "4", "120:64:260:292"); d > 3 || a > 30 { // a bad colour is black
			t.Fatalf("one colour: %v %v", a, d)
		}
		if _, d := spread(t, file, "4", "150:80:200:20"); d < 80 {
			t.Fatalf("the rest was touched: %v", d)
		}
		if a, d := spread(t, file, "1.1", "110:60:80:150"); d > 6 || a < 220 {
			t.Fatalf("moving, start: %v %v", a, d)
		}
		if a, d := spread(t, file, "6", "116:60:454:150"); d > 6 || a < 220 {
			t.Fatalf("moving, end: %v %v", a, d)
		}
	}
	o := testOpts(dir, 640, 360)
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	check(o.Out)
}
