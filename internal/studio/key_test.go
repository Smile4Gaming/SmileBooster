package studio

import (
	"encoding/base64"
	"image/color"
	"path/filepath"
	"testing"
)

// a video whose green background is taken away: the clip under it shows, the subject stays
func TestExportGreenScreen(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	base := filepath.Join(dir, "base.mp4")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=blue:s=640x360:r=30:d=4", "-f", "lavfi", "-i", "sine=d=4", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", base)
	green := filepath.Join(dir, "green.mp4")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=0x1eb242:s=400x200:r=30:d=4", "-vf", "drawbox=x=150:y=50:w=100:h=100:color=0xd6a082:t=fill,scale=out_color_matrix=bt709",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", green)
	matte := filepath.Join(dir, "matte.cube") // green goes
	_ = WriteCube(matte, base64.StdEncoding.EncodeToString(table(func(r, g, b float64) (float64, float64, float64) {
		if g > r+0.2 && g > b+0.2 {
			return 0, 0, 0
		}
		return 1, 1, 1
	})))
	p := New(Info{File: base, Duration: 4, Width: 640, Height: 360, FPS: 30, Tracks: []string{"Mix"}, Kinds: []string{"mix"}})
	p.Media = []MediaItem{{ID: "m", Kind: "video", File: green, Len: 4, W: 400, H: 200, FPS: 30}}
	p.Overlays = []Overlay{{ID: "k", Kind: "video", Src: green, Start: 1, End: 4, X: 0.5, Y: 0.5, W: 0.625}}
	p.Normalize()
	mask := filepath.Join(dir, "mask.png")
	pngFile(t, mask, 400, 200, color.RGBA{255, 255, 255, 255})
	o := testOpts(dir, 640, 360)
	o.Luts = map[string]string{MatteID("k"): matte}
	o.Overlays = []OverlayMedia{{ID: "k", Mask: mask}}
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	if c := pixel(t, o.Out, "2", 320, 180); c[0] < 180 || c[2] > 170 {
		t.Fatalf("the subject went too: %v", c)
	}
	if c := pixel(t, o.Out, "2", 150, 100); c[2] < 200 || c[1] > 60 {
		t.Fatalf("the green is still there: %v", c)
	}
}

// the same on a piece of the timeline: over a colour, over a picture, sized and moved
func TestExportPieceKey(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	green := filepath.Join(dir, "green.mp4")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=0x1eb242:s=640x360:r=30:d=8", "-f", "lavfi", "-i", "sine=d=8", "-vf", "drawbox=x=270:y=130:w=100:h=100:color=0xd6a082:t=fill,scale=out_color_matrix=bt709",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", green)
	matte := filepath.Join(dir, "matte.cube")
	_ = WriteCube(matte, base64.StdEncoding.EncodeToString(table(func(r, g, b float64) (float64, float64, float64) {
		if g > r+0.2 && g > b+0.2 {
			return 0, 0, 0
		}
		return 1, 1, 1
	})))
	back := filepath.Join(dir, "back.png")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=red:s=640x360", "-frames:v", "1", back)
	p := New(Info{File: green, Duration: 8, Width: 640, Height: 360, FPS: 30, Tracks: []string{"Mix"}, Kinds: []string{"mix"}})
	k := &BackKey{C: "#1eb242", T: 50, S: 35, BgC: "#0000ff"}
	p.Segments = []Segment{{ID: "a", In: 0, Out: 2, Speed: 1, Key: k}, {ID: "b", In: 2, Out: 4, Speed: 1, Key: k, Look: &Look{Scale: 0.5, X: 0.25}},
		{ID: "c", In: 4, Out: 6, Speed: 1, Key: k, Keys: []Key{{At: 4, X: -0.25, Scale: 1}, {At: 5, X: -0.25, Scale: 1}}}, {ID: "d", In: 6, Out: 8, Speed: 1}}
	p.Normalize()
	if p.OnlyCuts() || CardFits(p, ExportOpts{Encoder: "h264_nvenc", OW: 640, OH: 360}, nil) {
		t.Fatal("the picture has to be made again")
	}
	o := testOpts(dir, 640, 360)
	o.Luts, o.Backs = map[string]string{MatteID("a"): matte, MatteID("b"): matte, MatteID("c"): matte}, map[string]string{"b": back}
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	if d, _ := probe(t, o.Out); d < 7.9 || d > 8.15 {
		t.Fatalf("length %v", d)
	}
	skin := func(c [3]int) bool { return c[0] > 180 && c[1] > 110 && c[2] > 80 && c[2] < 180 }
	for _, v := range []struct {
		at   string
		x, y int
		ok   func([3]int) bool
	}{
		{"1", 320, 180, skin}, {"1", 60, 60, func(c [3]int) bool { return c[2] > 200 && c[0] < 40 && c[1] < 60 }},
		{"3", 480, 180, skin}, {"3", 60, 60, func(c [3]int) bool { return c[0] > 200 && c[1] < 60 }}, {"3", 400, 180, func(c [3]int) bool { return c[0] > 200 && c[1] < 60 }},
		{"5", 160, 180, skin}, {"5", 500, 60, func(c [3]int) bool { return c[2] > 200 && c[0] < 40 }},
		{"7", 60, 60, func(c [3]int) bool { return c[1] > 130 && c[2] < 120 }},
	} {
		if c := pixel(t, o.Out, v.at, v.x, v.y); !v.ok(c) {
			t.Fatalf("at %s, %d %d: %v", v.at, v.x, v.y, c)
		}
	}
}
