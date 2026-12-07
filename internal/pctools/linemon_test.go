package pctools

import "testing"

func TestLineVerdict(t *testing.T) {
	good := []float64{2, 2, 3, 2, 2, 3, 2, 2, 2, 2}
	inet := []float64{20, 21, 20, 22, 20, 21, 20, 20, 21, 20}
	if v := LineVerdict(Stats(good), Stats(inet)); v != "ok" {
		t.Fatalf("ok: %s", v)
	}
	if s := Stats([]float64{10, -1, 20, 10}); s.Lost != 1 || s.Loss != 25 || s.Avg < 13.3 || s.Jitter != 10 {
		t.Fatalf("stats: %+v", s)
	}
	wifi := []float64{2, 40, 3, -1, 60, 2, 3, 80, 2, 2}
	if v := LineVerdict(Stats(wifi), Stats(inet)); v != "home" {
		t.Fatalf("home: %s", v)
	}
	isp := []float64{20, -1, 21, 20, -1, 22, 20, 20, 21, 20}
	if v := LineVerdict(Stats(good), Stats(isp)); v != "isp" {
		t.Fatalf("isp: %s", v)
	}
}
