package play

import (
	"math"
	"sort"
)

// Part is one stretch of a comparison: the frames drawn with game mode on or off.
type Part struct {
	On  bool    `json:"on"`
	FPS float64 `json:"fps"`
	Low float64 `json:"low"` // the frame rate of the slowest 1 % of the frames
	N   int     `json:"n"`
}

// Compared is what a comparison found.
type Compared struct {
	Verdict string  `json:"verdict"` // better | same | worse | none (not enough frames)
	OffFPS  float64 `json:"off_fps"`
	OnFPS   float64 `json:"on_fps"`
	OffLow  float64 `json:"off_low"`
	OnLow   float64 `json:"on_low"`
	FPSPct  float64 `json:"fps_pct"`
	LowPct  float64 `json:"low_pct"`
	Noise   float64 `json:"noise"` // how far the same setting moved by itself, %
	Parts   []Part  `json:"parts"`
}

const minFrames = 300

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// Measure works out a stretch from when each frame was drawn (in 100 ns).
func Measure(on bool, at []int64) Part {
	p := Part{On: on, N: len(at)}
	if len(at) < minFrames {
		return p
	}
	at = append([]int64(nil), at...)
	sort.Slice(at, func(i, j int) bool { return at[i] < at[j] })
	gaps := make([]float64, 0, len(at)-1)
	var sum float64
	for i := 1; i < len(at); i++ {
		g := float64(at[i]-at[i-1]) / 1e7
		if g <= 0 || g > 2 { // a loading screen or a switch to another window
			continue
		}
		gaps = append(gaps, g)
		sum += g
	}
	if len(gaps) < minFrames/2 || sum <= 0 {
		return Part{On: on}
	}
	p.FPS = round1(float64(len(gaps)) / sum)
	sort.Float64s(gaps)
	worst := gaps[len(gaps)-max(1, len(gaps)/100):]
	var w float64
	for _, g := range worst {
		w += g
	}
	p.Low = round1(float64(len(worst)) / w)
	return p
}

// Compare judges the stretches. A difference counts only when it is bigger
// than what the same setting moved by itself.
func Compare(parts []Part) Compared {
	c := Compared{Verdict: "none", Parts: parts}
	side := func(on bool) (fps, low, noise float64, n int) {
		lo, hi := math.Inf(1), 0.0
		for _, p := range parts {
			if p.On != on || p.FPS == 0 {
				continue
			}
			n++
			fps += p.FPS
			low += p.Low
			lo, hi = min(lo, p.FPS), max(hi, p.FPS)
		}
		if n == 0 {
			return
		}
		return fps / float64(n), low / float64(n), (hi - lo) / (fps / float64(n)) * 100, n
	}
	f1, l1, n1, a := side(true)
	f0, l0, n0, b := side(false)
	if a < 2 || b < 2 {
		return c
	}
	c.OnFPS, c.OnLow, c.OffFPS, c.OffLow = round1(f1), round1(l1), round1(f0), round1(l0)
	c.FPSPct, c.LowPct, c.Noise = round1((f1/f0-1)*100), round1((l1/l0-1)*100), round1(max(n1, n0))
	gate := max(2, c.Noise)
	lowGate := max(5, c.Noise*1.5) // the slowest frames move more by nature
	switch {
	case c.FPSPct >= gate || (c.LowPct >= lowGate && c.FPSPct > -gate):
		c.Verdict = "better"
	case c.FPSPct <= -gate || c.LowPct <= -lowGate:
		c.Verdict = "worse"
	default:
		c.Verdict = "same"
	}
	return c
}

// Advice is one piece of upgrade advice; the page has the words.
type Advice struct {
	ID    string         `json:"id"`
	Level string         `json:"level"` // free (costs nothing) | buy | ok | info
	Info  map[string]any `json:"info,omitempty"`
}

// PC is what the advice needs to know of the PC.
type PC struct {
	RAMGB   float64
	XMP     string // on | off | unknown
	FreePct float64
}

// Advise says which part would give more frames, from what held the games
// played on this PC back (weighed by how long each was played).
func Advise(games []Game, pc PC) []Advice {
	var out []Advice
	share := map[string]float64{}
	var all, ram float64
	n := 0
	for _, g := range games {
		if g.Check == nil || g.Check.Label == "" {
			continue
		}
		n++
		w := math.Sqrt(float64(max(g.Total, 600)))
		all += w
		for k, v := range g.Check.Share {
			share[k] += w * float64(v) / 100
		}
		ram = max(ram, g.Check.RAM)
	}
	if pc.XMP == "off" {
		out = append(out, Advice{ID: "xmp", Level: "free"})
	}
	if pc.FreePct > 0 && pc.FreePct < 10 {
		out = append(out, Advice{ID: "disk", Level: "free", Info: map[string]any{"free": math.Round(pc.FreePct)}})
	}
	if pc.RAMGB > 0 {
		info := map[string]any{"gb": math.Round(pc.RAMGB), "peak": math.Round(ram)}
		switch {
		case pc.RAMGB < 15 || ram >= 90:
			out = append(out, Advice{ID: "ram", Level: "buy", Info: info})
		default:
			out = append(out, Advice{ID: "ram", Level: "ok", Info: info})
		}
	}
	if n == 0 || all == 0 {
		return append(out, Advice{ID: "play", Level: "info"})
	}
	pct := func(k string) float64 { return math.Round(share[k] / all * 100) }
	info := map[string]any{"gpu": pct("gpu"), "cpu": pct("cpu"), "cap": pct("cap"), "games": n}
	switch gpu, cpu, limit := pct("gpu"), pct("cpu"), pct("cap"); {
	case cpu >= 35 && cpu >= gpu:
		out = append(out, Advice{ID: "cpu", Level: "buy", Info: info})
	case limit >= 50:
		out = append(out, Advice{ID: "none", Level: "ok", Info: info})
	case gpu >= 40:
		out = append(out, Advice{ID: "gpu", Level: "buy", Info: info})
	default:
		out = append(out, Advice{ID: "even", Level: "ok", Info: info})
	}
	return out
}
