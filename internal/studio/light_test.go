package studio

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLightRoom(t *testing.T) {
	if LightRoom(6e9, 3600) || !LightRoom(20e9, 3600) || LightRoom(4e9, 10) {
		t.Fatal("wrong answer about the disk's room")
	}
}

func TestLightArgs(t *testing.T) {
	if s := strings.Join(LightArgs("a", "b", "h264_nvenc", false, true), " "); !strings.Contains(s, "scale_cuda") || !strings.Contains(s, "-an") {
		t.Fatal(s)
	}
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	d := t.TempDir()
	in, out := filepath.Join(d, "in.mp4"), filepath.Join(d, "out.mp4")
	if b, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=1920x1080:r=60:d=1", "-c:v", "mpeg4", in).CombinedOutput(); err != nil {
		t.Skipf("%v %s", err, b)
	}
	if b, err := exec.Command(ff, LightArgs(in, out, "mpeg4", true, false)...).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	b, _ := exec.Command(ff, "-hide_banner", "-i", out).CombinedOutput()
	if p := ParseProbe(string(b)); p.Width != 1280 || p.Height != 720 || p.FPS != 60 {
		t.Fatalf("%+v", p)
	}
}
