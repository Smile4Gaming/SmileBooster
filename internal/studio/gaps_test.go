package studio

import (
	"math"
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
