package studio

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// These tests run the real FFmpeg when it is installed (Linux test machine).
func ffmpegOK(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
}

func run(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("ffmpeg", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// makeClip records a fake 8-second clip: picture plus mix, game, mic and discord tracks.
func makeClip(t *testing.T, dir string) string {
	f := filepath.Join(dir, "clip.mp4")
	run(t, "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=s=640x360:r=30:d=8",
		"-f", "lavfi", "-i", "sine=f=300:d=8",
		"-f", "lavfi", "-i", "sine=f=440:d=8",
		"-f", "lavfi", "-i", "aevalsrc='0.5*sin(2*PI*880*t)*between(mod(t,4),0,1.5)':d=8",
		"-f", "lavfi", "-i", "sine=f=660:d=8",
		"-map", "0", "-map", "1", "-map", "2", "-map", "3", "-map", "4",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "30", "-c:a", "aac", "-ac", "2", "-ar", "48000", f)
	return f
}

func probe(t *testing.T, f string) (dur float64, streams string) {
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration:stream=codec_type,width,height",
		"-of", "compact", f).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe: %v %s", err, out)
	}
	for _, l := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(l, "format|") {
			dur, _ = strconv.ParseFloat(strings.TrimPrefix(l, "format|duration="), 64)
		}
	}
	return dur, string(out)
}

func pngFile(t *testing.T, path string, w, h int, c color.RGBA) {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := h / 4; y < h*3/4; y++ {
		for x := w / 4; x < w*3/4; x++ {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testOpts(dir string, w, h int) ExportOpts {
	return ExportOpts{OW: w, OH: h, FPS: 30, Encoder: "libx264", Quality: "balanced",
		GraphFile: filepath.Join(dir, "graph.txt"), GraphFlag: "-filter_complex_script", Out: filepath.Join(dir, "out.mp4"),
		VideoArgs: func(enc, q string, fps, h int, noB bool) []string {
			return []string{"-c:v", enc, "-preset", "ultrafast"}
		}}
}

func TestProjectTiming(t *testing.T) {
	p := New(Info{File: "x.mp4", Duration: 10, Width: 1920, Height: 1080, FPS: 60,
		Tracks: []string{"Mix", "Game", "Mic", "Discord"}, Kinds: []string{"mix", "allbut", "input", "app"}})
	if len(p.Tracks) != 3 || p.Tracks[1].Kind != "mic" || p.Tracks[1].Stream != 2 || p.MicTrack() != 1 {
		t.Fatalf("tracks: %+v", p.Tracks)
	}
	p.Segments = []Segment{{ID: "a", In: 0, Out: 4, Speed: 1}, {ID: "b", In: 6, Out: 10, Speed: 2, Trans: &Transition{Type: "fade", Dur: 0.5}}}
	p.Normalize()
	if d := p.OutDuration(); math.Abs(d-5.5) > 1e-9 { // 4 + 2 - 0.5
		t.Fatalf("out duration %v", d)
	}
	if o, ok := p.ToOutput(8); !ok || math.Abs(o-4.5) > 1e-9 { // 3.5 + (8-6)/2
		t.Fatalf("to output %v %v", o, ok)
	}
	if _, ok := p.ToOutput(5); ok {
		t.Fatal("5 s was cut")
	}
	if p.OnlyCuts() {
		t.Fatal("speed and a transition are more than cuts")
	}
	n := p.CutOut([]Range{{From: 1, To: 2}})
	if n != 1 || len(p.Segments) != 3 || p.Segments[1].In != 2 {
		t.Fatalf("cut out: %d %+v", n, p.Segments)
	}
	caps := p.CaptionsToOutput([]Caption{{From: 0.2, To: 0.9, Text: "a"}, {From: 1.2, To: 1.8, Text: "cut"}, {From: 7, To: 8, Text: "b"}})
	if len(caps) != 2 || caps[1].Text != "b" {
		t.Fatalf("captions: %+v", caps)
	}
	path := filepath.Join(t.TempDir(), "d.json")
	if err := p.Save(path); err != nil {
		t.Fatal(err)
	}
	if q, err := Load(path, Info{File: "x.mp4", Duration: 10}); err != nil || len(q.Segments) != 3 {
		t.Fatalf("load: %v", err)
	}
	if _, err := Load(path, Info{File: "x.mp4", Duration: 30}); err == nil {
		t.Fatal("a draft of another length must not load")
	}
}

func TestExportFull(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30,
		Tracks: []string{"Mix", "Game", "Mic", "Discord"}, Kinds: []string{"mix", "allbut", "input", "app"}})
	p.Segments = []Segment{
		{ID: "a", In: 0, Out: 2.5, Speed: 1},
		{ID: "b", In: 3, Out: 5, Speed: 2, Mute: []int{2}},
		{ID: "c", In: 5, Out: 8, Speed: 1, Trans: &Transition{Type: "whip", Dur: 0.5}},
	}
	p.Tracks[0].Volume = 150
	// overlays: a picture with pop frames, and a slide
	f1, f2 := filepath.Join(dir, "o1.png"), filepath.Join(dir, "o2.png")
	pngFile(t, f1, 120, 60, color.RGBA{255, 255, 0, 255})
	pngFile(t, f2, 120, 60, color.RGBA{0, 255, 255, 255})
	l1, l2 := filepath.Join(dir, "o1.txt"), filepath.Join(dir, "o2.txt")
	if err := ConcatList(l1, []string{f1, f1}, []float64{0.1, 2}); err != nil {
		t.Fatal(err)
	}
	_ = ConcatList(l2, []string{f2}, []float64{3})
	p.Overlays = []Overlay{
		{ID: "o1", Kind: "text", Start: 0.5, End: 2.6, X: 0.5, Y: 0.3, W: 0.2, In: "pop", Out: "fade"},
		{ID: "o2", Kind: "sticker", Start: 1, End: 4, X: 0.7, Y: 0.7, W: 0.2, In: "slide-left", Out: "slide-down"},
	}
	// captions
	c1 := filepath.Join(dir, "c1.png")
	blank := filepath.Join(dir, "blank.png")
	pngFile(t, c1, 640, 80, color.RGBA{255, 255, 255, 255})
	img := image.NewRGBA(image.Rect(0, 0, 640, 80))
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	_ = os.WriteFile(blank, b.Bytes(), 0o644)
	capList := filepath.Join(dir, "cap.txt")
	_ = ConcatList(capList, []string{blank, c1, blank}, []float64{1, 1.5, 3})
	p.Captions = Captions{On: true, Track: 1, Lines: []Caption{{From: 1, To: 2.5, Text: "hi"}}}
	// music (ducked under the mic) and a sound effect
	music := filepath.Join(dir, "music.wav")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "sine=f=200:d=20", music)
	sfx := filepath.Join(dir, "sfx.wav")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "anoisesrc=d=0.4", sfx)
	p.Audio = []AudioClip{
		{ID: "m", Kind: "music", File: music, Start: 0, In: 2, Len: 10, Volume: 60, FadeIn: 0.5, FadeOut: 1},
		{ID: "s", Kind: "sfx", File: sfx, Start: 2.4, Len: 0.4, Volume: 100},
	}
	p.Duck = 60
	// zoom in the middle of the first piece, following a moving mouse
	tr := &Trail{W: 640, H: 360}
	for i := 0; i < 80; i++ {
		tr.T = append(tr.T, float32(i)*0.1)
		tr.X = append(tr.X, int16(100+i*5))
		tr.Y = append(tr.Y, 200)
	}
	p.Zoom = Zoom{Level: 2, Regions: []Range{{From: 0.5, To: 2.2}}}
	zoom := ZoomPath(tr, p.Zoom.Regions, p.Zoom.Level, 640, 360, 8)
	if len(zoom) != 1 || len(zoom[0].Keys) < 6 {
		t.Fatalf("zoom path: %+v", zoom)
	}
	o := testOpts(dir, 640, 360)
	o.Overlays = []OverlayMedia{{ID: "o1", List: l1, W: 120, H: 60}, {ID: "o2", List: l2, W: 120, H: 60}}
	o.CaptionList, o.CaptionY = capList, 270
	args, err := BuildExport(p, o, zoom)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	dur, streams := probe(t, o.Out)
	want := p.OutDuration() // 2.5 + 1 + 3 - 0.5 = 6
	if math.Abs(dur-want) > 0.15 {
		g, _ := os.ReadFile(o.GraphFile)
		t.Fatalf("duration %.3f, want %.3f\n%s\n%s", dur, want, streams, g)
	}
	if strings.Count(streams, "codec_type=audio") != 1 || !strings.Contains(streams, "width=640") {
		t.Fatalf("streams: %s", streams)
	}

	// 9:16 with the camera on top, resized for TikTok
	p.Vertical = Vertical{On: true, Layout: "split", Cam: &Rect{X: 0, Y: 0, W: 160, H: 90}}
	for _, lay := range []string{"split", "crop", "blur"} {
		p.Vertical.Layout = lay
		o2 := testOpts(dir, 360, 640)
		o2.Out = filepath.Join(dir, "v_"+lay+".mp4")
		args, err := BuildExport(p, o2, nil)
		if err != nil {
			t.Fatal(err)
		}
		run(t, args...)
		if _, st := probe(t, o2.Out); !strings.Contains(st, "width=360|height=640") {
			t.Fatalf("%s: %s", lay, st)
		}
	}

	// fitting a size (Discord)
	p.Vertical.On = false
	o3 := testOpts(dir, 640, 360)
	o3.TargetMB = 1
	o3.Out = filepath.Join(dir, "small.mp4")
	args, _ = BuildExport(p, o3, nil)
	run(t, args...)
	if st, _ := os.Stat(o3.Out); st.Size() > 1<<20 {
		t.Fatalf("too big: %d", st.Size())
	}
}

func TestSilenceDetect(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	log := run(t, "-hide_banner", "-nostats", "-i", clip, "-map", "0:a:2", "-af", "silencedetect=noise=-35dB:d=0.8", "-f", "null", "-")
	q := ParseDetect(log, 8, false)
	if len(q) != 2 || math.Abs(q[0].From-1.5) > 0.1 || math.Abs(q[0].To-4) > 0.1 {
		t.Fatalf("quiet: %+v", q)
	}
	cuts := DeadTime(q, nil, false, 1, 0.2, 8)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30, Tracks: []string{"A"}})
	p.CutOut(cuts)
	if len(p.Segments) != 2 || p.OutDuration() > 4 {
		b, _ := json.Marshal(p.Segments)
		t.Fatalf("segments: %s", b)
	}
	srt := "1\n00:00:01,000 --> 00:00:02,500\nhello there\n\n2\n00:00:05,200 --> 00:00:06,000\nسلام\n"
	if c := ParseSRT(srt); len(c) != 2 || c[1].Text != "سلام" || math.Abs(c[0].To-2.5) > 1e-9 {
		t.Fatalf("srt: %+v", c)
	}
}

func TestProbe(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	tagged := filepath.Join(dir, "tagged.mp4")
	run(t, "-v", "error", "-y", "-i", clip, "-map", "0", "-c", "copy", "-metadata:s:a:0", "title=Mix", "-metadata:s:a:0", "handler_name=Mix",
		"-metadata:s:a:2", "title=Mic", "-metadata:s:a:2", "handler_name=Mic", tagged)
	out, _ := exec.Command("ffmpeg", "-hide_banner", "-i", tagged).CombinedOutput()
	p := ParseProbe(string(out))
	if math.Abs(p.Duration-8) > 0.1 || p.Width != 640 || p.Height != 360 || p.FPS != 30 || p.VCodec != "h264" {
		t.Fatalf("probe: %+v", p)
	}
	if len(p.Audio) != 4 || p.Audio[0] != "Mix" || p.Audio[2] != "Mic" {
		t.Fatalf("audio: %q\n%s", p.Audio, out)
	}
}
