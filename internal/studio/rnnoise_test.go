package studio

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestFilterPath(t *testing.T) {
	if got := FilterPath(`C:\Users\Hussain\AppData\Local\SmileBooster\models\rnnoise-bd.rnnn`); got != `'C\:/Users/Hussain/AppData/Local/SmileBooster/models/rnnoise-bd.rnnn'` {
		t.Fatal(got)
	}
}

// the AI noise removal takes a steady hiss out of a voice and keeps the voice
func TestAINoiseRemoval(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	// a folder with a colon in its name: the path must survive FFmpeg's option parsing (like C:)
	if err := SetupRNNModel(filepath.Join(dir, "a:b", "models")); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(RNNModel); err != nil || st.Size() < 200000 {
		t.Fatalf("model not written: %v", err)
	}
	defer func() { RNNModel = "" }()
	// a "voice" (tone bursts) with a steady fan-like noise all the time
	in := filepath.Join(dir, "noisy.wav")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "aevalsrc='0.4*sin(2*PI*220*t)*between(mod(t,2),0,1)':d=6:s=48000",
		"-f", "lavfi", "-i", "anoisesrc=d=6:c=brown:a=0.08:r=48000", "-filter_complex", "[0][1]amix=inputs=2:normalize=0", in)
	if c := FxChain(&AudioFx{AI: 100}); !strings.Contains(c, "arnndn=m=") {
		t.Fatalf("chain: %s", c)
	}
	out := filepath.Join(dir, "clean.wav")
	run(t, "-v", "error", "-y", "-i", in, "-af", FxChain(&AudioFx{AI: 100}), out)
	quiet := func(f string) float64 { // level in the pauses (1.2..1.8 s, 3.2..3.8 s): only noise there
		l := run(t, "-hide_banner", "-i", f, "-af", "aselect='between(mod(t,2),1.2,1.8)',volumedetect", "-f", "null", "-")
		m := regexp.MustCompile(`mean_volume: (-?[\d.]+) dB`).FindStringSubmatch(l)
		if m == nil {
			t.Fatalf("no level:\n%s", l)
		}
		v, _ := strconv.ParseFloat(m[1], 64)
		return v
	}
	before, after := quiet(in), quiet(out)
	t.Logf("noise in the pauses: %.1f dB before, %.1f dB after", before, after)
	if after > before-10 {
		t.Fatalf("noise not removed: %.1f dB before, %.1f dB after", before, after)
	}
	// without the model nothing breaks: the AI step is skipped
	RNNModel = ""
	if c := FxChain(&AudioFx{AI: 100}); strings.Contains(c, "arnndn") {
		t.Fatalf("chain without a model: %s", c)
	}
}
