package recorder

import (
	"encoding/binary"
	"math"
	"testing"
)

type sink struct{ frames []float32 }

func (s *sink) add(b []byte) {
	for i := 0; i+3 < len(b); i += 4 {
		s.frames = append(s.frames, math.Float32frombits(binary.LittleEndian.Uint32(b[i:])))
	}
}

func tone(n int, v float32) []float32 {
	f := make([]float32, n*channels)
	for i := range f {
		f[i] = v
	}
	return f
}

func TestTimelineContiguous(t *testing.T) {
	s := &sink{}
	tl := NewTimeline(s.add)
	// 10 ms packets exactly on time
	for i := 0; i < 100; i++ {
		tl.Push(float64(i)*0.010, tone(480, 0.5))
	}
	if got := tl.Written(); got != 48000 {
		t.Fatalf("written = %d, want 48000 (no padding, no drops)", got)
	}
	for i, v := range s.frames {
		if v != 0.5 {
			t.Fatalf("sample %d = %v, want 0.5 (unexpected silence)", i, v)
		}
	}
}

func TestTimelineStartsLateAndGaps(t *testing.T) {
	s := &sink{}
	tl := NewTimeline(s.add)
	tl.Push(0.250, tone(480, 1)) // first sound 250 ms after T0
	if tl.Written() != 12000+480 {
		t.Fatalf("written = %d, want 12480 (250 ms silence + packet)", tl.Written())
	}
	if s.frames[0] != 0 || s.frames[12000*channels] != 1 {
		t.Fatal("sound must start exactly at 250 ms")
	}
	// a source that goes quiet: Tick keeps the timeline moving
	tl.Tick(1.0, 0.1) // fill to 0.9 s
	if tl.Written() != 43200 {
		t.Fatalf("after tick written = %d, want 43200", tl.Written())
	}
	// a late packet that overlaps already-filled silence is trimmed, not shifted
	tl.Push(0.890, tone(960, 1)) // covers 0.890..0.910
	if tl.Written() != 43680 {
		t.Fatalf("written = %d, want 43680 (only the new 10 ms kept)", tl.Written())
	}
}

func TestTimelineDriftCorrection(t *testing.T) {
	for _, ppm := range []float64{+200, -200} {
		s := &sink{}
		tl := NewTimeline(s.add)
		// the sound card clock runs 200 ppm fast or slow: packets of 480 frames
		// arrive with timestamps that disagree with their length
		step := 0.010 * (1 + ppm/1e6)
		for i := 0; i < 6000; i++ { // 60 s
			tl.Push(float64(i)*step, tone(480, 0.25))
		}
		want := int64(math.Round(6000 * step * sampleRate))
		drift := tl.Written() - want
		if drift < -200 || drift > 200 { // within ~4 ms after a minute
			t.Errorf("ppm %+v: written %d, wall-clock wants %d (drift %d frames)", ppm, tl.Written(), want, drift)
		}
		for i, v := range s.frames {
			if v != 0.25 {
				t.Fatalf("ppm %+v: sample %d = %v, corrections must not insert silence", ppm, i, v)
			}
		}
	}
}

func TestPCMConversion(t *testing.T) {
	b := []byte{0x00, 0x40, 0x00, 0xC0} // 16384, -16384
	f := PCM16ToFloat(b, nil)
	if len(f) != 2 || f[0] != 0.5 || f[1] != -0.5 {
		t.Errorf("got %v", f)
	}
	fb := make([]byte, 8)
	binary.LittleEndian.PutUint32(fb, math.Float32bits(0.75))
	binary.LittleEndian.PutUint32(fb[4:], math.Float32bits(-1))
	if g := BytesToFloat(fb, nil); len(g) != 2 || g[0] != 0.75 || g[1] != -1 {
		t.Errorf("got %v", g)
	}
}
