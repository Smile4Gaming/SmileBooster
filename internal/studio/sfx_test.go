package studio

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestSFX(t *testing.T) {
	list, err := MakeSFX(t.TempDir())
	if err != nil || len(list) < 20 {
		t.Fatalf("%v %d", err, len(list))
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
