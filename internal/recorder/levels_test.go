package recorder

import "testing"

func TestMeter(t *testing.T) {
	m := NewMeter(2)
	f := []float32{0.2, -0.3, 0.7}
	m.Apply(f)
	if f[0] != 0.4 || f[1] != -0.6 || f[2] != 1 {
		t.Errorf("gain 200%% with clipping: %v", f)
	}
	if p := m.TakePeak(); p != 1 {
		t.Errorf("peak %v", p)
	}
	if p := m.TakePeak(); p != 0 {
		t.Errorf("peak resets: %v", p)
	}
	m.SetGain(0)
	g := []float32{0.5}
	m.Apply(g)
	if g[0] != 0 {
		t.Errorf("mute: %v", g)
	}
	m.SetGain(5)
	if m.Gain() != 2 {
		t.Errorf("gain is capped at 200%%: %v", m.Gain())
	}
	one := NewMeter(1)
	h := []float32{0.25, -0.5}
	one.Apply(h)
	if h[1] != -0.5 || one.TakePeak() != 0.5 {
		t.Errorf("unity gain leaves samples: %v", h)
	}
}
