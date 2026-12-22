package studio

import (
	"encoding/json"
	"math"
	"strings"
)

// WordLine is one line of Whisper's full JSON: when it is said and when each
// of its words starts (seconds in the clip).
type WordLine struct {
	From, To float64
	Words    []float64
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
				Text    string `json:"text"`
				Offsets span   `json:"offsets"`
			} `json:"tokens"`
		} `json:"transcription"`
	}
	if json.Unmarshal(b, &j) != nil {
		return nil
	}
	var out []WordLine
	for _, s := range j.Transcription {
		l := WordLine{From: s.Offsets.From / 1000, To: s.Offsets.To / 1000}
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
			}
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
