package recorder

import (
	"math"
	"sync/atomic"
)

// Meter applies a track's volume to captured audio and remembers the loudest
// sample since it was last read, for the level bars on the Recording page.
type Meter struct {
	gain atomic.Uint32 // float32 bits
	peak atomic.Uint32 // float32 bits, after the gain
}

// NewMeter starts with the given gain (1 = as captured).
func NewMeter(gain float32) *Meter {
	m := &Meter{}
	m.SetGain(gain)
	return m
}

// SetGain changes the volume (0..2) while audio flows.
func (m *Meter) SetGain(g float32) {
	if g < 0 || g != g {
		g = 0
	}
	if g > 2 {
		g = 2
	}
	m.gain.Store(math.Float32bits(g))
}

// Gain is the current volume factor.
func (m *Meter) Gain() float32 { return math.Float32frombits(m.gain.Load()) }

// Apply scales the samples in place (keeping them in -1..1) and records the peak.
func (m *Meter) Apply(frames []float32) {
	g := m.Gain()
	var peak float32
	for i, v := range frames {
		if g != 1 {
			v *= g
			if v > 1 {
				v = 1
			} else if v < -1 {
				v = -1
			}
			frames[i] = v
		}
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
	}
	for {
		old := m.peak.Load()
		if math.Float32frombits(old) >= peak || m.peak.CompareAndSwap(old, math.Float32bits(peak)) {
			return
		}
	}
}

// TakePeak returns the loudest sample since the last call (0..1) and resets it.
func (m *Meter) TakePeak() float32 { return math.Float32frombits(m.peak.Swap(0)) }

// Peaks reads every meter.
func Peaks(ms []*Meter) []float32 {
	out := make([]float32, len(ms))
	for i, m := range ms {
		if m != nil {
			out[i] = m.TakePeak()
		}
	}
	return out
}
