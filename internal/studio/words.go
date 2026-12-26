package studio

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
	"unicode"
)

// WordLine is one line of Whisper's full JSON: when it is said and when each
// of its words starts (seconds in the clip).
type WordLine struct {
	From, To float64
	Words    []float64
	Sure     []float64 // how sure Whisper is of each word's least sure piece (0–1); nil when it doesn't say
}

// ParseWordTimes reads the "-ojf" file. The pieces of a word can be broken
// letters (Arabic letters are cut between tokens), so only their times are
// used: a piece that starts with a space starts a word.
func ParseWordTimes(b []byte) []WordLine {
	type span struct {
		From float64 `json:"from"`
		To   float64 `json:"to"`
	}
	var j struct {
		Transcription []struct {
			Offsets span `json:"offsets"`
			Tokens  []struct {
				Text    string   `json:"text"`
				Offsets span     `json:"offsets"`
				P       *float64 `json:"p"`
			} `json:"tokens"`
		} `json:"transcription"`
	}
	if json.Unmarshal(b, &j) != nil {
		return nil
	}
	var out []WordLine
	for _, s := range j.Transcription {
		l := WordLine{From: s.Offsets.From / 1000, To: s.Offsets.To / 1000}
		var low []float64
		said := true
		for _, t := range s.Tokens {
			if strings.HasPrefix(t.Text, "[_") || t.Text == "" || strings.HasPrefix(t.Text, "<|") {
				continue
			}
			if len(l.Words) == 0 || strings.HasPrefix(t.Text, " ") {
				if strings.TrimSpace(t.Text) == "" { // the space came by itself: the next piece is the word
					if len(l.Words) == 0 {
						continue
					}
				}
				l.Words = append(l.Words, t.Offsets.From/1000)
				low = append(low, 1)
			}
			if t.P == nil {
				said = false
			} else if !punctOnly(t.Text) { // a comma it wasn't sure of says nothing about the word
				low[len(low)-1] = min(low[len(low)-1], *t.P)
			}
		}
		if said {
			l.Sure = low
		}
		out = append(out, l)
	}
	return out
}

// AddWords gives each line the start of its words, counted from the line's
// start, when the two lists agree on how many words it has.
func AddWords(lines []Caption, words []WordLine) {
	k := 0
	for i := range lines {
		c := &lines[i]
		for k < len(words) && words[k].From < c.From-0.05 {
			k++
		}
		if k >= len(words) || math.Abs(words[k].From-c.From) > 0.05 || len(words[k].Words) != len(strings.Fields(c.Text)) {
			continue
		}
		c.Words = cleanWords(words[k].Words, c.From, c.To)
		c.sure = words[k].Sure
	}
}

// cleanWords makes the starts count from the line's start and never go back.
func cleanWords(w []float64, from, to float64) []float64 {
	out := make([]float64, len(w))
	last := 0.0
	for i, t := range w {
		last = math.Max(last, math.Min(t-from, to-from))
		out[i] = math.Round(last*1000) / 1000
	}
	return out
}

func punctOnly(s string) bool {
	return strings.TrimFunc(s, func(r rune) bool { return r != unicode.ReplacementChar && !unicode.IsLetter(r) && !unicode.IsDigit(r) }) == ""
}

// A word whose least sure letters are below sureLow was guessed more than
// heard. Above sureHigh it stays even when the second listener wrote another.
// (Measured on real Arabic and English talk, clean and noisy: how sure Whisper
// says it is catches few mistakes; two models hearing the same word, most.)
const (
	sureLow   = 0.3
	sureHigh  = 0.99
	sameWord  = 0.8
	nearWords = 5.0 // seconds between the two models' times for a word
)

// likeWords is how alike two words are (0–1): the letters they share in order.
func likeWords(a, b string) float64 {
	x, y := []rune(a), []rune(b)
	if len(x) == 0 || len(y) == 0 {
		return 0
	}
	row := make([]int, len(y)+1)
	for _, p := range x {
		up := 0 // the row above, one to the left
		for j, q := range y {
			old := row[j+1]
			if p == q {
				row[j+1] = up + 1
			} else {
				row[j+1] = max(row[j+1], row[j])
			}
			up = old
		}
	}
	return 2 * float64(row[len(y)]) / float64(len(x)+len(y))
}

// timedWord is a word as it is compared, and about when it is said.
type timedWord struct {
	at   float64
	text string
}

func timedWords(lines []Caption) []timedWord {
	var out []timedWord
	for _, c := range lines {
		w := strings.Fields(c.Text)
		for i, x := range w {
			at := c.From + (c.To-c.From)*float64(i)/float64(len(w))
			if len(c.Words) == len(w) {
				at = c.From + c.Words[i]
			}
			out = append(out, timedWord{at, normCap(x)})
		}
	}
	return out
}

// bothHeard tells, for each word of a, whether b has it too: the longest run of
// the same words in the same order, each near the same time.
func bothHeard(a, b []timedWord) []bool {
	type pair struct{ i, j, prev int }
	var ps []pair
	var ends []int // ends[n] = the pair that closes the best chain of n+1 words
	from := 0
	for i, w := range a {
		for from < len(b) && b[from].at < w.at-3*nearWords { // times can step back a little
			from++
		}
		var js []int
		for j := from; j < len(b) && b[j].at < w.at+3*nearWords; j++ {
			if math.Abs(b[j].at-w.at) < nearWords && likeWords(w.text, b[j].text) >= sameWord {
				js = append(js, j)
			}
		}
		for k := len(js) - 1; k >= 0; k-- { // last first, so one word is used once
			n := sort.Search(len(ends), func(n int) bool { return ps[ends[n]].j >= js[k] })
			p := pair{i, js[k], -1}
			if n > 0 {
				p.prev = ends[n-1]
			}
			ps = append(ps, p)
			if n == len(ends) {
				ends = append(ends, len(ps)-1)
			} else {
				ends[n] = len(ps) - 1
			}
		}
	}
	out := make([]bool, len(a))
	if len(ends) > 0 {
		for k := ends[len(ends)-1]; k >= 0; k = ps[k].prev {
			out[ps[k].i] = true
		}
	}
	return out
}

// dropUnsure leaves out what wasn't heard well: a wrong word on the video is
// worse than a missing one. second is the same talk written by the other model
// (nil = there is none) and known are the user's own words. A doubtful word
// becomes "…", so the line can't quietly say something else; a line that is
// mostly doubtful goes. It also returns how many words were left out.
func dropUnsure(lines, second []Caption, known string) ([]Caption, int) {
	var both []bool
	if len(second) > 0 {
		both = bothHeard(timedWords(lines), timedWords(second))
	}
	mine := map[string]bool{}
	for _, w := range strings.Fields(strings.Join(capWordList(known), " ")) {
		mine[normCap(w)] = true
	}
	var out []Caption
	left, at := 0, 0
	for _, c := range lines {
		w := strings.Fields(c.Text)
		first := at
		at += len(w)
		if len(w) == 0 || len(c.sure) != len(w) || len(c.Words) != len(w) {
			out = append(out, c)
			continue
		}
		bad := make([]bool, len(w))
		n := 0
		for i, p := range c.sure {
			t := normCap(w[i])
			if t == "" || mine[t] {
				continue
			}
			if p < sureLow || (both != nil && !both[first+i] && p < sureHigh) {
				bad[i] = true
				n++
			}
		}
		if n*2 > len(w) {
			left += len(w)
			continue
		}
		if n > 0 {
			left += n
			var t []string
			var ws []float64
			for i, x := range w {
				if bad[i] {
					if x = "…"; len(t) > 0 && t[len(t)-1] == "…" {
						continue
					}
				}
				t, ws = append(t, x), append(ws, c.Words[i])
			}
			c.Text, c.Words = strings.Join(t, " "), ws
		}
		c.sure = nil
		out = append(out, c)
	}
	return out, left
}
