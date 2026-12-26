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
