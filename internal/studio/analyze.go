package studio

import (
	"bufio"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	silStart  = regexp.MustCompile(`silence_start: (-?[0-9.]+)`)
	silEnd    = regexp.MustCompile(`silence_end: (-?[0-9.]+)`)
	freezeSt  = regexp.MustCompile(`freeze_start: (-?[0-9.]+)`)
	freezeEnd = regexp.MustCompile(`freeze_end: (-?[0-9.]+)`)
)

// ParseDetect reads FFmpeg's silencedetect or freezedetect lines and returns
// the quiet (or still) stretches. A stretch still open at the end runs to
// duration.
func ParseDetect(log string, duration float64, freeze bool) []Range {
	st, en := silStart, silEnd
	if freeze {
		st, en = freezeSt, freezeEnd
	}
	var out []Range
	open := -1.0
	sc := bufio.NewScanner(strings.NewReader(log))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if m := st.FindStringSubmatch(line); m != nil {
			open, _ = strconv.ParseFloat(m[1], 64)
			open = math.Max(open, 0)
		}
		if m := en.FindStringSubmatch(line); m != nil && open >= 0 {
			e, _ := strconv.ParseFloat(m[1], 64)
			out = append(out, Range{From: open, To: math.Min(e, duration)})
			open = -1
		}
	}
	if open >= 0 && duration > open {
		out = append(out, Range{From: open, To: duration})
	}
	return out
}

// intersect is the time both lists have in common.
func intersect(a, b []Range) []Range {
	var out []Range
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		lo, hi := math.Max(a[i].From, b[j].From), math.Min(a[i].To, b[j].To)
		if hi > lo {
			out = append(out, Range{From: lo, To: hi})
		}
		if a[i].To < b[j].To {
			i++
		} else {
			j++
		}
	}
	return out
}

// DeadTime picks what the silence remover cuts: quiet stretches (no talking)
// at least minLen long, and with still set also without movement. A little is
// kept on both sides so words are not clipped (less of it for short gaps).
func DeadTime(quiet, still []Range, needStill bool, minLen, keep, duration float64) []Range {
	sort.Slice(quiet, func(i, j int) bool { return quiet[i].From < quiet[j].From })
	sort.Slice(still, func(i, j int) bool { return still[i].From < still[j].From })
	base := quiet
	if needStill {
		base = intersect(quiet, still)
	}
	var out []Range
	keep = math.Min(keep, minLen/5)
	for _, r := range base {
		if r.To-r.From < minLen-0.001 {
			continue
		}
		if r.From > 0.05 { // the very start and end need no room
			r.From += keep
		}
		if r.To < duration-0.05 {
			r.To -= keep
		}
		if r.To-r.From >= 0.04 {
			out = append(out, r)
		}
	}
	return out
}

// CutOut removes the given stretches from the pieces (a piece may split in two).
func (p *Project) CutOut(cuts []Range) int {
	removed := 0
	for _, c := range cuts {
		var segs []Segment
		carry := 0.0 // the gap before a piece removed whole stays before the next one
		for _, s := range p.Segments {
			s.Gap += carry
			carry = 0
			if s.Src != "" || c.To <= s.In || c.From >= s.Out { // cuts are times in the opened clip only
				segs = append(segs, s)
				continue
			}
			removed++
			if c.From-s.In < 0.1 && s.Out-c.To < 0.1 {
				carry = s.Gap
				continue
			}
			first := false
			if c.From-s.In >= 0.1 {
				a := s
				a.Out = c.From
				if s.Out-c.To >= 0.1 { // the fade out belongs to the part after the cut
					a.FadeOut = 0
				}
				segs = append(segs, a)
				first = true
			}
			if s.Out-c.To >= 0.1 {
				b := s
				b.In = c.To
				b.ID = s.ID + "b" + strconv.Itoa(len(segs))
				if first { // right after the first part; otherwise it keeps the gap before the piece
					b.Gap = 0
					b.Trans = nil
					b.FadeIn = 0
				}
				segs = append(segs, b)
			}
		}
		p.Segments = segs
	}
	p.Normalize()
	return removed
}

// ---------------------------------------------------------------- captions

var srtTime = regexp.MustCompile(`(\d+):(\d+):(\d+)[,.](\d+)\s*-->\s*(\d+):(\d+):(\d+)[,.](\d+)`)

func hms(h, m, s, ms string) float64 {
	a, _ := strconv.Atoi(h)
	b, _ := strconv.Atoi(m)
	c, _ := strconv.Atoi(s)
	d, _ := strconv.Atoi(ms)
	return float64(a*3600+b*60+c) + float64(d)/math.Pow(10, float64(len(ms)))
}

// ParseSRT reads subtitle lines (times as in the file).
func ParseSRT(text string) []Caption {
	var out []Caption
	blocks := regexp.MustCompile(`\r?\n\s*\r?\n`).Split(strings.TrimSpace(text), -1)
	for _, b := range blocks {
		lines := strings.Split(strings.ReplaceAll(b, "\r", ""), "\n")
		for i, l := range lines {
			m := srtTime.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			txt := strings.TrimSpace(strings.Join(lines[i+1:], " "))
			if txt != "" {
				out = append(out, Caption{From: hms(m[1], m[2], m[3], m[4]), To: hms(m[5], m[6], m[7], m[8]), Text: txt})
			}
			break
		}
	}
	return out
}

// CaptionsToOutput moves captions made from the source (whole clip) to the
// final video: lines in cut parts are dropped, others follow the pieces.
func (p *Project) CaptionsToOutput(src []Caption) []Caption {
	var out []Caption
	for _, c := range src {
		mid := (c.From + c.To) / 2
		if _, ok := p.ToOutput(mid); !ok {
			continue
		}
		a, okA := p.ToOutput(c.From)
		b, okB := p.ToOutput(math.Max(c.To-0.01, c.From))
		if !okA {
			a, _ = p.ToOutput(mid)
		}
		if !okB || b <= a {
			b, _ = p.ToOutput(mid)
			b += 0.8
		}
		if n := len(out); n > 0 && a < out[n-1].To {
			out[n-1].To = a
		}
		d := Caption{From: a, To: b, Text: c.Text}
		if len(c.Words) > 0 {
			w := make([]float64, len(c.Words))
			last := a
			for i, t := range c.Words {
				if o, ok := p.ToOutput(c.From + t); ok && o >= last && o <= b {
					last = o
				}
				w[i] = last
			}
			d.Words = cleanWords(w, a, b)
		}
		out = append(out, d)
	}
	return out
}
