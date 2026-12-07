package voice

import (
	"math"
	"math/rand"
	"testing"
)

// word makes a fake spoken word: a few "syllables" with their own pitch and
// formant sweep, stretched in time and played at some loudness, inside silence.
func word(kind int, stretch, gain float64, rng *rand.Rand) []float32 {
	type syl struct{ f0, f1, f2, dur float64 }
	words := [][]syl{
		{{140, 500, 900, .18}, {150, 800, 1400, .22}, {130, 350, 2200, .15}}, // the owner's word
		{{200, 2500, 2600, .5}},                      // a different sound
		{{140, 300, 600, .1}, {140, 2400, 3000, .3}}, // another word
	}
	var out []float32
	pad := make([]float32, Rate/3)
	for i := range pad {
		pad[i] = float32(rng.NormFloat64() * 0.002)
	}
	out = append(out, pad...)
	ph := 0.0
	for _, s := range words[kind] {
		n := int(s.dur * stretch * Rate)
		for i := 0; i < n; i++ {
			t := float64(i) / float64(n)
			f := s.f1 + (s.f2-s.f1)*t
			ph += 2 * math.Pi * f / Rate
			env := math.Sin(math.Pi * t)
			v := env * (0.6*math.Sin(ph) + 0.3*math.Sin(ph*float64(int(s.f0)%3+2)*0.5))
			out = append(out, float32(gain*v+rng.NormFloat64()*0.002))
		}
	}
	return append(out, pad...)
}

func TestTrainAndMatch(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	recs := [][]float32{word(0, 1.0, 0.5, rng), word(0, 0.92, 0.3, rng), word(0, 1.1, 0.7, rng)}
	m, err := Train(recs, 2)
	if err != nil || !m.Ready() {
		t.Fatalf("train: %v %+v", err, m.Threshold)
	}
	if _, ok := m.Match(Utterance(word(0, 1.05, 0.4, rng))); !ok {
		t.Error("the same word said again should match")
	}
	for k := 1; k <= 2; k++ {
		if d, ok := m.Match(Utterance(word(k, 1.0, 0.5, rng))); ok {
			t.Errorf("word %d must not match (distance %.2f, threshold %.2f)", k, d, m.Threshold)
		}
	}
	if _, err := Train([][]float32{make([]float32, Rate), make([]float32, Rate)}, 2); err == nil {
		t.Error("silence can't be a word")
	}
}

func TestDetectorStream(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	m, err := Train([][]float32{word(0, 1, .5, rng), word(0, .95, .4, rng), word(0, 1.05, .6, rng)}, 2)
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	d := NewDetector(m)
	d.OnWord = func(float64) { hits++ }
	feed := func(x []float32) { // as 48 kHz stereo, in 10 ms packets
		st := make([]float32, 0, len(x)*6)
		for _, v := range x {
			for k := 0; k < 6; k++ {
				st = append(st, v)
			}
		}
		for len(st) > 0 {
			n := min(960, len(st))
			d.Feed(st[:n])
			st = st[n:]
		}
	}
	feed(word(1, 1, .5, rng))
	if hits != 0 {
		t.Fatalf("a different sound triggered: %d", hits)
	}
	feed(word(0, 1.02, .5, rng))
	feed(make([]float32, Rate/2))
	if hits != 1 {
		t.Errorf("the word should trigger once, got %d", hits)
	}
}
