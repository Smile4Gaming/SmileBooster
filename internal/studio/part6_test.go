package studio

import (
	"encoding/base64"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var x264 = []string{"-c:v", "libx264", "-preset", "ultrafast", "-crf", "12", "-bf", "0"}

func pixel(t *testing.T, f, at string, x, y int) [3]int {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-ss", at, "-i", f, "-frames:v", "1",
		"-vf", "scale=in_color_matrix=bt709,format=rgb24,crop=1:1:"+strconv.Itoa(x)+":"+strconv.Itoa(y), "-f", "rawvideo", "-").Output()
	if err != nil || len(out) < 3 {
		t.Fatalf("pixel at %s: %v", at, err)
	}
	return [3]int{int(out[0]), int(out[1]), int(out[2])}
}

func near(a, b [3]int, d int) bool {
	for i := range a {
		if a[i]-b[i] > d || b[i]-a[i] > d {
			return false
		}
	}
	return true
}

func frames(t *testing.T, f string) int {
	out, _ := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-count_frames", "-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", f).Output()
	n, _ := strconv.Atoi(strings.Trim(strings.TrimSpace(string(out)), ","))
	return n
}

func TestReverse(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	tmp := filepath.Join(dir, "parts")
	_ = os.Mkdir(tmp, 0o755)
	out := filepath.Join(dir, "rev.mp4")
	parts, last := 0, 0.0
	j := ReverseJob{Src: clip, Dst: out, Tmp: tmp, In: 1, Out: 7, FPS: 30, W: 640, H: 360, Audio: 4, Enc: x264}
	if err := j.Run(func(a []string) error { parts++; run(t, a...); return nil }, func(f float64) { last = f }); err != nil {
		t.Fatal(err)
	}
	if parts < 3 || last != 1 {
		t.Fatalf("parts %d, progress %v", parts, last)
	}
	if n := frames(t, out); n != 180 {
		t.Fatalf("frames %d", n)
	}
	d, streams := probe(t, out)
	if d < 5.95 || d > 6.1 || strings.Count(streams, "codec_type=audio") != 4 {
		t.Fatalf("%v %s", d, streams)
	}
	// every frame is the clip's own, last one first
	log := run(t, "-hide_banner", "-i", out, "-i", clip, "-lavfi",
		"[1:v]trim=start_frame=30:end_frame=210,setpts=PTS-STARTPTS,reverse[b];[0:v]setpts=PTS-STARTPTS[a];[a][b]psnr", "-f", "null", "-")
	m := regexp.MustCompile(`min:([\d.]+|inf)`).FindStringSubmatch(log)
	if m == nil {
		t.Fatal(log)
	}
	if v, _ := strconv.ParseFloat(m[1], 64); m[1] != "inf" && v < 32 {
		t.Fatalf("frames out of order: min psnr %s", m[1])
	}
}

func TestFreeze(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	out := filepath.Join(dir, "still.mp4")
	run(t, FreezeArgs(clip, out, 3, x264)...)
	if d, _ := probe(t, out); d < 29.8 || d > 30.2 {
		t.Fatalf("length %v", d)
	}
	for _, p := range [][2]int{{100, 100}, {320, 200}, {500, 300}} {
		a, b, c := pixel(t, clip, "3", p[0], p[1]), pixel(t, out, "0", p[0], p[1]), pixel(t, out, "25", p[0], p[1])
		if !near(a, b, 12) || !near(b, c, 4) {
			t.Fatalf("%v %v %v", a, b, c)
		}
	}
}

// table makes a colour table from a function on 0..1 colours.
func table(f func(r, g, b float64) (float64, float64, float64)) []byte {
	var out []byte
	for b := 0; b < LutSize; b++ {
		for g := 0; g < LutSize; g++ {
			for r := 0; r < LutSize; r++ {
				x, y, z := f(float64(r)/32, float64(g)/32, float64(b)/32)
				out = append(out, byte(x*255+.5), byte(y*255+.5), byte(z*255+.5))
			}
		}
	}
	return out
}

func TestCube(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a.cube")
	tb := table(func(r, g, b float64) (float64, float64, float64) { return b, g * g, 1 - r })
	if err := WriteCube(f, base64.StdEncoding.EncodeToString(tb)); err != nil {
		t.Fatal(err)
	}
	got, err := ReadCube(f)
	if err != nil {
		t.Fatal(err)
	}
	for i := range tb {
		if d := int(tb[i]) - int(got[i]); d > 1 || d < -1 {
			t.Fatalf("byte %d: %d %d", i, tb[i], got[i])
		}
	}
	// a small one, a 1D one, and things that are not LUTs
	small := "TITLE \"x\"\n# note\nLUT_3D_SIZE 2\n0 0 0\n1 0 0\n0 1 0\n1 1 0\n0 0 1\n1 0 1\n0 1 1\n1 1 1\n"
	_ = os.WriteFile(f, []byte(small), 0o644)
	got, err = ReadCube(f)
	if err != nil || got[3*16] != 128 || got[3*16+1] != 0 {
		t.Fatalf("%v", err)
	}
	_ = os.WriteFile(f, []byte("LUT_1D_SIZE 2\n1 1 1\n0 0 0\n"), 0o644)
	if got, err = ReadCube(f); err != nil || got[0] != 255 || got[len(got)-1] != 0 {
		t.Fatalf("1D: %v", err)
	}
	for _, bad := range []string{"", "hello", "LUT_3D_SIZE 2\n0 0 0\n", "LUT_3D_SIZE 9999\n"} {
		_ = os.WriteFile(f, []byte(bad), 0o644)
		if _, err := ReadCube(f); err == nil {
			t.Fatalf("took %q", bad)
		}
	}
	if WriteCube(f, "AAAA") == nil {
		t.Fatal("short table")
	}
	if (&Color{Amount: 50}).normalize() != nil || (&Color{Look: "bw", Amount: 50}).normalize() == nil {
		t.Fatal("normalize")
	}
}

// colours on a piece, and a round-cornered video over the video with a border,
// turned, with its own colours and sound
func TestExportColorAndPip(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	red := filepath.Join(dir, "red.mp4")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=red:s=400x200:r=30:d=5", "-f", "lavfi", "-i", "sine=f=1500:d=5",
		"-vf", "scale=out_color_matrix=bt709", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", red)
	swap := filepath.Join(dir, "swap.cube") // red <-> blue
	_ = WriteCube(swap, base64.StdEncoding.EncodeToString(table(func(r, g, b float64) (float64, float64, float64) { return b, g, r })))
	same := filepath.Join(dir, "same.cube")
	_ = WriteCube(same, base64.StdEncoding.EncodeToString(table(func(r, g, b float64) (float64, float64, float64) { return r, g, b })))
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30,
		Tracks: []string{"Mix", "Game", "Mic", "Discord"}, Kinds: []string{"mix", "allbut", "input", "app"}})
	p.Media = []MediaItem{{ID: "m", Kind: "video", File: red, Len: 5, W: 400, H: 200, FPS: 30, Audio: 1}}
	p.Segments = []Segment{{ID: "a", In: 0, Out: 2, Speed: 1, Color: &Color{Look: "bw", Amount: 100}}, {ID: "b", In: 2, Out: 4, Speed: 1, Color: &Color{Sat: 1}}, {ID: "c", In: 4, Out: 6, Speed: 1}}
	p.Overlays = []Overlay{
		{ID: "v", Kind: "video", Src: red, Start: 1, End: 5, X: 0.25, Y: 0.5, W: 0.3125, From: 0.5, Vol: 100, In: "none", Out: "none"},
		{ID: "w", Kind: "video", Src: red, Start: 1, End: 9, X: 0.75, Y: 0.5, W: 0.3125, Rot: 90, From: 0.5, In: "fade", Out: "pop"},
		{ID: "x", Kind: "video", Src: "gone.mp4", Start: 1, End: 4, W: 0.3},
	}
	p.Normalize()
	if p.OnlyCuts() || len(p.Overlays) != 2 || p.Overlays[1].End != 5.5 {
		t.Fatalf("%+v", p.Overlays)
	}
	mask := filepath.Join(dir, "mask.png") // shows only the middle
	pngFile(t, mask, 200, 100, color.RGBA{255, 255, 255, 255})
	frame := filepath.Join(dir, "frame.png")
	pngFile(t, frame, 200, 100, color.RGBA{0, 255, 0, 255})
	o := testOpts(dir, 640, 360)
	o.Luts = map[string]string{"a": swap, "b": same, "w": swap}
	o.Overlays = []OverlayMedia{{ID: "v", Mask: mask}, {ID: "w"}}
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	if d, _ := probe(t, o.Out); d < 5.9 || d > 6.15 {
		t.Fatalf("length %v", d)
	}
	raw := pixel(t, clip, "0.5", 30, 180)
	if got := pixel(t, o.Out, "0.5", 30, 180); !near(got, [3]int{raw[2], raw[1], raw[0]}, 14) {
		t.Fatalf("swapped colours: %v from %v", got, raw)
	}
	for _, at := range []string{"2.5", "4.5"} { // the same table, and none: the clip's own colours
		if a, b := pixel(t, clip, at, 30, 20), pixel(t, o.Out, at, 30, 20); !near(a, b, 10) {
			t.Fatalf("at %s: %v became %v", at, a, b)
		}
	}
	isRed, isBlue := func(c [3]int) bool { return c[0] > 200 && c[1] < 60 && c[2] < 60 }, func(c [3]int) bool { return c[2] > 200 && c[0] < 60 }
	if c := pixel(t, o.Out, "3", 160, 180); !isRed(c) {
		t.Fatalf("pip middle %v", c)
	}
	if c := pixel(t, o.Out, "3", 252, 136); isRed(c) { // cut away by the shape
		t.Fatalf("pip corner %v", c)
	}
	if c := pixel(t, o.Out, "3", 480, 180); !isBlue(c) {
		t.Fatalf("pip colours %v", c)
	}
	if c := pixel(t, o.Out, "3", 480, 100); !isBlue(c) { // 200x100 turned upright reaches 80 px up
		t.Fatalf("pip turned %v", c)
	}
	if c := pixel(t, o.Out, "0.5", 480, 180); isBlue(c) {
		t.Fatalf("pip before its time %v", c)
	}
	vol := func(from string) float64 { // only the overlay's 1500 Hz
		log := run(t, "-hide_banner", "-ss", from, "-t", "0.6", "-i", o.Out, "-af", "bandpass=f=1500:w=60,bandpass=f=1500:w=60,volumedetect", "-f", "null", "-")
		v, _ := strconv.ParseFloat(regexp.MustCompile(`mean_volume: (-?[\d.]+)`).FindStringSubmatch(log)[1], 64)
		return v
	}
	if a, b := vol("0.2"), vol("2.5"); b < a+10 {
		t.Fatalf("pip sound: %v before, %v during", a, b)
	}
	// with a border, moving, as a circle, from a turned-around state of the same project
	p.Overlays[0].Keys = []Key{{At: 0, X: 0.25, Y: 0.5, Scale: 1}, {At: 2, X: 0.5, Y: 0.5, Scale: 0.5, Rot: 180}}
	p.Overlays[0].Style = map[string]any{"shape": "circle"}
	o.Overlays[0].Frame = frame
	if args, err = BuildExport(p, o, nil); err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	if c := pixel(t, o.Out, "4", 320, 180); c[1] < 180 || c[0] > 90 {
		t.Fatalf("border picture, moved: %v", c)
	}
}

// videos on tracks above the main one: higher covers lower, faster playback,
// fades, a hidden track, and one that plays on after the main track
func TestExportVideoTracks(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	mk := func(name, c string) string {
		f := filepath.Join(dir, name+".mp4")
		run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "color=c="+c+":s=320x180:r=30:d=4", "-f", "lavfi", "-i", "sine=f=1500:d=4",
			"-vf", "scale=out_color_matrix=bt709", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", f)
		return f
	}
	red, blue := mk("red", "red"), mk("blue", "blue")
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30,
		Tracks: []string{"Mix", "Game", "Mic", "Discord"}, Kinds: []string{"mix", "allbut", "input", "app"}})
	p.Media = []MediaItem{{ID: "r", Kind: "video", File: red, Len: 4, W: 320, H: 180, FPS: 30, Audio: 1}, {ID: "b", Kind: "video", File: blue, Len: 4, W: 320, H: 180, FPS: 30, Audio: 1}}
	p.Segments = []Segment{{ID: "a", In: 0, Out: 4, Speed: 1}}
	p.VTracks = []VTrack{{}, {}, {Hide: true}}
	full := func(id, src string, vt int, a, b, speed float64) Overlay {
		return Overlay{ID: id, Kind: "video", Src: src, VT: vt, Start: a, End: b, Speed: speed, X: 0.5, Y: 0.5, W: 1, Vol: 100, In: "none", Out: "none", Style: map[string]any{"shape": "rect"}}
	}
	p.Overlays = []Overlay{full("hid", red, 3, 0, 1, 1), full("top", blue, 2, 2, 3.5, 2), full("low", red, 1, 1, 9, 1), full("tail", red, 9, 5, 6, 1)}
	p.Overlays[2].FadeIn = 1
	p.Normalize()
	if p.Overlays[0].ID != "low" || p.Overlays[0].End != 5 || p.Overlays[1].ID != "top" || p.OutDuration() != 6 {
		t.Fatalf("%v %+v", p.OutDuration(), p.Overlays)
	}
	o := testOpts(dir, 640, 360)
	for _, v := range p.Overlays {
		o.Overlays = append(o.Overlays, OverlayMedia{ID: v.ID})
	}
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	if d, _ := probe(t, o.Out); d < 5.9 || d > 6.15 {
		t.Fatalf("length %v", d)
	}
	px := func(at string) [3]int { return pixel(t, o.Out, at, 400, 60) }
	if a, b := pixel(t, clip, "0.5", 400, 60), px("0.5"); !near(a, b, 12) {
		t.Fatalf("hidden track shows: %v %v", a, b)
	}
	if c := px("2.8"); c[2] < 200 || c[0] > 60 {
		t.Fatalf("the higher track is on top: %v", c)
	}
	for _, at := range []string{"3.8", "4.5"} {
		if c := px(at); c[0] < 200 || c[2] > 60 {
			t.Fatalf("lower track at %s: %v", at, c)
		}
	}
}
