package studio

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Trail is where the mouse was (from the recorder): T in source seconds,
// X/Y in source pixels, -1 when hidden.
type Trail struct {
	W, H int
	T    []float32
	X, Y []int16
}

// ZoomKey is the visible window at one moment, in source pixels.
type ZoomKey struct {
	T  float64 `json:"t"`
	X0 float64 `json:"x0"`
	Y0 float64 `json:"y0"`
	X1 float64 `json:"x1"`
	Y1 float64 `json:"y1"`
}

// ZoomPart is one zoomed stretch: the window every quarter second. The page
// shows the same path in the preview as the export uses.
type ZoomPart struct {
	From float64   `json:"from"`
	To   float64   `json:"to"`
	Keys []ZoomKey `json:"keys"`
}

const (
	zoomRamp = 0.45 // seconds to zoom in or out
	zoomStep = 0.25 // seconds between keys
)

func smoothstep(x float64) float64 {
	x = math.Min(math.Max(x, 0), 1)
	return x * x * (3 - 2*x)
}

// mergeRanges sorts the stretches and joins ones that touch.
func mergeRanges(rs []Range, gap float64) []Range {
	var out []Range
	sort.Slice(rs, func(i, j int) bool { return rs[i].From < rs[j].From })
	for _, r := range rs {
		if r.To-r.From < 0.3 {
			continue
		}
		if n := len(out); n > 0 && r.From <= out[n-1].To+gap {
			out[n-1].To = math.Max(out[n-1].To, r.To)
			continue
		}
		out = append(out, r)
	}
	return out
}

// at is where the mouse was at time t (ok=false when it was hidden or unknown).
func (tr *Trail) at(t float64) (float64, float64, bool) {
	i := sort.Search(len(tr.T), func(i int) bool { return float64(tr.T[i]) > t }) - 1
	if i < 0 || tr.X[i] < 0 {
		return 0, 0, false
	}
	return float64(tr.X[i]), float64(tr.Y[i]), true
}

// ZoomPath works out the window for every zoomed stretch: it zooms in
// smoothly, follows the mouse calmly (only when it nears the edge of the
// view), and zooms out at the end. Without a trail it zooms on the centre.
func ZoomPath(tr *Trail, regions []Range, level float64, w, h int, duration float64) []ZoomPart {
	var parts []ZoomPart
	W, H := float64(w), float64(h)
	for _, r := range mergeRanges(append([]Range(nil), regions...), 0.2) {
		r.From, r.To = math.Max(r.From, 0), math.Min(r.To, duration)
		if r.To-r.From < 0.3 {
			continue
		}
		ramp := math.Min(zoomRamp, (r.To-r.From)/3)
		cx, cy := W/2, H/2
		if tr != nil {
			if x, y, ok := tr.at(r.From + 0.2); ok {
				cx, cy = x, y
			}
		}
		part := ZoomPart{From: r.From, To: r.To}
		const dt = 1.0 / 30
		next := r.From
		for t := r.From; t <= r.To+1e-9; t += dt {
			z := 1 + (level-1)*smoothstep((t-r.From)/ramp)*smoothstep((r.To-t)/ramp)
			hw, hh := W/(2*z), H/(2*z)
			if tr != nil {
				if x, y, ok := tr.at(t); ok {
					// follow only when the mouse leaves the middle of the view
					dx, dy := x-cx, y-cy
					if math.Abs(dx) > hw*0.45 || math.Abs(dy) > hh*0.45 {
						k := 1 - math.Exp(-dt/0.28)
						cx += dx * k
						cy += dy * k
					}
				}
			}
			cxs := math.Min(math.Max(cx, hw), W-hw)
			cys := math.Min(math.Max(cy, hh), H-hh)
			if t >= next-1e-9 || t+dt > r.To {
				part.Keys = append(part.Keys, ZoomKey{T: t, X0: cxs - hw, Y0: cys - hh, X1: cxs + hw, Y1: cys + hh})
				next += zoomStep
			}
		}
		parts = append(parts, part)
	}
	return parts
}

// AutoZoomRegions finds the stretches where the mouse is in use (shown and
// moving), such as an inventory or a menu.
func AutoZoomRegions(tr *Trail, duration float64) []Range {
	if tr == nil {
		return nil
	}
	var rs []Range
	start := -1.0
	lastMove := -1.0
	px, py := -1.0, -1.0
	for i, t32 := range tr.T {
		t := float64(t32)
		x, y := float64(tr.X[i]), float64(tr.Y[i])
		visible := tr.X[i] >= 0
		if visible && px >= 0 && math.Hypot(x-px, y-py) > 4 {
			lastMove = t
			if start < 0 {
				start = t
			}
		}
		if start >= 0 && (!visible || t-lastMove > 1.5) {
			rs = append(rs, Range{From: start - 0.3, To: lastMove + 0.8})
			start = -1
		}
		if visible {
			px, py = x, y
		} else {
			px, py = -1, -1
		}
	}
	if start >= 0 {
		rs = append(rs, Range{From: start - 0.3, To: math.Min(lastMove+0.8, duration)})
	}
	var out []Range
	for _, r := range mergeRanges(rs, 1.0) {
		if r.To-r.From >= 1.2 {
			out = append(out, Range{From: math.Max(r.From, 0), To: math.Min(r.To, duration)})
		}
	}
	return out
}

// PerspectiveFilter is the FFmpeg filter that draws the zoom: the window at
// each moment (straight lines between keys) stretched to the whole frame.
// Outside the zoomed stretches the frames pass untouched.
func PerspectiveFilter(parts []ZoomPart, fps int) string {
	if len(parts) == 0 || fps <= 0 {
		return ""
	}
	T := fmt.Sprintf("((in-1)/%d)", fps)
	pw := func(get func(k ZoomKey) float64) string {
		var terms []string
		for _, p := range parts {
			for i := 0; i+1 < len(p.Keys); i++ {
				a, b := p.Keys[i], p.Keys[i+1]
				va, vb := get(a), get(b)
				span := b.T - a.T
				if span <= 0 {
					continue
				}
				terms = append(terms, fmt.Sprintf("gte(%s,%s)*lt(%s,%s)*(%s+(%s)*(%s-%s)/%s)",
					T, f3(a.T), T, f3(b.T), f2(va), f2(vb-va), T, f3(a.T), f3(span)))
			}
		}
		return strings.Join(terms, "+")
	}
	x0 := pw(func(k ZoomKey) float64 { return k.X0 })
	y0 := pw(func(k ZoomKey) float64 { return k.Y0 })
	x1 := pw(func(k ZoomKey) float64 { return k.X1 })
	y1 := pw(func(k ZoomKey) float64 { return k.Y1 })
	var en []string
	for _, p := range parts {
		if len(p.Keys) > 1 {
			en = append(en, fmt.Sprintf("between(t,%s,%s)", f3(p.Keys[0].T), f3(p.Keys[len(p.Keys)-1].T-0.001)))
		}
	}
	if len(en) == 0 {
		return ""
	}
	return fmt.Sprintf("perspective=x0='%s':y0='%s':x1='%s':y1='%s':x2='%s':y2='%s':x3='%s':y3='%s':interpolation=linear:eval=frame:enable='%s'",
		x0, y0, x1, y0, x0, y1, x1, y1, strings.Join(en, "+"))
}

func f2(v float64) string { return fmt.Sprintf("%.2f", v) }
