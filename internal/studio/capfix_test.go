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
		{0, 2, "هلا والله شلونكم"},
		{2, 4, "[موسيقى]"},
		{4, 6, "ترجمة نانسي قنقر"},
		{6, 8, "يلا يلا يلا يلا يلا يلا نكمل"},
		{8, 10, "شوفوا شنو صار، جذي مو زين، ترا خلاص"}, // the lead-in coming back
		{10, 12, "والله إنها حلوة"},
		{12, 14, "والله إنها حلوة"},
		{14, 15, "لا"},
		{15, 16, "لا"},
		{16, 17, "لا"},
		{50, 52, "اشتركوا في القناة"}, // soft: made up
		{60, 62, "شكراً للمشاهدة"},
		{100, 102, "كلام وهمي بالسكوت"},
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
	out = cleanCaptions([]Caption{{0, 2, "شكراً للمشاهدة، اشتركوا في القناة"}}, "", func(a, b float64) float64 { return -12 })
	if len(out) != 1 {
		t.Fatal("real outro removed")
	}
	// level unknown: nothing removed for being quiet
	if out := cleanCaptions([]Caption{{0, 2, "مرحبا"}}, "", nil); len(out) != 1 {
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
