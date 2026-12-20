package studio

import (
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestSFX(t *testing.T) {
	dir := t.TempDir()
	list, err := MakeSFX(dir)
	if err != nil || len(list) < 150 {
		t.Fatalf("%v %d", err, len(list))
	}
	moods := map[string]int{}
	for _, s := range SFXList {
		moods[s.Mood]++
		if s.AR == "" || s.EN == "" {
			t.Fatalf("%s: no name", s.ID)
		}
		x := s.make(sfxRand(s.ID))
		if d := float64(len(x)) / sfxRate; d < 0.02 || d > 8 {
			t.Fatalf("%s: %.2f s", s.ID, d)
		}
		peak := 0.0
		for _, v := range x {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("%s: not a number", s.ID)
			}
			peak = math.Max(peak, math.Abs(v))
		}
		if peak < 0.01 {
			t.Fatalf("%s: silent", s.ID)
		}
	}
	for _, m := range []string{"ui", "game", "whoosh", "hit", "tension", "fun", "scifi", "sport", "nature", "music", "horror"} {
		if moods[m] < 6 {
			t.Fatalf("%s: only %d", m, moods[m])
		}
	}
	t.Logf("%d effects: %v", len(SFXList), moods)
	// made once: the second time the files are only read
	again, _ := MakeSFX(dir)
	if len(again) != len(list) || again[3]["len"] != list[3]["len"] {
		t.Fatal("second time")
	}
	seen := map[string]bool{}
	for _, s := range list {
		id := s["id"].(string)
		if seen[id] {
			t.Fatalf("twice: %s", id)
		}
		seen[id] = true
		b, _ := os.ReadFile(s["file"].(string))
		if len(b) < 1000 || s["len"].(float64) <= 0 {
			t.Fatalf("%s: empty", id)
		}
		if _, err := exec.LookPath("ffprobe"); err == nil {
			out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=sample_rate,channels", "-of", "csv=p=0", s["file"].(string)).CombinedOutput()
			if err != nil || !strings.Contains(string(out), "48000,1") {
				t.Fatalf("%s: %v %s", id, err, out)
			}
		}
	}
}
