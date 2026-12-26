package studio

import (
	"bufio"
	"context"
	"encoding/json"
	"image/color"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func testRunner(t *testing.T) Runner {
	return func(ctx context.Context, args []string, progress func(float64, int)) error {
		c := exec.CommandContext(ctx, "ffmpeg", args...)
		var e strings.Builder
		c.Stderr = &e
		out, _ := c.StdoutPipe()
		if err := c.Start(); err != nil {
			return err
		}
		sc, fr := bufio.NewScanner(out), 0
		for sc.Scan() {
			if v, ok := strings.CutPrefix(sc.Text(), "frame="); ok {
				fr, _ = strconv.Atoi(strings.TrimSpace(v))
			}
			if v, ok := strings.CutPrefix(sc.Text(), "out_time_us="); ok && progress != nil {
				us, _ := strconv.ParseFloat(v, 64)
				progress(us/1e6, fr)
			}
		}
		err := c.Wait()
		if err != nil {
			t.Logf("%v\n%s", args, e.String())
		}
		return err
	}
}

// frameSums is every frame of a video: when it shows and a sum of its picture.
func frameSums(t *testing.T, f string, only ...string) (at []float64, sum []string) {
	out, err := exec.Command("ffmpeg", append(append([]string{"-v", "error", "-i", f, "-map", "0:v"}, only...), "-f", "framecrc", "-fps_mode", "passthrough", "-")...).Output()
	if err != nil {
		t.Fatal(err)
	}
	tb := 0.0
	for _, l := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(l, "#tb 0: "); ok {
			a, b, _ := strings.Cut(strings.TrimSpace(v), "/")
			x, _ := strconv.ParseFloat(a, 64)
			y, _ := strconv.ParseFloat(b, 64)
			tb = x / y
			continue
		}
		p := strings.Split(l, ",")
		if len(p) < 6 || l[0] == '#' {
			continue
		}
		pts, _ := strconv.ParseFloat(strings.TrimSpace(p[2]), 64)
		at, sum = append(at, pts*tb), append(sum, strings.TrimSpace(p[5]))
	}
	return at, sum
}

func starts(t *testing.T, files ...string) map[string]float64 {
	m := map[string]float64{}
	for _, f := range files {
		out, err := exec.Command("ffmpeg", StartArgs(f)...).Output()
		if err != nil || !ParseStarts(f, string(out), m) {
			t.Fatalf("starts of %s: %v %s", f, err, out)
		}
	}
	return m
}

// A video saved in parts has the very same frames, at the same times, as one
// saved as one, whatever is on it; so has one read only where it is used.
func TestPartsSameFrames(t *testing.T) {
	ffmpegOK(t)
	if out, _ := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color", "-frames:v", "1", "-c:v", "libx264", "-qp", "0", "-f", "null", "-").CombinedOutput(); len(out) > 0 {
		t.Skip("no lossless encoder to compare with")
	}
	dir := t.TempDir()
	clip := filepath.Join(dir, "long.mp4")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=s=320x180:r=30:d=70", "-f", "lavfi", "-i", "aevalsrc='0.4*sin(2*PI*(200+10*t)*t)':d=70",
		"-map", "0", "-map", "1", "-c:v", "libx264", "-preset", "ultrafast", "-bf", "2", "-g", "60", "-c:a", "aac", "-ar", "48000", "-ac", "2", clip)
	red, blue, cream := filepath.Join(dir, "r.png"), filepath.Join(dir, "b.png"), filepath.Join(dir, "c.png")
	pngFile(t, red, 80, 40, color.RGBA{255, 0, 0, 255})
	pngFile(t, blue, 320, 30, color.RGBA{0, 0, 255, 255}) // caption pictures are all one size
	pngFile(t, cream, 320, 30, color.RGBA{250, 240, 200, 255})
	seg := func(id string, in, out float64) Segment { return Segment{ID: id, In: in, Out: out, Speed: 1} }
	base := func(s ...Segment) *Project {
		p := New(Info{File: clip, Duration: 70, Width: 320, Height: 180, FPS: 30, Tracks: []string{"Mix"}, Kinds: []string{"mix"}})
		p.Segments = s
		return p
	}
	fast := seg("s", 30, 40)
	fast.Speed = 2
	faded := seg("f", 41.517, 60)
	faded.FadeIn, faded.FadeOut = 1, 1.5
	joined := seg("j", 20.3, 38.7)
	joined.Trans = &Transition{Type: "fade", Dur: 0.8}
	gap := seg("g", 5.05, 25)
	gap.Gap = 2.5
	cases := map[string]*Project{
		"plain":    base(seg("a", 0, 60)),
		"dead":     base(seg("a", 1.013, 9.4), seg("b", 10.2, 21.77), seg("c", 22.5, 40), seg("d", 41, 44), seg("e", 45.1, 66)),
		"order":    base(seg("a", 50.2, 68), seg("b", 3, 20), seg("c", 50.2, 60)),
		"speed":    base(seg("a", 8, 28), fast, faded),
		"join":     base(seg("a", 2, 19), joined, gap),
		"overlays": base(seg("a", 6.2, 30), seg("b", 33, 60)),
		"zoom":     base(seg("a", 12, 60)),
	}
	ov := cases["overlays"]
	ov.Overlays = []Overlay{{ID: "logo", Kind: "image", Start: 0, End: 50, X: 0.5, Y: 0.5, W: 0.25, In: "fade", Out: "slide-up"},
		{ID: "txt", Kind: "text", Start: 14, End: 22, X: 0.3, Y: 0.2, W: 0.25, In: "slide-left", Out: "fade"},
		{ID: "cv", Kind: "cover", Start: 0, End: 51, X: 0.8, Y: 0.8, W: 0.3, H: 0.3, Style: map[string]any{"mode": "blur", "amt": 40.0}}}
	ov.Captions = Captions{On: true, Lines: []Caption{{From: 5, To: 20, Text: "x"}, {From: 30, To: 45, Text: "y"}}}
	ov.Fade = EdgeFade{In: 1, Out: 2}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			d := t.TempDir()
			o := testOpts(d, 320, 180)
			o.VideoArgs = func(enc, q string, fps, h int, noB bool) []string {
				return []string{"-c:v", enc, "-preset", "ultrafast", "-qp", "0", "-bf", "2", "-g", "60"}
			}
			o.GraphFlag = graphFlag()
			var zoom []ZoomPart
			if name == "zoom" {
				zoom = []ZoomPart{{From: 15, To: 40, Keys: []ZoomKey{{T: 15, X0: 0, Y0: 0, X1: 320, Y1: 180}, {T: 16, X0: 80, Y0: 40, X1: 240, Y1: 130}, {T: 39, X0: 100, Y0: 40, X1: 260, Y1: 130}, {T: 40, X0: 0, Y0: 0, X1: 320, Y1: 180}}}}
			}
			if name == "overlays" {
				add := func(id string, f []string, du []float64) {
					l := filepath.Join(d, id+".txt")
					if err := ConcatList(l, f, du); err != nil {
						t.Fatal(err)
					}
					o.Overlays = append(o.Overlays, OverlayMedia{ID: id, List: l, Files: f, Durs: du})
				}
				add("logo", []string{red}, []float64{50})
				add("txt", []string{red}, []float64{8})
				o.CapFiles, o.CapDurs = []string{blue, cream, blue}, []float64{20, 10, 21}
				o.CaptionList, o.CaptionY = filepath.Join(d, "cap.txt"), 140
				if err := ConcatList(o.CaptionList, o.CapFiles, o.CapDurs); err != nil {
					t.Fatal(err)
				}
			}
			// where pieces fade into each other FFmpeg works in 4:4:4 and back, for
			// all of that save; parts without a fade keep the colours as they are
			var only []string
			if name == "join" {
				only = []string{"-vf", "extractplanes=y"}
			}
			clone := func() *Project {
				var q Project
				b, _ := json.Marshal(p)
				_ = json.Unmarshal(b, &q)
				return &q
			}
			save := func(o ExportOpts) (string, []float64, []string) {
				args, err := BuildExport(clone(), o, zoom)
				if err != nil {
					t.Fatal(err)
				}
				run(t, args...)
				a, s := frameSums(t, o.Out, only...)
				return o.Out, a, s
			}
			one, at, sum := save(o)
			same := func(what string, a2 []float64, s2 []string) {
				t.Helper()
				if len(a2) != len(at) {
					for i := range min(len(a2), len(at)) {
						if math.Abs(a2[i]-at[i]) > 0.0011 || s2[i] != sum[i] {
							t.Logf("first difference at frame %d: %v %v", i, a2[i], at[i])
							break
						}
					}
					t.Fatalf("%s: %d frames, one save has %d", what, len(a2), len(at))
				}
				diff := 0
				for i := range at {
					if math.Abs(at[i]-a2[i]) > 0.0011 {
						t.Fatalf("%s: frame %d at %v, not %v", what, i, a2[i], at[i])
					}
					if sum[i] != s2[i] {
						if diff == 0 {
							t.Logf("%s: first different frame %d (%.3f s)", what, i, at[i])
						}
						diff++
					}
				}
				if diff > 1 || (diff == 1 && graphFlag() == "-/filter_complex") { // FFmpeg 6 (not the program's) times one picture a frame late
					t.Errorf("%s: %d of %d frames differ", what, diff, len(at))
				}
			}
			o2 := o
			o2.Starts, o2.Out = starts(t, clip), filepath.Join(d, "seek.mp4")
			_, a2, s2 := save(o2)
			same("read where used", a2, s2)
			o3 := o2
			o3.Out = filepath.Join(d, "parts.mp4")
			tmp := filepath.Join(d, "tmp")
			_ = os.MkdirAll(tmp, 0o755)
			last := 0.0
			res, err := ExportParts(context.Background(), clone(), o3, zoom, 4, 2, tmp, testRunner(t), func(f float64) {
				if f < last-1e-9 {
					t.Errorf("progress went back: %v after %v", f, last)
				}
				last = f
			})
			if err != nil {
				t.Fatal(err)
			}
			a3, s3 := frameSums(t, o3.Out, only...)
			t.Logf("%d parts, %d frames", res.Parts, res.Frames)
			same("parts", a3, s3)
			d1, _ := probe(t, one)
			d3, _ := probe(t, o3.Out)
			if math.Abs(d1-d3) > 0.03 || res.Parts < 3 {
				t.Errorf("%v s in one, %v in %d parts", d1, d3, res.Parts)
			}
			snd := func(f string) string {
				return run(t, "-v", "info", "-i", f, "-map", "0:a", "-af", "astats=measure_perchannel=none", "-f", "null", "-")
			}
			rms := func(s string) string {
				_, s, _ = strings.Cut(s, "RMS level dB:")
				s, _, _ = strings.Cut(s, "\n")
				return strings.TrimSpace(s)
			}
			if a, b := rms(snd(one)), rms(snd(o3.Out)); a == "" || a[:4] != b[:4] {
				t.Errorf("sound %s, not %s", b, a)
			}
		})
	}
}

func TestNextWay(t *testing.T) {
	s := Speeds{}
	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		w := s.NextWay("k", false)
		if w.Card || seen[w.key()] {
			t.Fatalf("%+v again", w)
		}
		seen[w.key()] = true
		s.Note("k", w, float64(100+10*w.N))
	}
	if w := s.NextWay("k", false); w.N != 4 {
		t.Fatalf("fastest is 4, got %+v", w)
	}
	s.Note("k", Way{N: 4}, 0) // it failed: never again
	if w := s.NextWay("k", false); w.N != 3 {
		t.Fatalf("got %+v", w)
	}
	if w := s.NextWay("k", true); !w.Card {
		t.Fatal("the card alone is tried first")
	}
}

// graphFlag is how this FFmpeg reads a graph from a file.
func graphFlag() string {
	out, _ := exec.Command("ffmpeg", "-v", "error", "-filter_complex_script").CombinedOutput()
	if strings.Contains(string(out), "Unrecognized") {
		return "-/filter_complex"
	}
	return "-filter_complex_script"
}

// A picture that comes in with a fade is there afterwards, and goes out with one.
func TestFadedPictureShows(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	img := filepath.Join(dir, "w.png")
	pngFile(t, img, 200, 200, color.RGBA{255, 0, 255, 255})
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30, Tracks: []string{"Mix"}, Kinds: []string{"mix"}})
	p.Overlays = []Overlay{{ID: "o", Kind: "text", Start: 1, End: 7, X: 0.5, Y: 0.5, W: 0.3, In: "fade", Out: "fade"}}
	o := testOpts(dir, 640, 360)
	o.GraphFlag = graphFlag()
	l := filepath.Join(dir, "o.txt")
	if err := ConcatList(l, []string{img}, []float64{6}); err != nil {
		t.Fatal(err)
	}
	o.Overlays = []OverlayMedia{{ID: "o", List: l}}
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	for at, shown := range map[string]bool{"0.5": false, "1.05": false, "1.6": true, "4": true, "6.5": true, "7.2": false} {
		out, err := exec.Command("ffmpeg", "-v", "error", "-ss", at, "-i", o.Out, "-frames:v", "1", "-vf", "crop=4:4:318:178,scale=1:1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
		if err != nil || len(out) != 3 {
			t.Fatal(err, len(out))
		}
		if is := out[0] > 220 && out[1] < 40 && out[2] > 220; is != shown {
			t.Errorf("at %s s: shown %v, want %v (%v)", at, is, shown, out)
		}
	}
}
