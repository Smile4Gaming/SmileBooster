package studio

import (
	"encoding/binary"
	"io"
	"math"
	"os"
	"strings"
	"unicode"
)

// CapOpts are the choices for writing captions.
type CapOpts struct {
	Model string      `json:"model"` // Arabic: "gulf" (dialect model) | "normal"
	Words string      `json:"words"` // names and words to spell right, comma separated
	Fixes [][2]string `json:"fixes"` // wrong word → right word, applied after writing
	All   bool        `json:"all"`   // write the words it isn't sure of too
}

// gulfSample is said to Whisper before it starts, so it keeps writing in
// Kuwaiti/Gulf spelling instead of turning the words into formal Arabic.
const gulfSample = "هلا والله شلونكم؟ إي والله وايد حلوة، شوفوا شنو صار، جذي مو زين، ترا خلاص يلا تعال اهني بسرعة."

// capWordList splits the user's word list (commas, Arabic commas or lines).
func capWordList(words string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(words, func(r rune) bool { return r == ',' || r == '،' || r == '\n' || r == '\r' || r == ';' || r == '؛' }) {
		w = strings.Join(strings.Fields(w), " ")
		if w == "" || seen[strings.ToLower(w)] || len([]rune(w)) > 40 {
			continue
		}
		seen[strings.ToLower(w)] = true
		out = append(out, w)
		if len(out) == 40 {
			break
		}
	}
	return out
}

// capPrompt is the text given to Whisper first: the dialect sample (normal
// model, Arabic) and the user's words. The dialect model gets only the words,
// since it was trained without a lead-in.
func capPrompt(lang string, gulfModel bool, words string) string {
	var parts []string
	if lang == "ar" && !gulfModel {
		parts = append(parts, gulfSample)
	}
	if wl := capWordList(words); len(wl) > 0 {
		parts = append(parts, strings.Join(wl, "، ")+".")
	}
	s := []rune(strings.Join(parts, " "))
	if len(s) > 400 { // Whisper keeps about 220 tokens of lead-in
		s = s[:400]
	}
	return string(s)
}

// normCap makes text comparable: no diacritics or punctuation, one spelling
// for alef, ya and ta marbuta, lower case.
func normCap(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 0x064B && r <= 0x0652, r == 0x0640, r == 0x0670: // harakat, tatweel
			continue
		case r == 'أ' || r == 'إ' || r == 'آ':
			r = 'ا'
		case r == 'ى':
			r = 'ي'
		case r == 'ة':
			r = 'ه'
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		} else if unicode.IsSpace(r) {
			space = true
		}
	}
	return b.String()
}

// Lines Whisper makes up from silence or music (it learned them from
// subtitled videos). The first list is never real talk; the second can be,
// so those lines go only when the voice track is quiet there.
var (
	capJunk  = []string{"نانسي قنقر", "amaraorg", "subtitles by", "ترجمه نانسي", "سبتايتل", "مترجم من قبل"}
	capOutro = []string{"اشتركوا في القناه", "اشترك في القناه", "لا تنسوا الاشتراك", "لا تنسوا الاشتراك في القناه",
		"شكرا للمشاهده", "شكرا علي المشاهده", "شكرا لكم علي المشاهده", "شكرا لمشاهدتكم", "thanks for watching",
		"thank you for watching", "please subscribe", "موسيقي", "music"}
)

func hasAny(s string, list []string) bool {
	for _, j := range list {
		if strings.Contains(s, j) {
			return true
		}
	}
	return false
}

// bracketOnly is a line like "[موسيقى]" or "(تصفيق)" or "♪".
func bracketOnly(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return true
	}
	if strings.Trim(s, "♪♫🎵 .-*") == "" {
		return true
	}
	f, l := s[0], s[len(s)-1]
	return (f == '[' && l == ']') || (f == '(' && l == ')')
}

// squashRepeats cuts a word said over and over (Whisper loops) to three times.
func squashRepeats(s string) string {
	w := strings.Fields(s)
	var out []string
	run := 0
	for i, x := range w {
		if i > 0 && normCap(x) == normCap(w[i-1]) && normCap(x) != "" {
			run++
		} else {
			run = 1
		}
		if run <= 3 {
			out = append(out, x)
		}
	}
	return strings.Join(out, " ")
}

// cleanCaptions removes what Whisper made up: known filler lines, lines over
// silence, the lead-in coming back as text, and the same line on repeat.
// level gives the loudest moment (dBFS) of the voice track between two times,
// or 0 when it can't tell.
func cleanCaptions(lines []Caption, prompt string, level func(from, to float64) float64) []Caption {
	np := normCap(prompt)
	var out []Caption
	run := 0
	for _, c := range lines {
		t := strings.TrimSpace(c.Text)
		if bracketOnly(t) {
			continue
		}
		n := normCap(t)
		if n == "" || hasAny(n, capJunk) {
			continue
		}
		lvl := 0.0
		if level != nil {
			lvl = level(c.From, c.To)
		}
		if lvl < -50 { // nobody talking on the track here
			continue
		}
		if hasAny(n, capOutro) && lvl < -32 && len(strings.Fields(n)) <= 8 {
			continue
		}
		if np != "" && len(strings.Fields(n)) >= 6 && strings.Contains(np, n) { // long enough not to be a real greeting
			continue
		}
		t = squashRepeats(t)
		if k := len(out); k > 0 && normCap(out[k-1].Text) == normCap(t) {
			run++
			if len(strings.Fields(n)) >= 2 || run >= 2 {
				continue
			}
		} else {
			run = 0
		}
		if len(strings.Fields(t)) != len(c.Words) {
			c.Words = nil
		}
		c.Text = t
		out = append(out, c)
	}
	return out
}

// peakDB is the loudest 50 ms of 16 kHz mono 16-bit samples, in dBFS.
func peakDB(s []int16) float64 {
	const win = 800
	best := 0.0
	for i := 0; i < len(s); i += win {
		j := min(i+win, len(s))
		var sum float64
		for _, v := range s[i:j] {
			sum += float64(v) * float64(v)
		}
		if r := math.Sqrt(sum / float64(j-i)); r > best {
			best = r
		}
	}
	if best < 1 {
		return -96
	}
	return 20 * math.Log10(best/32768)
}

// wavLevel opens a 16 kHz mono 16-bit WAV and returns a function giving the
// loudest moment between two times (0 when the file can't be read).
func wavLevel(path string) (func(from, to float64) float64, func()) {
	f, err := os.Open(path)
	if err != nil {
		return nil, func() {}
	}
	// find the "data" chunk
	off, size := int64(12), int64(0)
	hdr := make([]byte, 8)
	for {
		if _, err := f.ReadAt(hdr, off); err != nil {
			f.Close()
			return nil, func() {}
		}
		n := int64(binary.LittleEndian.Uint32(hdr[4:]))
		if string(hdr[:4]) == "data" {
			off += 8
			size = n
			break
		}
		off += 8 + n + n%2
	}
	if st, err := f.Stat(); err == nil && (size == 0 || size > st.Size()-off) { // ffmpeg may leave the size open
		size = st.Size() - off
	}
	level := func(from, to float64) float64 {
		a, b := int64(math.Max(from, 0)*16000)*2, int64(to*16000)*2
		b = min(b, size)
		if b-a < 2 {
			return 0
		}
		buf := make([]byte, b-a)
		n, err := f.ReadAt(buf, off+a)
		if n < 2 || (err != nil && err != io.EOF) {
			return 0
		}
		s := make([]int16, n/2)
		for i := range s {
			s[i] = int16(binary.LittleEndian.Uint16(buf[i*2:]))
		}
		return peakDB(s)
	}
	return level, func() { f.Close() }
}
