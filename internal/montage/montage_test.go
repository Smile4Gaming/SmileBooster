package montage

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestScan(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.mp4", "صورة.JPG", "song.mp3", "file.pdf", "noext", "raw.mp4", "sub/b.mov", "1/2/3/deep.mp4", "1/2/3/4/too deep.mp4",
		"desktop.ini", "x.crdownload", "x.recording-2.mkv", "~$doc.docx", ".git/c.mp4", "$RECYCLE.BIN/d.mp4"} {
		p := filepath.Join(dir, f)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	items, more := Scan([]string{dir, filepath.Join(dir, "sub"), filepath.Join(dir, "gone")}, func(f string) bool { return filepath.Base(f) == "raw.mp4" })
	var got []string
	for _, i := range items {
		got = append(got, filepath.Base(i.File)+":"+i.Kind)
		if i.Size != 5 || i.Date == "" || i.Title == "" {
			t.Errorf("%+v", i)
		}
	}
	sort.Strings(got)
	if s := strings.Join(got, " "); more || s != "a.mp4:video b.mov:video deep.mp4:video file.pdf:other noext:other song.mp3:audio صورة.JPG:image" {
		t.Errorf("%v %s", more, s)
	}
}

func TestReadInfo(t *testing.T) {
	log := "  Duration: 01:02:03.50, start: 0.000000, bitrate: 1 kb/s\n  Stream #0:0[0x1](und): Video: hevc (Main) (hvc1 / 0x31637668), yuv420p(tv, bt709), 1920x1080 [SAR 1:1 DAR 16:9], 60 fps\n"
	if d, w, h := ReadInfo(log); d != 3723.5 || w != 1920 || h != 1080 {
		t.Error(d, w, h)
	}
	if _, w, h := ReadInfo(log + "      displaymatrix: rotation of -90.00 degrees\n"); w != 1080 || h != 1920 {
		t.Error("turned", w, h)
	}
	if d, w, _ := ReadInfo("Duration: N/A\n Stream #0:0: Video: mjpeg, yuvj420p, 800x600"); d != 0 || w != 800 {
		t.Error("picture", d, w)
	}
}
