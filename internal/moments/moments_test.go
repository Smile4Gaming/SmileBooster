package moments

import (
	"math"
	"math/rand"
	"testing"
)

const rate = 8000

// say makes seconds of "talking" (bursts with pauses) at a level in dB.
func say(sec, level float64, rng *rand.Rand) []float32 {
	x := make([]float32, int(sec*rate))
	a := math.Pow(10, level/20)
	for i := range x {
		t := float64(i) / rate
		on := math.Mod(t, 1.3) < 0.9
		if on {
			x[i] = float32(a * math.Sqrt2 * math.Sin(2*math.Pi*180*t) * (0.8 + 0.2*rng.Float64()))
		} else {
			x[i] = float32(0.0005 * rng.Float64())
		}
	}
	return x
}

func hush(sec float64) []float32 { return make([]float32, int(sec*rate)) }

type bit struct {
	role Role
	x    []float32
}

func play(d *Detector, bits ...bit) (out []Moment) {
	t := 0.0
	for _, b := range bits {
		for len(b.x) > 0 {
			n := min(len(b.x), 480)
			if m, ok := d.Add(b.role, t, b.x[:n], rate); ok {
				out = append(out, m)
			}
			t += float64(n) / rate
			b.x = b.x[n:]
		}
	}
	return out
}

func TestShoutIsAMoment(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	d := &Detector{Level: 2, HasMic: true}
	got := play(d, bit{Mic, say(60, -28, rng)}, bit{Mic, say(3, -12, rng)}, bit{Mic, say(20, -28, rng)})
	if len(got) != 1 || math.Abs(got[0].Start-60) > 1.5 || got[0].End > 64.5 || got[0].Score < 3 {
		t.Fatalf("%+v", got)
	}
}

func TestUsualTalkIsNot(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	for level := 1; level <= 3; level++ {
		d := &Detector{Level: level, HasMic: true}
		var bits []bit
		for i := 0; i < 40; i++ { // ten minutes, now a little louder, now quieter
			bits = append(bits, bit{Mic, say(10, -27+rng.Float64()*4-2, rng)}, bit{Mic, hush(5)})
		}
		if got := play(d, bits...); len(got) != 0 {
			t.Fatalf("level %d: %+v", level, got)
		}
	}
}

func TestCoughIsNot(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	d := &Detector{Level: 2, HasMic: true}
	cough := say(0.25, -8, rng)
	if got := play(d, bit{Mic, say(40, -30, rng)}, bit{Mic, hush(2)}, bit{Mic, cough}, bit{Mic, hush(10)}, bit{Mic, say(10, -30, rng)}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestLongFightIsOneMoment(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	d := &Detector{Level: 2, HasMic: true}
	got := play(d, bit{Mic, say(60, -30, rng)}, bit{Mic, say(3, -13, rng)}, bit{Mic, hush(4)}, bit{Mic, say(4, -11, rng)}, bit{Mic, hush(12)})
	if len(got) != 1 || got[0].End-got[0].Start < 9 || got[0].End-got[0].Start > 13 {
		t.Fatalf("%+v", got)
	}
	two := play(&Detector{Level: 2, HasMic: true}, bit{Mic, say(60, -30, rng)}, bit{Mic, say(3, -13, rng)}, bit{Mic, hush(15)}, bit{Mic, say(3, -8, rng)}, bit{Mic, hush(12)})
	if len(two) != 2 || two[1].Score <= two[0].Score {
		t.Fatalf("the stronger one scores higher: %+v", two)
	}
}

func TestGameAloneWithoutMic(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	noise := func(sec, level float64) []float32 {
		x := make([]float32, int(sec*rate))
		a := math.Pow(10, level/20)
		for i := range x {
			x[i] = float32(a * rng.NormFloat64())
		}
		return x
	}
	d := &Detector{Level: 2}
	if got := play(d, bit{Game, noise(60, -34)}, bit{Game, noise(3, -14)}, bit{Game, noise(20, -34)}); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	with := &Detector{Level: 2, HasMic: true} // with a mic the player decides, not the game
	if got := play(with, bit{Game, noise(60, -34)}, bit{Game, noise(3, -14)}, bit{Game, noise(20, -34)}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
