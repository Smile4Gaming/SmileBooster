package recorder

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func testJPEG(t *testing.T, w, h int, seed int64) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewSource(seed))
	for i := range img.Pix {
		img.Pix[i] = byte(r.Intn(256)) // noise: plenty of 0xFF bytes in the data
	}
	img.Set(0, 0, color.White)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestJPEGSplitter(t *testing.T) {
	pics := [][]byte{testJPEG(t, 64, 36, 1), testJPEG(t, 320, 180, 2), testJPEG(t, 16, 16, 3)}
	stream := append([]byte{0x00, 0xFF, 0x12}, bytes.Join(pics, nil)...) // junk before the first picture
	for _, chunk := range []int{1, 7, 4096, len(stream)} {
		var got [][]byte
		s := &jpegSplitter{onFrame: func(f []byte) { got = append(got, f) }}
		for i := 0; i < len(stream); i += chunk {
			_, _ = s.Write(stream[i:min(i+chunk, len(stream))])
		}
		if len(got) != len(pics) {
			t.Fatalf("chunk %d: %d pictures, want %d", chunk, len(got), len(pics))
		}
		for i := range pics {
			if !bytes.Equal(got[i], pics[i]) {
				t.Fatalf("chunk %d: picture %d differs (%d vs %d bytes)", chunk, i, len(got[i]), len(pics[i]))
			}
			if _, err := jpeg.Decode(bytes.NewReader(got[i])); err != nil {
				t.Fatalf("chunk %d: picture %d: %v", chunk, i, err)
			}
		}
		if len(s.buf) != 0 {
			t.Errorf("chunk %d: %d bytes left", chunk, len(s.buf))
		}
	}
}

func TestPreviewSize(t *testing.T) {
	for _, c := range []struct{ w, h, pw, ph int }{
		{2560, 1440, 960, 540}, {1920, 1080, 960, 540}, {3440, 1440, 960, 400}, {800, 600, 800, 600}, {0, 0, 960, 540},
	} {
		if pw, ph := PreviewSize(c.w, c.h); pw != c.pw || ph != c.ph {
			t.Errorf("%dx%d: %dx%d, want %dx%d", c.w, c.h, pw, ph, c.pw, c.ph)
		}
	}
}

func TestPreviewRate(t *testing.T) {
	for fps, want := range map[int]int{24: 30, 30: 30, 60: 60, 120: 60, 144: 60} {
		if got := PreviewRate(fps); got != want {
			t.Errorf("%d: %d, want %d", fps, got, want)
		}
	}
}

func TestPreviewArgs(t *testing.T) {
	a := strings.Join(PreviewArgs(1, 2560, 1440, 30, true, nil), " ")
	for _, want := range []string{"ddagrab=output_idx=1:framerate=30:draw_mouse=1:dup_frames=0",
		"[0:v]hwdownload,format=bgra,scale=960:540:flags=bilinear,format=yuvj420p[v]", "-c:v mjpeg", "-f image2pipe pipe:1"} {
		if !strings.Contains(a, want) {
			t.Errorf("missing %q in %s", want, a)
		}
	}
	if strings.Contains(a, "dshow") {
		t.Error("no camera asked")
	}
	x, y, w, h := CamRect("br", 25, 960, 540)
	a = strings.Join(PreviewArgs(0, 2560, 1440, 60, false, &CamIn{Device: "OBS Virtual Camera", X: x, Y: y, W: w, H: h}), " ")
	for _, want := range []string{"framerate=60:draw_mouse=0:dup_frames=1", "-f dshow -rtbufsize 64M -i video=OBS Virtual Camera",
		"[1:v]scale=240:134:force_original_aspect_ratio=increase,crop=240:134[c]", "[s][c]overlay=702:388:"} {
		if !strings.Contains(a, want) {
			t.Errorf("missing %q in %s", want, a)
		}
	}
}

// TestPreviewGraph runs the preview's picture chain with FFmpeg (a test
// pattern stands in for the screen and the camera) and reads the pictures back.
func TestPreviewGraph(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	x, y, w, h := CamRect("br", 25, 960, 540)
	args := PreviewArgs(0, 2560, 1440, 30, true, &CamIn{Device: "x", X: x, Y: y, W: w, H: h})
	// swap the Windows-only inputs for test patterns (made faster than real
	// time, so they keep their own clock instead of the wall clock)
	var out []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-use_wallclock_as_timestamps":
			i++
		case args[i] == "lavfi" && strings.HasPrefix(args[i+2], "ddagrab="):
			out = append(out, "lavfi", "-i", "testsrc2=s=2560x1440:r=30:d=1,format=bgra")
			i += 2
		case args[i] == "dshow":
			out = append(out, "lavfi", "-i", "testsrc=s=1280x720:r=30:d=1")
			i += 4
		default:
			out = append(out, args[i])
		}
	}
	// the test pattern is already in memory: no graphics-card download
	for i := range out {
		out[i] = strings.Replace(out[i], "[0:v]hwdownload,format=bgra,", "[0:v]format=bgra,", 1)
	}
	cmd := exec.Command(ff, out...)
	cmd.Stderr = os.Stderr
	var n int
	var last []byte
	s := &jpegSplitter{onFrame: func(f []byte) { n++; last = f }}
	cmd.Stdout = s
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, strings.Join(out, " "))
	}
	if n < 20 {
		t.Fatalf("%d pictures from one second", n)
	}
	img, err := jpeg.Decode(bytes.NewReader(last))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 960 || b.Dy() != 540 {
		t.Fatalf("size %v", b)
	}
}
