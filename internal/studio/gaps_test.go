package studio

import (
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestPieceOrderAndGaps(t *testing.T) {
	p := New(Info{File: "x.mp4", Duration: 10, Width: 640, Height: 360, FPS: 30, Tracks: []string{"Mix"}, Kinds: []string{"mix"}})
	// played in this order: the later part of the source first, then a gap, then the start
	p.Segments = []Segment{
		{ID: "b", In: 4, Out: 6, Speed: 1},
		{ID: "a", In: 0, Out: 2, Speed: 1, Gap: 1.5, Trans: &Transition{Type: "fade", Dur: 0.5}},
		{ID: "c", In: 1.5, Out: 3, Speed: 1}, // overlaps "a" in the source: starts where "a" ends
	}
	p.Normalize()
	if p.Segments[0].ID != "b" || p.Segments[1].ID != "a" {
		t.Fatalf("order changed: %v", p.Segments)
	}
	if p.Segments[1].Trans != nil {
		t.Fatal("a gap keeps no transition")
	}
	if p.Segments[2].In != 2 {
		t.Fatalf("source overlap: in %.2f", p.Segments[2].In)
	}
	st := p.Starts()
	if st[0] != 0 || st[1] != 3.5 || st[2] != 5.5 || p.OutDuration() != 6.5 {
		t.Fatalf("starts %v, length %.2f", st, p.OutDuration())
	}
	if o, ok := p.ToOutput(1); !ok || o != 4.5 {
		t.Fatalf("to output %.2f %v", o, ok)
	}
	if p.OnlyCuts() {
		t.Fatal("gaps can't be saved without making the picture")
	}
	// cutting out the middle of the piece after the gap: the first part keeps the gap
	p.CutOut([]Range{{From: 0.8, To: 1.2}})
	if p.Segments[1].Gap != 1.5 || p.Segments[2].Gap != 0 || p.Segments[2].In != 1.2 {
		t.Fatalf("after cut: %+v", p.Segments)
	}
	// cutting out the start of it: the rest keeps the gap
	p.CutOut([]Range{{From: 0, To: 0.8}})
	if len(p.Segments) != 3 || p.Segments[1].Gap != 1.5 || p.Segments[1].In != 1.2 {
		t.Fatalf("after cutting the start: %+v", p.Segments)
	}
}

func TestExportWithGaps(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30,
		Tracks: []string{"Mix", "Game", "Mic", "Discord"}, Kinds: []string{"mix", "allbut", "input", "app"}})
	p.Segments = []Segment{
		{ID: "b", In: 5, Out: 7, Speed: 1},
		{ID: "a", In: 0, Out: 2, Speed: 1, Gap: 1.5},
		{ID: "c", In: 3, Out: 4, Speed: 1, Trans: &Transition{Type: "fade", Dur: 0.4}},
	}
	o := testOpts(dir, 640, 360)
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	want := p.OutDuration() // 2 + 1.5 + 2 + 1 - 0.4 = 6.1
	if d, _ := probe(t, o.Out); math.Abs(d-want) > 0.15 || math.Abs(want-6.1) > 1e-9 {
		t.Fatalf("length %.3f want %.3f", d, want)
	}
	// the gap (2 s to 3.5 s) is black
	log := run(t, "-hide_banner", "-i", o.Out, "-vf", "blackdetect=d=1:pix_th=0.05", "-an", "-f", "null", "-")
	m := regexp.MustCompile(`black_start:([\d.]+) black_end:([\d.]+)`).FindStringSubmatch(log)
	if m == nil {
		t.Fatalf("no black part:\n%s", log)
	}
	a, _ := strconv.ParseFloat(m[1], 64)
	b, _ := strconv.ParseFloat(m[2], 64)
	if math.Abs(a-2) > 0.1 || math.Abs(b-3.5) > 0.1 {
		t.Fatalf("black from %.2f to %.2f", a, b)
	}
	// and silent
	log = run(t, "-hide_banner", "-ss", "2.15", "-t", "1.2", "-i", o.Out, "-af", "volumedetect", "-vn", "-f", "null", "-")
	mv := regexp.MustCompile(`max_volume: (-?[\d.]+|-inf) dB`).FindStringSubmatch(log)
	if mv == nil {
		t.Fatalf("no volume:\n%s", log)
	}
	if v, err := strconv.ParseFloat(mv[1], 64); err == nil && v > -60 {
		t.Fatalf("gap not silent: %s dB", mv[1])
	}
	// and around it there is sound, also after the transition into a piece from earlier in the source
	for _, at := range []string{"0.3", "3.8", "5.3"} {
		log = run(t, "-hide_banner", "-ss", at, "-t", "0.7", "-i", o.Out, "-af", "volumedetect", "-vn", "-f", "null", "-")
		if mv := regexp.MustCompile(`max_volume: (-?[\d.]+) dB`).FindStringSubmatch(log); mv == nil {
			t.Fatalf("no sound at %s", at)
		} else if v, _ := strconv.ParseFloat(mv[1], 64); v < -40 {
			t.Fatalf("too quiet at %s: %.1f", at, v)
		}
	}
}

// every transition is one FFmpeg knows (50 in all), and a video with several of them saves
func TestAllTransitions(t *testing.T) {
	if len(xfadeName) != 50 {
		t.Fatalf("%d transitions", len(xfadeName))
	}
	ffmpegOK(t)
	help := run(t, "-hide_banner", "-h", "filter=xfade")
	for id, n := range xfadeName {
		if !regexp.MustCompile(`(?m)^\s+` + n + `\s`).MatchString(help) {
			t.Errorf("%s: FFmpeg has no %q", id, n)
		}
	}
	dir := t.TempDir()
	clip := makeClip(t, dir)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30, Tracks: []string{"Mix"}, Kinds: []string{"mix"}})
	p.Segments = nil
	for i, tr := range []string{"", "radial", "coverup", "revealdown", "circlecrop", "hlslice", "squeezev", "fadegrays"} {
		s := Segment{ID: "p" + strconv.Itoa(i), In: float64(i), Out: float64(i) + 1, Speed: 1}
		if tr != "" {
			s.Trans = &Transition{Type: tr, Dur: 0.3}
		}
		p.Segments = append(p.Segments, s)
	}
	o := testOpts(dir, 640, 360)
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	if d, _ := probe(t, o.Out); math.Abs(d-p.OutDuration()) > 0.15 {
		t.Fatalf("length %.3f want %.3f", d, p.OutDuration())
	}
}

// a piece's own fade in and out: black and silent at its very start, normal in its middle
func TestPieceFades(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30,
		Tracks: []string{"Mix", "Game", "Mic", "Discord"}, Kinds: []string{"mix", "allbut", "input", "app"}})
	p.Segments = []Segment{{ID: "a", In: 0, Out: 4, Speed: 1, FadeIn: 1.5, FadeOut: 9}}
	p.Normalize()
	if s := p.Segments[0]; s.FadeOut != 4 || s.FadeIn != 0 {
		t.Fatalf("fades are kept inside the piece: %+v", s)
	}
	p.Segments[0].FadeIn, p.Segments[0].FadeOut = 1.5, 1
	if p.OnlyCuts() {
		t.Fatal("fades need the picture made again")
	}
	o := testOpts(dir, 640, 360)
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	// the first frames are black
	log := run(t, "-hide_banner", "-i", o.Out, "-vf", "blackdetect=d=0.03:pix_th=0.06", "-an", "-f", "null", "-")
	if !regexp.MustCompile(`black_start:0\b`).MatchString(log) {
		t.Fatalf("no black at the start:\n%s", log)
	}
	vol := func(at, dur string) float64 {
		l := run(t, "-hide_banner", "-ss", at, "-t", dur, "-i", o.Out, "-af", "volumedetect", "-vn", "-f", "null", "-")
		m := regexp.MustCompile(`mean_volume: (-?[\d.]+|-inf) dB`).FindStringSubmatch(l)
		if m == nil {
			t.Fatalf("no volume at %s", at)
		}
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return -120
		}
		return v
	}
	if start, mid, end := vol("0", "0.15"), vol("2", "0.5"), vol("3.85", "0.15"); start > mid-15 || end > mid-15 {
		t.Fatalf("sound doesn't rise and fall: start %.1f middle %.1f end %.1f", start, mid, end)
	}
	// split in the middle: the first part keeps the fade in, the second the fade out
	p.CutOut([]Range{{From: 1.9, To: 2.1}})
	if a, b := p.Segments[0], p.Segments[1]; a.FadeIn != 1.5 || a.FadeOut != 0 || b.FadeIn != 0 || b.FadeOut != 1 {
		t.Fatalf("after cut: %+v %+v", a, b)
	}
}

// the whole video fades: picture and sound (with a placed sound on top) at both ends
func TestEdgeFade(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30,
		Tracks: []string{"Mix", "Game", "Mic", "Discord"}, Kinds: []string{"mix", "allbut", "input", "app"}})
	music := filepath.Join(dir, "music.wav")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "sine=f=200:d=20", music)
	p.Audio = []AudioClip{{ID: "m", Kind: "music", File: music, Start: 0, Len: 8, Volume: 100}}
	p.Fade = EdgeFade{In: 4, Out: 6} // longer than the video: shrunk to fit
	p.Normalize()
	if p.Fade.In+p.Fade.Out > p.OutDuration()+1e-9 {
		t.Fatalf("fade doesn't fit: %+v", p.Fade)
	}
	p.Fade = EdgeFade{In: 1, Out: 1.5}
	if p.OnlyCuts() {
		t.Fatal("a fade needs the picture made again")
	}
	o := testOpts(dir, 640, 360)
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	log := run(t, "-hide_banner", "-i", o.Out, "-vf", "blackdetect=d=0.03:pix_th=0.06", "-an", "-f", "null", "-")
	if !regexp.MustCompile(`black_start:0\b`).MatchString(log) || !regexp.MustCompile(`black_end:(7\.9|8\b)`).MatchString(log) {
		t.Fatalf("no black at both ends:\n%s", log)
	}
	vol := func(at string) float64 {
		l := run(t, "-hide_banner", "-ss", at, "-t", "0.12", "-i", o.Out, "-af", "volumedetect", "-vn", "-f", "null", "-")
		m := regexp.MustCompile(`mean_volume: (-?[\d.]+|-inf) dB`).FindStringSubmatch(l)
		if m == nil {
			t.Fatalf("no volume at %s", at)
		}
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return -120
		}
		return v
	}
	if a, m, z := vol("0"), vol("4"), vol("7.86"); a > m-15 || z > m-15 {
		t.Fatalf("sound doesn't fade: start %.1f middle %.1f end %.1f", a, m, z)
	}
	// only the sound
	p.Fade.NoPicture = true
	args, _ = BuildExport(p, o, nil)
	run(t, args...)
	if l := run(t, "-hide_banner", "-i", o.Out, "-vf", "blackdetect=d=0.03:pix_th=0.06", "-an", "-f", "null", "-"); regexp.MustCompile(`black_start:0\b`).MatchString(l) {
		t.Fatal("picture faded though only the sound should")
	}
}
