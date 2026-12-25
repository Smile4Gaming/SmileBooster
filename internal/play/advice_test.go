package play

import "testing"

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
