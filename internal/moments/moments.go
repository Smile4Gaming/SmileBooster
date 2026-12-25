// Package moments finds the strong moments of a game while it is played, by
// ear: the player's voice going well above how he usually talks (a laugh, a
// shout), with the game's own sound counting towards how strong it was. It
// only ever hears levels, never keeps any sound.
package moments

import "math"

// Role is what a sound track is to the detector.
type Role int

const (
	Other Role = iota // Discord, music: not listened to
	Mic
	Game
)

// Moment is one strong moment, in seconds of the time given to Add.
type Moment struct {
	Start, End float64
	Score      float64 // how strong: about 0 (just enough) to 30
}

const (
	hop    = 0.1  // seconds in one step
	voice  = -46. // dB: below this nobody is talking
	settle = 60   // steps of talking before the usual level is known (6 s)
	calm   = 6.0  // seconds of quiet that end a moment
	most   = 40.0 // the longest a moment goes on
)

type side struct {
	sum    float64 // energy of the step being filled
	n      int
	recent [5]float64 // the last levels (dB), newest last
	usual  float64    // the usual level (dB)
	steps  int        // how many steps went into it
}

// Detector works out moments from the sound's levels. Not safe for concurrent use.
type Detector struct {
	Level  int  // 1 strict .. 3 loose
	HasMic bool // without a microphone the game's sound alone decides

	mic, game side
	t         float64 // the time of the newest step
	hot       []float64
	on        bool
	start     float64
	last      float64 // the last loud step of the moment
	best      float64
}

// over is how many dB above the usual counts as loud.
func (d *Detector) over() float64 {
	switch d.Level {
	case 1:
		return 12
	case 3:
		return 7
	}
	return 9
}

func db(rms float64) float64 {
	if rms < 1e-5 {
		return -100
	}
	return 20 * math.Log10(rms)
}

// level is the loudness over the last half second.
func (s *side) level() float64 {
	e := 0.0
	for _, v := range s.recent {
		e += math.Pow(10, v/10)
	}
	return 10 * math.Log10(e/float64(len(s.recent))+1e-10)
}

func (s *side) push(v float64) {
	copy(s.recent[:], s.recent[1:])
	s.recent[len(s.recent)-1] = v
}

// learn moves the usual level towards v: quickly at first, then slowly; loud
// stretches move it far less, so shouting does not become the usual.
func (s *side) learn(v, slow float64) {
	if s.steps == 0 {
		s.usual = v
	}
	s.steps++
	k := math.Max(1/float64(s.steps), 1/slow)
	if v > s.usual+6 && s.steps > settle {
		k /= 6
	}
	s.usual += (v - s.usual) * k
}

// Add gives the detector some samples of a track (any number, any channels
// mixed together) that were heard at time t, rate values a second. It returns
// a moment when one has just ended.
func (d *Detector) Add(role Role, t float64, x []float32, rate float64) (Moment, bool) {
	var s *side
	switch role {
	case Mic:
		s = &d.mic
	case Game:
		s = &d.game
	default:
		return Moment{}, false
	}
	need := int(rate * hop)
	if need < 1 {
		return Moment{}, false
	}
	var out Moment
	found := false
	for i, v := range x {
		s.sum += float64(v) * float64(v)
		s.n++
		if s.n < need {
			continue
		}
		s.push(db(math.Sqrt(s.sum / float64(s.n))))
		s.sum, s.n = 0, 0
		if m, ok := d.step(role, t+float64(i+1)/rate); ok {
			out, found = m, true
		}
	}
	return out, found
}

// step looks at the newest level of a track. The leading track (the mic, or
// the game without one) decides; the game's burst adds to the strength.
func (d *Detector) step(role Role, t float64) (Moment, bool) {
	if role == Game {
		v := d.game.recent[len(d.game.recent)-1]
		if v > -70 {
			defer d.game.learn(v, 300)
		}
		if d.HasMic {
			return Moment{}, false
		}
	}
	s, floor, over := &d.mic, voice, d.over()
	if role == Game { // games are loud all the time: only a real burst counts
		s, floor, over = &d.game, -50, d.over()+4
	}
	d.t = t
	now := s.recent[len(s.recent)-1]
	lv := s.level()
	loud := s.steps >= settle && now > floor+8 && now > s.usual+over // this very step: a short knock must not count for long
	if role == Mic && now > voice {
		s.learn(now, 600)
	}
	if loud {
		d.hot = append(d.hot, t)
	}
	for len(d.hot) > 0 && d.hot[0] < t-1.5 {
		d.hot = d.hot[1:]
	}
	if !d.on {
		if len(d.hot) < 5 { // half a second of it within a second and a half: a cough is shorter
			return Moment{}, false
		}
		d.on, d.start, d.last, d.best = true, d.hot[0], t, 0
	}
	if loud {
		d.last = t
		x := lv - s.usual - over
		if role == Mic && d.game.steps >= settle {
			x += math.Max(0, math.Min(6, (d.game.level()-d.game.usual)/2))
		}
		d.best = math.Max(d.best, x)
	}
	if t-d.last < calm && t-d.start < most {
		return Moment{}, false
	}
	m := Moment{Start: d.start, End: d.last, Score: math.Round((d.best+math.Min(10, d.last-d.start)*0.6)*10) / 10}
	d.on, d.hot = false, nil
	return m, true
}
