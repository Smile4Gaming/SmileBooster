package studio

import (
	"math"
	"math/rand"
	"testing"
)

func TestWordTimes(t *testing.T) {
	js := []byte("{\"transcription\":[{\"offsets\":{\"from\":1000,\"to\":3000},\"text\":\" x\",\"tokens\":[" +
		"{\"text\":\"[_BEG_]\",\"offsets\":{\"from\":1000,\"to\":1000}}," +
		"{\"text\":\" \xd9\",\"offsets\":{\"from\":1000,\"to\":1200}},{\"text\":\"\x87\",\"offsets\":{\"from\":1200,\"to\":1400}}," +
		"{\"text\":\" \xd8\xa8\",\"offsets\":{\"from\":1500,\"to\":1900}},{\"text\":\".\",\"offsets\":{\"from\":1900,\"to\":1950}}," +
		"{\"text\":\" c\",\"offsets\":{\"from\":2200,\"to\":2500}},{\"text\":\"[_TT_150]\",\"offsets\":{\"from\":3000,\"to\":3000}}]}]}")
	w := ParseWordTimes(js)
	if len(w) != 1 || len(w[0].Words) != 3 || w[0].Words[1] != 1.5 {
		t.Fatalf("%+v", w)
	}
	lines := []Caption{{From: 1, To: 3, Text: "هلا ب. c"}, {From: 5, To: 6, Text: "no times"}}
	AddWords(lines, w)
	if len(lines[0].Words) != 3 || lines[0].Words[2] != 1.2 || lines[1].Words != nil {
		t.Fatalf("%+v", lines)
	}
	// through a cut and a faster piece, words keep to what is said
	p := &Project{Duration: 10, Segments: []Segment{{ID: "a", In: 0.5, Out: 10, Speed: 2}}}
	out := p.CaptionsToOutput(lines)
	if len(out[0].Words) != 3 || math.Abs(out[0].From-0.25) > 1e-6 || math.Abs(out[0].Words[2]-0.6) > 1e-6 {
		t.Fatalf("%+v", out)
	}
	if c := cleanCaptions([]Caption{{From: 0, To: 2, Text: "لا لا لا لا لا", Words: []float64{0, .1, .2, .3, .4}}}, "", nil); c[0].Words != nil {
		t.Fatalf("words of a changed line should go: %+v", c)
	}
}

func TestFindBeats(t *testing.T) {
	for _, bpm := range []float64{84, 100, 112, 128, 150} {
		r := rand.New(rand.NewSource(int64(bpm)))
		const secs = 40
		x := make([]float32, secs*BeatRate)
		first, step := 0.7, 60/bpm
		put := func(at, f, amp, dur float64, noise bool) {
			for i := 0; i < int(dur*BeatRate); i++ {
				k := int(at*BeatRate) + i
				if k >= len(x) {
					return
				}
				tt := float64(i) / BeatRate
				v := math.Sin(2 * math.Pi * f * tt)
				if noise {
					v = r.Float64()*2 - 1
				}
				x[k] += float32(amp * v * math.Exp(-tt*6/dur))
			}
		}
		n := 0
		for at := first; at < secs-1; at += step {
			amp := 0.35
			if n%4 == 0 {
				amp = 0.9
			}
			put(at, 60, amp, 0.2, false)
			if n%2 == 1 {
				put(at, 0, 0.3, 0.1, true)
			}
			put(at+step/2, 0, 0.12, 0.04, true) // hats between the beats
			put(at, 220*math.Pow(2, float64(n%5)/12), 0.12, step, false)
			n++
		}
		for i := range x {
			x[i] += float32((r.Float64()*2 - 1) * 0.01)
		}
		got := FindBeats(x)
		if math.Abs(got.BPM-bpm) > 1.5 {
			t.Fatalf("%v: found %v", bpm, got.BPM)
		}
		bad, sum := 0, 0.0
		for _, b := range got.Beats {
			k := math.Round((b - first) / step)
			d := b - first - k*step
			sum += d
			if math.Abs(d) > 0.035 {
				bad++
			}
		}
		t.Logf("%v: %v beats, off %.1f ms", bpm, len(got.Beats), sum/float64(len(got.Beats))*1000)
		if bad > 1 || len(got.Beats) < n-3 || math.Abs(sum/float64(len(got.Beats))) > 0.012 {
			t.Fatalf("%v: %d of %d beats off, first %v", bpm, bad, len(got.Beats), got.Beats[:4])
		}
		if k := int(math.Round((got.Beats[got.Down] - first) / step)); k%4 != 0 {
			t.Errorf("%v: strong beat is number %d", bpm, k)
		}
	}
	if b := FindBeats(make([]float32, 20*BeatRate)); len(b.Beats) != 0 {
		t.Fatal("silence has no beat")
	}
}

func TestDropUnsure(t *testing.T) {
	js := []byte(`{"transcription":[{"offsets":{"from":0,"to":3000},"tokens":[{"text":" one","p":0.9,"offsets":{"from":0,"to":1}},{"text":",","p":0.1,"offsets":{"from":1,"to":2}},` +
		`{"text":" tw","p":0.2,"offsets":{"from":500,"to":600}},{"text":"o","p":0.4,"offsets":{"from":600,"to":700}},{"text":" three","p":0.95,"offsets":{"from":900,"to":999}},{"text":" four","p":0.9,"offsets":{"from":1200,"to":1300}}]},` +
		`{"offsets":{"from":3000,"to":5000},"tokens":[{"text":" bad","p":0.2,"offsets":{"from":3000,"to":3100}},{"text":" luck","p":0.6,"offsets":{"from":3500,"to":3600}}]}]}`)
	lines := []Caption{{From: 0, To: 3, Text: "one, two three four"}, {From: 3, To: 5, Text: "bad luck"}, {From: 6, To: 7, Text: "no word list"}}
	AddWords(lines, ParseWordTimes(js))
	out, left := dropUnsure(lines, nil, "")
	if left != 2 || len(out) != 3 || out[0].Text != "one, … three four" || len(out[0].Words) != 4 || out[1].Text != "… luck" || out[2].Text != "no word list" {
		t.Fatalf("%d %+v", left, out)
	}
	// an older program that doesn't say how sure it is: everything stays
	lines = []Caption{{From: 0, To: 1, Text: "hi"}}
	AddWords(lines, ParseWordTimes([]byte(`{"transcription":[{"offsets":{"from":0,"to":1000},"tokens":[{"text":" hi","offsets":{"from":0,"to":9}}]}]}`)))
	if out, left := dropUnsure(lines, nil, ""); left != 0 || len(out) != 1 || len(out[0].Words) != 1 {
		t.Fatalf("%d %+v", left, out)
	}
}

func TestTwoListeners(t *testing.T) {
	sure := func(n int, p float64) []float64 {
		o := make([]float64, n)
		for i := range o {
			o[i] = p
		}
		return o
	}
	at := func(n int) []float64 {
		o := make([]float64, n)
		for i := range o {
			o[i] = float64(i) * 0.4
		}
		return o
	}
	lines := []Caption{
		{From: 0, To: 3, Text: "شوفوا شنو صار بالبيت، يلا", Words: at(5), sure: sure(5, 0.9)},
		{From: 4, To: 6, Text: "الثانية هنيسة ويدليت داتا", Words: at(4), sure: sure(4, 0.8)},
		{From: 7, To: 9, Text: "رحنا عند سمايل اليوم", Words: at(4), sure: sure(4, 0.9)},
		{From: 10, To: 11, Text: "جذي زين", Words: at(2), sure: sure(2, 0.999)},
	}
	second := []Caption{{From: 0.2, To: 3, Text: "شوفو شنو صاير بالليل يلا"}, {From: 4, To: 6, Text: "الثانيه كانت بدون بيانات"},
		{From: 7, To: 9, Text: "رحنا عند إسماعيل اليوم"}, {From: 10, To: 11, Text: "هكذا جيد"}}
	out, left := dropUnsure(lines, second, "سمايل، تاركوف")
	if len(out) != 3 || out[0].Text != "شوفوا شنو صار … يلا" || out[1].Text != "رحنا عند سمايل اليوم" || out[2].Text != "جذي زين" || left != 5 {
		t.Fatalf("%d %+v", left, out)
	}
	if out, left := dropUnsure(lines, nil, ""); left != 0 || len(out) != 4 {
		t.Fatalf("%d %+v", left, out)
	}
	if likeWords("abcd", "abcd") != 1 || likeWords("abcd", "xy") != 0 || likeWords("", "a") != 0 {
		t.Fatal("likeWords")
	}
}
