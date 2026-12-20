package studio

import (
	"bytes"
	"encoding/binary"
	"hash/fnv"
	"math"
	"math/rand"
	"os"
	"path/filepath"
)

// Sound effects made by the program itself (no outside files, no rights to
// worry about): each is a few lines of sound synthesis.

const sfxRate = 48000

// SFX is one built-in sound effect.
type SFX struct {
	ID   string `json:"id"`
	AR   string `json:"ar"`
	EN   string `json:"en"`
	Mood string `json:"mood"` // whoosh | hit | ui | fun | tension
	make func(r *rand.Rand) []float64
}

func secsN(s float64) int { return int(s * sfxRate) }

// lp is a one-pole low-pass filter.
type lp struct{ y float64 }

func (f *lp) do(x, cut float64) float64 {
	a := 1 - math.Exp(-2*math.Pi*cut/sfxRate)
	f.y += a * (x - f.y)
	return f.y
}

func env(t, attack, decay float64) float64 {
	if t < attack {
		return t / attack
	}
	return math.Exp(-(t - attack) / decay)
}

func tone(n int, f func(t float64) (freq, amp float64), wave func(ph float64) float64) []float64 {
	out := make([]float64, n)
	ph := 0.0
	for i := range out {
		t := float64(i) / sfxRate
		fr, a := f(t)
		ph += 2 * math.Pi * fr / sfxRate
		out[i] = a * wave(ph)
	}
	return out
}

func square(ph float64) float64 {
	if math.Sin(ph) >= 0 {
		return 0.6
	}
	return -0.6
}

func noiseSweep(r *rand.Rand, dur, f0, f1, peakAt float64) []float64 {
	n := secsN(dur)
	out := make([]float64, n)
	var a, b lp
	for i := range out {
		t := float64(i) / sfxRate
		x := t / dur
		cut := f0 * math.Pow(f1/f0, x)
		v := a.do(r.Float64()*2-1, cut) - b.do(r.Float64()*2-1, cut/4)*0.5
		e := math.Sin(math.Pi * math.Min(x/peakAt, 1) / 2)
		if x > peakAt {
			e = math.Cos(math.Pi / 2 * (x - peakAt) / (1 - peakAt))
		}
		out[i] = v * e * 2.2
	}
	return out
}

func mix(parts ...[]float64) []float64 {
	n := 0
	for _, p := range parts {
		n = max(n, len(p))
	}
	out := make([]float64, n)
	for _, p := range parts {
		for i, v := range p {
			out[i] += v
		}
	}
	return out
}

func notes(seq []float64, each float64, wave func(float64) float64, decay float64) []float64 {
	var out []float64
	for _, f := range seq {
		fr := f
		out = append(out, tone(secsN(each), func(t float64) (float64, float64) { return fr, env(t, 0.005, decay) }, wave)...)
	}
	return out
}

// SFXList is every built-in effect.
var SFXList = []SFX{
	{ID: "whoosh", AR: "ووش", EN: "Whoosh", Mood: "whoosh", make: func(r *rand.Rand) []float64 { return noiseSweep(r, 0.6, 300, 6000, 0.55) }},
	{ID: "swish", AR: "سحبة سريعة", EN: "Swish", Mood: "whoosh", make: func(r *rand.Rand) []float64 { return noiseSweep(r, 0.28, 900, 9000, 0.4) }},
	{ID: "riser", AR: "تشويق صاعد", EN: "Riser", Mood: "tension", make: func(r *rand.Rand) []float64 {
		n := noiseSweep(r, 2.2, 200, 8000, 0.97)
		s := tone(secsN(2.2), func(t float64) (float64, float64) { return 180 * math.Pow(6, t/2.2), 0.25 * t / 2.2 }, math.Sin)
		return mix(n, s)
	}},
	{ID: "impact", AR: "ضربة", EN: "Impact", Mood: "hit", make: func(r *rand.Rand) []float64 {
		b := tone(secsN(0.8), func(t float64) (float64, float64) { return 55 + 60*math.Exp(-t*20), env(t, 0.002, 0.22) }, math.Sin)
		var f lp
		nz := make([]float64, secsN(0.25))
		for i := range nz {
			t := float64(i) / sfxRate
			nz[i] = f.do(r.Float64()*2-1, 2500) * env(t, 0.001, 0.05) * 1.6
		}
		return mix(b, nz)
	}},
	{ID: "boom", AR: "انفجار", EN: "Boom", Mood: "hit", make: func(r *rand.Rand) []float64 {
		b := tone(secsN(1.6), func(t float64) (float64, float64) { return 38 + 30*math.Exp(-t*8), env(t, 0.004, 0.5) }, math.Sin)
		var f lp
		nz := make([]float64, secsN(1.6))
		for i := range nz {
			t := float64(i) / sfxRate
			nz[i] = f.do(r.Float64()*2-1, 400+3000*math.Exp(-t*6)) * env(t, 0.002, 0.35) * 1.8
		}
		return mix(b, nz)
	}},
	{ID: "pop", AR: "بوب", EN: "Pop", Mood: "ui", make: func(r *rand.Rand) []float64 {
		return tone(secsN(0.09), func(t float64) (float64, float64) { return 900 * math.Exp(-t*25), env(t, 0.001, 0.03) }, math.Sin)
	}},
	{ID: "click", AR: "كليك", EN: "Click", Mood: "ui", make: func(r *rand.Rand) []float64 {
		out := make([]float64, secsN(0.03))
		for i := range out {
			out[i] = (r.Float64()*2 - 1) * math.Exp(-float64(i)/sfxRate*400)
		}
		return out
	}},
	{ID: "ding", AR: "دينق", EN: "Ding", Mood: "ui", make: func(r *rand.Rand) []float64 {
		return mix(
			tone(secsN(1.4), func(t float64) (float64, float64) { return 1320, 0.5 * env(t, 0.002, 0.45) }, math.Sin),
			tone(secsN(1.4), func(t float64) (float64, float64) { return 2640, 0.18 * env(t, 0.002, 0.2) }, math.Sin),
			tone(secsN(1.4), func(t float64) (float64, float64) { return 3960, 0.08 * env(t, 0.002, 0.1) }, math.Sin))
	}},
	{ID: "notify", AR: "تنبيه", EN: "Notification", Mood: "ui", make: func(r *rand.Rand) []float64 {
		return notes([]float64{880, 1318.5}, 0.16, math.Sin, 0.12)
	}},
	{ID: "coin", AR: "عملة", EN: "Coin", Mood: "fun", make: func(r *rand.Rand) []float64 {
		return append(notes([]float64{988}, 0.07, square, 0.5), notes([]float64{1319}, 0.35, square, 0.12)...)
	}},
	{ID: "levelup", AR: "ليفل أب", EN: "Level up", Mood: "fun", make: func(r *rand.Rand) []float64 {
		return notes([]float64{523, 659, 784, 1047, 1319}, 0.09, square, 0.2)
	}},
	{ID: "success", AR: "نجاح", EN: "Success", Mood: "fun", make: func(r *rand.Rand) []float64 {
		ch := func(f float64) []float64 {
			return tone(secsN(1.5), func(t float64) (float64, float64) { return f, 0.25 * env(t, 0.01, 0.5) }, math.Sin)
		}
		return mix(ch(523.3), ch(659.3), ch(784), ch(1046.5))
	}},
	{ID: "fail", AR: "خسارة (واه واه)", EN: "Fail (wah wah)", Mood: "fun", make: func(r *rand.Rand) []float64 {
		var out []float64
		for i, f := range []float64{392, 370, 349, 330} {
			d := 0.38
			if i == 3 {
				d = 1.0
			}
			fr := f
			out = append(out, tone(secsN(d), func(t float64) (float64, float64) {
				vib := 1 + 0.012*math.Sin(2*math.Pi*5.5*t)*math.Min(t*3, 1)
				return fr * vib, 0.5 * math.Min(t*30, 1) * math.Min((d-t)*12, 1)
			}, func(ph float64) float64 { return 0.6*math.Sin(ph) + 0.25*math.Sin(2*ph) + 0.15*math.Sin(3*ph) })...)
		}
		return out
	}},
	{ID: "buzzer", AR: "غلط", EN: "Wrong buzzer", Mood: "fun", make: func(r *rand.Rand) []float64 {
		return tone(secsN(0.6), func(t float64) (float64, float64) { return 140, 0.5 * math.Min((0.6-t)*15, 1) }, square)
	}},
	{ID: "beep", AR: "صفارة (حذف كلمة)", EN: "Censor beep", Mood: "fun", make: func(r *rand.Rand) []float64 {
		return tone(secsN(0.6), func(t float64) (float64, float64) { return 1000, 0.5 * math.Min(t*200, 1) * math.Min((0.6-t)*200, 1) }, math.Sin)
	}},
	{ID: "laser", AR: "ليزر", EN: "Laser", Mood: "fun", make: func(r *rand.Rand) []float64 {
		return tone(secsN(0.3), func(t float64) (float64, float64) { return 2200 * math.Exp(-t*9), env(t, 0.002, 0.12) }, square)
	}},
	{ID: "drop", AR: "نزول", EN: "Drop", Mood: "tension", make: func(r *rand.Rand) []float64 {
		return tone(secsN(1.0), func(t float64) (float64, float64) { return 1200 * math.Pow(0.06, t), 0.5 * math.Min((1-t)*6, 1) }, math.Sin)
	}},
	{ID: "glitch", AR: "قلتش", EN: "Glitch", Mood: "tension", make: func(r *rand.Rand) []float64 {
		n := secsN(0.6)
		out := make([]float64, n)
		hold, v := 0, 0.0
		on := true
		for i := range out {
			if i%secsN(0.03) == 0 {
				on = r.Float64() < 0.7
			}
			if hold <= 0 {
				v = (r.Float64()*2 - 1) * 0.7
				hold = 8 + r.Intn(60)
			}
			hold--
			if on {
				out[i] = v
			}
		}
		return out
	}},
	{ID: "drumroll", AR: "طبول", EN: "Drum roll", Mood: "tension", make: func(r *rand.Rand) []float64 {
		n := secsN(2.0)
		out := make([]float64, n)
		var f lp
		for k := 0.0; k < 2.0; k += 1 / (14 + 10*k) {
			st := secsN(k)
			for i := 0; i < secsN(0.05) && st+i < n; i++ {
				t := float64(i) / sfxRate
				out[st+i] += f.do(r.Float64()*2-1, 1800) * env(t, 0.001, 0.02) * (0.6 + 0.4*k/2)
			}
		}
		return out
	}},
	{ID: "heartbeat", AR: "نبض", EN: "Heartbeat", Mood: "tension", make: func(r *rand.Rand) []float64 {
		thump := func() []float64 {
			return tone(secsN(0.25), func(t float64) (float64, float64) { return 50 + 30*math.Exp(-t*30), env(t, 0.003, 0.06) }, math.Sin)
		}
		out := thump()
		out = append(out, make([]float64, secsN(0.05))...)
		out = append(out, thump()...)
		return append(out, make([]float64, secsN(0.45))...)
	}},
	{ID: "tick", AR: "تكتكة ساعة", EN: "Clock tick", Mood: "tension", make: func(r *rand.Rand) []float64 {
		var out []float64
		for i := 0; i < 4; i++ {
			f := 2500.0
			if i%2 == 1 {
				f = 2000
			}
			out = append(out, tone(secsN(0.5), func(t float64) (float64, float64) { return f, env(t, 0.0005, 0.008) }, math.Sin)...)
		}
		return out
	}},
	{ID: "alarm", AR: "إنذار", EN: "Alarm", Mood: "tension", make: func(r *rand.Rand) []float64 {
		return notes([]float64{900, 600, 900, 600, 900, 600}, 0.18, square, 1)
	}},
	{ID: "shutter", AR: "كاميرا", EN: "Camera shutter", Mood: "ui", make: func(r *rand.Rand) []float64 {
		out := make([]float64, secsN(0.25))
		var f lp
		for _, at := range []float64{0, 0.09} {
			st := secsN(at)
			for i := 0; i < secsN(0.06); i++ {
				t := float64(i) / sfxRate
				out[st+i] += f.do(r.Float64()*2-1, 5000) * env(t, 0.001, 0.015) * 1.5
			}
		}
		return out
	}},
	{ID: "applause", AR: "تصفيق", EN: "Applause", Mood: "fun", make: func(r *rand.Rand) []float64 {
		n := secsN(2.5)
		out := make([]float64, n)
		for c := 0; c < 220; c++ {
			st := r.Intn(n - secsN(0.03))
			var f lp
			cut := 1500 + r.Float64()*2500
			for i := 0; i < secsN(0.02); i++ {
				t := float64(i) / sfxRate
				x := float64(st) / float64(n)
				out[st+i] += f.do(r.Float64()*2-1, cut) * env(t, 0.0005, 0.006) * 1.2 * math.Min(x*4, 1) * math.Min((1-x)*3, 1)
			}
		}
		return out
	}},
}

// WAV turns samples into a 16-bit mono WAV file (peak at -1 dB).
func WAV(samples []float64) []byte {
	peak := 1e-9
	for _, v := range samples {
		peak = math.Max(peak, math.Abs(v))
	}
	g := 0.89 / peak
	var b bytes.Buffer
	n := len(samples)
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	w(uint32(36 + n*2))
	b.WriteString("WAVEfmt ")
	w(uint32(16))
	w(uint16(1))
	w(uint16(1))
	w(uint32(sfxRate))
	w(uint32(sfxRate * 2))
	w(uint16(2))
	w(uint16(16))
	b.WriteString("data")
	w(uint32(n * 2))
	for _, v := range samples {
		w(int16(math.Max(-1, math.Min(1, v*g)) * 32767))
	}
	return b.Bytes()
}

// MakeSFX writes every built-in effect into dir (once) and returns the list
// with each file's path and length.
func MakeSFX(dir string) ([]map[string]any, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, s := range SFXList {
		path := filepath.Join(dir, s.ID+".wav")
		n := 0
		if st, err := os.Stat(path); err == nil && st.Size() > 100 { // made before: its length from the file
			n = int(st.Size()-44) / 2
		} else {
			samples := s.make(sfxRand(s.ID))
			if err := os.WriteFile(path, WAV(samples), 0o644); err != nil {
				return nil, err
			}
			n = len(samples)
		}
		out = append(out, map[string]any{"id": s.ID, "ar": s.AR, "en": s.EN, "mood": s.Mood, "file": path,
			"len": float64(n) / sfxRate})
	}
	return out, nil
}

// sfxRand gives each effect its own randomness, the same every time.
func sfxRand(id string) *rand.Rand {
	h := fnv.New64a()
	h.Write([]byte(id))
	return rand.New(rand.NewSource(int64(h.Sum64() >> 1)))
}
