package studio

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCapPrompt(t *testing.T) {
	p := capPrompt("ar", false, "سمايل، Tarkov, سمايل ,  أبو فهد\nكيل")
	if !strings.HasPrefix(p, gulfSample) || !strings.Contains(p, "سمايل، Tarkov، أبو فهد، كيل.") || strings.Count(p, "سمايل") != 1 {
		t.Fatalf("prompt: %q", p)
	}
	if p := capPrompt("ar", true, ""); p != "" {
		t.Fatalf("dialect model gets no sample: %q", p)
	}
	if p := capPrompt("en", false, "Tarkov"); p != "Tarkov." {
		t.Fatalf("english: %q", p)
	}
	if n := len([]rune(capPrompt("ar", false, strings.Repeat("كلمة طويلة شوي، ", 60)))); n > 400 {
		t.Fatalf("too long: %d", n)
	}
}

func TestCleanCaptions(t *testing.T) {
	loud := func(from, to float64) float64 {
		if from >= 100 {
			return -60 // silence on the voice track
		}
		if from >= 50 {
			return -40 // soft
		}
		return -15
	}
	in := []Caption{
		{From: 0, To: 2, Text: "هلا والله شلونكم"},
		{From: 2, To: 4, Text: "[موسيقى]"},
		{From: 4, To: 6, Text: "ترجمة نانسي قنقر"},
		{From: 6, To: 8, Text: "يلا يلا يلا يلا يلا يلا نكمل"},
		{From: 8, To: 10, Text: "شوفوا شنو صار، جذي مو زين، ترا خلاص"}, // the lead-in coming back
		{From: 10, To: 12, Text: "والله إنها حلوة"},
		{From: 12, To: 14, Text: "والله إنها حلوة"},
		{From: 14, To: 15, Text: "لا"},
		{From: 15, To: 16, Text: "لا"},
		{From: 16, To: 17, Text: "لا"},
		{From: 50, To: 52, Text: "اشتركوا في القناة"}, // soft: made up
		{From: 60, To: 62, Text: "شكراً للمشاهدة"},
		{From: 100, To: 102, Text: "كلام وهمي بالسكوت"},
	}
	out := cleanCaptions(in, capPrompt("ar", false, ""), loud)
	var got []string
	for _, c := range out {
		got = append(got, c.Text)
	}
	want := []string{"هلا والله شلونكم", "يلا يلا يلا نكمل", "والله إنها حلوة", "لا", "لا"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
	// said loudly, a real outro stays
	out = cleanCaptions([]Caption{{From: 0, To: 2, Text: "شكراً للمشاهدة، اشتركوا في القناة"}}, "", func(a, b float64) float64 { return -12 })
	if len(out) != 1 {
		t.Fatal("real outro removed")
	}
	// level unknown: nothing removed for being quiet
	if out := cleanCaptions([]Caption{{From: 0, To: 2, Text: "مرحبا"}}, "", nil); len(out) != 1 {
		t.Fatal("unknown level removed a line")
	}
}

func TestWavLevel(t *testing.T) {
	// 3 s: 1 s silence, 1 s tone at half scale, 1 s silence; with a LIST chunk like ffmpeg writes
	var pcm []byte
	for i := 0; i < 48000; i++ {
		v := 0.0
		if i >= 16000 && i < 32000 {
			v = 16384 * math.Sin(float64(i)*0.2)
		}
		pcm = binary.LittleEndian.AppendUint16(pcm, uint16(int16(v)))
	}
	var w []byte
	w = append(w, "RIFF"...)
	w = binary.LittleEndian.AppendUint32(w, 0)
	w = append(w, "WAVEfmt "...)
	w = binary.LittleEndian.AppendUint32(w, 16)
	w = binary.LittleEndian.AppendUint16(w, 1)
	w = binary.LittleEndian.AppendUint16(w, 1)
	w = binary.LittleEndian.AppendUint32(w, 16000)
	w = binary.LittleEndian.AppendUint32(w, 32000)
	w = binary.LittleEndian.AppendUint16(w, 2)
	w = binary.LittleEndian.AppendUint16(w, 16)
	w = append(w, "LIST"...)
	w = binary.LittleEndian.AppendUint32(w, 5)
	w = append(w, "abcde"...)
	w = append(w, 0)
	w = append(w, "data"...)
	w = binary.LittleEndian.AppendUint32(w, uint32(len(pcm)))
	w = append(w, pcm...)
	p := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(p, w, 0o644); err != nil {
		t.Fatal(err)
	}
	level, done := wavLevel(p)
	defer done()
	if level == nil {
		t.Fatal("no level")
	}
	if l := level(0, 0.9); l > -90 {
		t.Fatalf("silence: %.1f", l)
	}
	if l := level(0.5, 1.5); l < -12 || l > -6 { // half-scale sine ≈ -9 dBFS
		t.Fatalf("tone: %.1f", l)
	}
	if l := level(2.5, 9); l > -90 { // past the end is clipped
		t.Fatalf("end: %.1f", l)
	}
}
