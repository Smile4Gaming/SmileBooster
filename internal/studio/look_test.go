package studio

import (
	"bytes"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSheet(t *testing.T) {
	if sheetCount(5) != 12 || sheetCount(666) != 333 || sheetCount(9999) != 600 {
		t.Fatal("count")
	}
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	d := t.TempDir()
	in := filepath.Join(d, "in.mp4")
	if o, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=320x180:r=30:d=200", "-c:v", "mpeg4", "-g", "250", in).CombinedOutput(); err != nil {
		t.Skipf("%v %s", err, o)
	}
	for _, all := range []bool{false, true} {
		out, n := filepath.Join(d, "o.jpg"), sheetCount(200)
		began := time.Now()
		if o, err := exec.Command(ff, sheetArgs(in, out, 200, n, sheetCols, all)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, o)
		}
		b, _ := os.ReadFile(out)
		im, err := jpeg.DecodeConfig(bytes.NewReader(b))
		if err != nil || im.Width != 6400 || im.Height != 270 {
			t.Fatalf("%v %+v", err, im)
		}
		t.Log(all, time.Since(began))
	}
}

func TestLoudness(t *testing.T) {
	raw := make([]byte, 240)
	raw[80], raw[81] = 0x00, 0x80 // -32768
	if got := loudness(raw); len(got) != 3 || got[0] != 0 || got[1] != 255 || got[2] != 0 {
		t.Fatal(got)
	}
	if plainTitle("Mainconcept MP4 Sound Media Handler") != "" || plainTitle("Mic") != "Mic" {
		t.Fatal("title")
	}
}
