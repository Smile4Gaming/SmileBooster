package studio

import (
	"math"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestMediaPiecesNormalize(t *testing.T) {
	p := New(Info{File: "x.mp4", Duration: 10, Width: 1920, Height: 1080, FPS: 60, Tracks: []string{"Mix"}, Kinds: []string{"mix"}})
	p.Media = []MediaItem{{ID: "m1", Kind: "video", File: `C:\v\phone.mp4`, Name: "phone", Len: 6, W: 1080, H: 1920, Audio: 1}}
	p.Segments = []Segment{
		{ID: "a", In: 0, Out: 4, Speed: 1},
		{ID: "b", In: 2, Out: 9, Speed: 1, Src: `c:\V\PHONE.mp4`, Look: &Look{Scale: 1, Rot: 720}}, // past the video's end; a look that changes nothing
		{ID: "c", In: 0, Out: 1.5, Speed: 1, Src: `C:\v\phone.mp4`, Look: &Look{Fit: "fill", Scale: 9, X: 3, Rot: 450}},
		{ID: "d", In: 1, Out: 2, Speed: 1, Src: `C:\v\gone.mp4`}, // not in the project's files any more
		{ID: "e", In: 3, Out: 6, Speed: 1},                       // the same moments as "a": a copy plays them again
	}
	p.Normalize()
	ids := []string{}
	for _, s := range p.Segments {
		ids = append(ids, s.ID)
	}
	if strings.Join(ids, ",") != "a,b,c,e" {
		t.Fatalf("pieces: %v", ids)
	}
	b, c, e := p.Segments[1], p.Segments[2], p.Segments[3]
	if b.Out != 6 || b.Look != nil {
		t.Fatalf("b: %+v", b)
	}
	if c.In != 0 || c.Out != 1.5 { // before "b" in the same video: kept as it is
		t.Fatalf("c: %+v", c)
	}
	if c.Look == nil || c.Look.Scale != 5 || c.Look.X != 1.5 || c.Look.Rot != 90 || c.Look.Fit != "fill" {
		t.Fatalf("c look: %+v", c.Look)
	}
	if e.In != 3 || e.Out != 6 {
		t.Fatalf("e: %+v", e)
	}
	// moments of the opened clip map only to its own pieces
	if o, ok := p.ToOutput(3.5); !ok || o != 3.5 {
		t.Fatalf("to output: %v %v", o, ok)
	}
	if p.OnlyCuts() {
		t.Fatal("another video needs the picture made again")
	}
	// cutting dead time touches the opened clip only
	p.CutOut([]Range{{From: 2, To: 3}})
	if len(p.Segments) != 5 || p.Segments[0].Out != 2 || p.Segments[1].In != 3 || p.Segments[2].ID != "b" || p.Segments[2].In != 2 || p.Segments[2].Out != 6 {
		t.Fatalf("after cut: %+v", p.Segments)
	}
	// which sound of another video goes on which track
	game := Track{Stream: 1}
	if mediaStream(MediaItem{Audio: 1}, game, true) != 0 || mediaStream(MediaItem{Audio: 1}, Track{Stream: 2}, false) != -1 ||
		mediaStream(MediaItem{Audio: 4}, Track{Stream: 2}, false) != 2 || mediaStream(MediaItem{}, game, true) != -1 {
		t.Fatal("media streams")
	}
}

func TestExportWithOtherVideo(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	// a square red video with one sound
	sq := filepath.Join(dir, "square.mp4")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=red:s=400x400:r=30:d=3", "-f", "lavfi", "-i", "sine=f=500:d=3",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", sq)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30,
		Tracks: []string{"Mix", "Game", "Mic", "Discord"}, Kinds: []string{"mix", "allbut", "input", "app"}})
	p.Media = []MediaItem{{ID: "m1", Kind: "video", File: sq, Name: "square", Len: 3, W: 400, H: 400, FPS: 30, Audio: 1}}
	p.Segments = []Segment{
		{ID: "a", In: 0, Out: 2, Speed: 1},
		{ID: "b", In: 0.5, Out: 2.5, Speed: 1, Src: sq, Trans: &Transition{Type: "fade", Dur: 0.3}},
		{ID: "c", In: 3, Out: 4, Speed: 1, Look: &Look{Rot: 90, Scale: 0.5}},
		{ID: "d", In: 2.5, Out: 3, Speed: 1, Src: sq, Look: &Look{Fit: "fill"}},
	}
	o := testOpts(dir, 640, 360)
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	want := p.OutDuration() // 2 + 2 - 0.3 + 1 + 0.5 = 5.2
	if d, _ := probe(t, o.Out); math.Abs(d-want) > 0.15 || math.Abs(want-5.2) > 1e-9 {
		t.Fatalf("length %.3f want %.3f", d, want)
	}
	px := func(at string, x, y int) (int, int, int) { // one pixel of the saved video
		out, err := exec.Command("ffmpeg", "-v", "error", "-ss", at, "-i", o.Out, "-frames:v", "1",
			"-vf", "crop=1:1:"+strconv.Itoa(x)+":"+strconv.Itoa(y)+",format=rgb24", "-f", "rawvideo", "-").Output()
		if err != nil || len(out) < 3 {
			t.Fatalf("pixel at %s: %v", at, err)
		}
		return int(out[0]), int(out[1]), int(out[2])
	}
	isRed := func(r, g, b int) bool { return r > 180 && g < 70 && b < 70 }
	isBlack := func(r, g, b int) bool { return r < 25 && g < 25 && b < 25 }
	// the square video fitted: red in the middle, black bars at the sides
	if r, g, b := px("3.0", 320, 180); !isRed(r, g, b) {
		t.Fatalf("middle of the square video: %d %d %d", r, g, b)
	}
	if r, g, b := px("3.0", 40, 180); !isBlack(r, g, b) {
		t.Fatalf("side bar: %d %d %d", r, g, b)
	}
	// the turned, smaller piece: black corners, picture in the middle
	if r, g, b := px("4.2", 20, 20); !isBlack(r, g, b) {
		t.Fatalf("corner of the turned piece: %d %d %d", r, g, b)
	}
	if r, g, b := px("4.2", 320, 180); isBlack(r, g, b) {
		t.Fatal("turned piece: nothing in the middle")
	}
	// filling the frame: red right to the side
	if r, g, b := px("4.95", 10, 180); !isRed(r, g, b) {
		t.Fatalf("filled square at the side: %d %d %d", r, g, b)
	}
	// its sound plays (on the first track) while it is on screen
	l := run(t, "-hide_banner", "-ss", "2.4", "-t", "0.8", "-i", o.Out, "-af", "volumedetect", "-vn", "-f", "null", "-")
	if m := regexp.MustCompile(`max_volume: (-?[\d.]+) dB`).FindStringSubmatch(l); m == nil {
		t.Fatal("no sound under the other video")
	} else if v, _ := strconv.ParseFloat(m[1], 64); v < -30 {
		t.Fatalf("other video too quiet: %.1f", v)
	}
}
