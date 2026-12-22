package studio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBumper(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	run(t, "-v", "error", "-f", "lavfi", "-i", "color=c=0xff1f3d:s=640x360:r=30:d=1", "-q:v", "2", filepath.Join(dir, "b_%05d.jpg"))
	snd := filepath.Join(dir, "tone.wav")
	run(t, "-v", "error", "-f", "lavfi", "-i", "sine=f=440:d=5", snd)
	for _, sounds := range [][]BumperSound{nil, {{File: snd, At: 0.2, Vol: 1}, {File: snd, At: 0.5, Vol: 0.4}, {File: snd, At: 9, Vol: 1}}} {
		b := Bumper{Kind: "intro", FPS: 30, Frames: 30, H: 360, Sounds: sounds}
		if !b.Check() || len(b.Sounds) > 2 {
			t.Fatalf("check: %+v", b)
		}
		out := filepath.Join(dir, fmt.Sprintf("out%d.mp4", len(sounds)))
		run(t, b.Args(dir, out, []string{"-c:v", "libx264", "-preset", "ultrafast"})...)
		log := run(t, "-i", out, "-af", "volumedetect", "-f", "null", "-")
		pr := ParseProbe(strings.Split(log, "Output #0")[0])
		if pr.Width != 640 || len(pr.Audio) != 1 || pr.Duration < 0.95 || pr.Duration > 1.1 {
			t.Fatalf("probe: %+v", pr)
		}
		if silent := strings.Contains(log, "max_volume: -91"); silent != (len(sounds) == 0) {
			t.Fatalf("sound: %v\n%s", silent, log)
		}
		px := filepath.Join(dir, "px.rgb")
		run(t, "-v", "error", "-y", "-ss", "0.5", "-i", out, "-frames:v", "1", "-vf", "crop=2:2,format=rgb24", "-f", "rawvideo", px)
		c, _ := os.ReadFile(px)
		for i, want := range []int{255, 31, 61} { // the colour is the one that was drawn
			if d := int(c[i]) - want; d < -8 || d > 8 {
				t.Fatalf("colour %v", c[:3])
			}
		}
	}
	for _, bad := range []Bumper{{FPS: 30}, {FPS: 0, Frames: 60}, {FPS: 60, Frames: 99999}} {
		if bad.Check() {
			t.Fatalf("should not pass: %+v", bad)
		}
	}
}
