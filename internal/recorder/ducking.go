package recorder

import (
	"math"
	"strings"
	"sync/atomic"
	"time"

	"gamebooster/internal/config"
)

// Ducker lowers the game and music tracks while the owner talks into the mic,
// so his voice stays clear in recordings, then brings them back up.
type Ducker struct {
	depth      float32       // 0.3 = 30 % quieter
	threshold  float32       // mic peak that counts as talking
	hold       time.Duration // keeps ducking through short pauses between words
	voiceUntil atomic.Int64  // unix nanos
}

// voice apps are never ducked: they carry other people's voices
var voiceApps = []string{"discord.exe", "ts3client_win64.exe", "teamspeak.exe", "mumble.exe", "skype.exe"}

// NewDucker returns nil when ducking is off (percent 0).
func NewDucker(percent int) *Ducker {
	if percent <= 0 {
		return nil
	}
	if percent > 80 {
		percent = 80
	}
	return &Ducker{depth: float32(percent) / 100, threshold: 0.03, hold: 450 * time.Millisecond}
}

// Roles says which tracks are the mic (they trigger ducking) and which get ducked.
func Roles(tracks []config.RecTrack) (mic, duck []bool) {
	mic, duck = make([]bool, len(tracks)), make([]bool, len(tracks))
	for i, t := range tracks {
		switch t.Kind {
		case "input":
			mic[i] = true
		case "app", "allbut", "output":
			isVoice := false
			for _, v := range voiceApps {
				isVoice = isVoice || (t.Kind == "app" && strings.EqualFold(t.Target, v))
			}
			duck[i] = !isVoice
		}
	}
	return mic, duck
}

// Voice notes the mic's loudest sample in a packet.
func (d *Ducker) Voice(peak float32, now time.Time) {
	if d != nil && peak >= d.threshold {
		d.voiceUntil.Store(now.Add(d.hold).UnixNano())
	}
}

// Target is the factor ducked tracks should move to now.
func (d *Ducker) Target(now time.Time) float32 {
	if d == nil || now.UnixNano() >= d.voiceUntil.Load() {
		return 1
	}
	return 1 - d.depth
}

// duckState smooths one track's factor: quick to go down, slower to come back.
type duckState struct{ cur atomic.Uint32 }

func newDuckState() *duckState {
	s := &duckState{}
	s.cur.Store(math.Float32bits(1))
	return s
}

// step moves toward target for a packet of the given length.
func (s *duckState) step(target float32, packet time.Duration) (from, to float32) {
	from = math.Float32frombits(s.cur.Load())
	tc := 400 * time.Millisecond // release
	if target < from {
		tc = 60 * time.Millisecond // attack
	}
	k := float32(1 - math.Exp(-float64(packet)/float64(tc)))
	to = from + (target-from)*k
	s.cur.Store(math.Float32bits(to))
	return from, to
}

// ApplyRamp is Apply with an extra factor that moves from f0 to f1 across the
// packet (no clicks when ducking starts or ends).
func (m *Meter) ApplyRamp(frames []float32, f0, f1 float32) {
	if f0 == 1 && f1 == 1 {
		m.Apply(frames)
		return
	}
	n := len(frames)
	g := m.Gain()
	var peak float32
	for i, v := range frames {
		f := f0 + (f1-f0)*float32(i)/float32(n)
		v *= g * f
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		frames[i] = v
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

// Chain is one track's path: volume, ducking and the level meter.
type Chain struct {
	Meter  *Meter
	ducker *Ducker
	mic    bool
	duck   *duckState
}

// NewChains builds the audio path of every track.
func NewChains(tracks []config.RecTrack, duckPercent int) []*Chain {
	d := NewDucker(duckPercent)
	mic, duck := Roles(tracks)
	out := make([]*Chain, len(tracks))
	for i, t := range tracks {
		c := &Chain{Meter: NewMeter(t.Gain()), ducker: d, mic: mic[i]}
		if d != nil && duck[i] {
			c.duck = newDuckState()
		}
		out[i] = c
	}
	return out
}

// Process runs one captured packet through the track's path.
func (c *Chain) Process(frames []float32, now time.Time) {
	switch {
	case c.mic:
		c.Meter.Apply(frames)
		if c.ducker != nil {
			var peak float32
			for _, v := range frames {
				if v < 0 {
					v = -v
				}
				if v > peak {
					peak = v
				}
			}
			c.ducker.Voice(peak, now)
		}
	case c.duck != nil:
		dur := time.Duration(float64(len(frames)/channels) / sampleRate * float64(time.Second))
		f0, f1 := c.duck.step(c.ducker.Target(now), dur)
		c.Meter.ApplyRamp(frames, f0, f1)
	default:
		c.Meter.Apply(frames)
	}
}

// Meters lists the chains' meters.
func Meters(cs []*Chain) []*Meter {
	out := make([]*Meter, len(cs))
	for i, c := range cs {
		out[i] = c.Meter
	}
	return out
}
