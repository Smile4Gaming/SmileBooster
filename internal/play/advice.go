package play

import "math"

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
