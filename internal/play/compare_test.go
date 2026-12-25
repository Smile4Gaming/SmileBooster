package play

import (
	"math/rand"
	"testing"
)

func frames(fps, slow float64, secs int, r *rand.Rand) []int64 {
	var out []int64
	t := 0.0
	for t < float64(secs) {
		d := 1 / fps * (0.9 + r.Float64()*0.2)
		if r.Float64() < 0.01 {
			d = 1 / slow
		}
		t += d
		out = append(out, int64(t*1e7))
	}
	return out
}

func TestCompare(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	run := func(on, off, lowOn, lowOff, drift float64) Compared {
		var p []Part
		for i := range 6 {
			f, l := off, lowOff
			if i%2 == 1 {
				f, l = on, lowOn
			}
			p = append(p, Measure(i%2 == 1, frames(f*(1+drift*float64(i%3)), l, 30, r)))
		}
		return Compare(p)
	}
	for _, c := range []struct {
		name                      string
		on, off, lowOn, lowOff, d float64
		want                      string
	}{
		{"better", 150, 140, 90, 80, 0, "better"},
		{"smoother only", 144, 144, 90, 60, 0, "better"},
		{"same", 144, 144, 80, 80, 0, "same"},
		{"a moving scene hides a small gain", 148, 144, 80, 80, 0.06, "same"},
		{"worse", 120, 140, 70, 80, 0, "worse"},
	} {
		if got := run(c.on, c.off, c.lowOn, c.lowOff, c.d); got.Verdict != c.want {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	m := Measure(true, frames(144, 70, 30, r))
	if m.FPS < 138 || m.FPS > 148 || m.Low < 55 || m.Low > 90 {
		t.Errorf("%+v", m)
	}
	if Compare([]Part{Measure(true, nil), Measure(false, nil)}).Verdict != "none" {
		t.Error("nothing drawn")
	}
}

func TestAdvise(t *testing.T) {
	g := func(total int64, gpu, cpu, cap int, ram float64) Game {
		return Game{Total: total, Check: &Verdict{Label: "x", Share: map[string]int{"gpu": gpu, "cpu": cpu, "cap": cap}, RAM: ram}}
	}
	ids := func(a []Advice) (s string) {
		for _, x := range a {
			s += x.ID + ":" + x.Level + " "
		}
		return
	}
	for _, c := range []struct {
		g    []Game
		pc   PC
		want string
	}{
		{[]Game{g(90000, 84, 1, 6, 55), g(17000, 45, 0, 39, 50)}, PC{32, "on", 40}, "ram:ok gpu:buy "},
		{[]Game{g(9000, 20, 70, 5, 95)}, PC{16, "off", 5}, "xmp:free disk:free ram:buy cpu:buy "},
		{[]Game{g(9000, 10, 2, 88, 40)}, PC{32, "on", 40}, "ram:ok none:ok "},
		{nil, PC{8, "unknown", 0}, "ram:buy play:info "},
	} {
		if got := ids(Advise(c.g, c.pc)); got != c.want {
			t.Errorf("%s want %s", got, c.want)
		}
	}
}
