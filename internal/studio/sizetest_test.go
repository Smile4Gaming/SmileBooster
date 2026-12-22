package studio

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestFormatFrame(t *testing.T) {
	f, _ := ParseFormat(`{"ext":"mp4","w":1081,"h":1350,"fit":"fill","pct":60}`)
	if f.W != 1080 && f.W != 1082 || f.H != 1350 || f.Quality != 3 {
		t.Fatalf("%+v", f)
	}
	for _, c := range []struct {
		fit          string
		cw, ch, w, h int
	}{{"fill", 1920, 1080, 2400, 1350}, {"blur", 1920, 1080, 1080, 608}, {"bars", 1080, 1920, 760, 1350}, {"blur", 1080, 1350, 1080, 1350}} {
		g := Format{W: 1080, H: 1350, Fit: c.fit}
		if w, h := g.Inner(c.cw, c.ch); w != c.w || h != c.h {
			t.Errorf("%+v: %d x %d", c, w, h)
		}
	}
	if f, _ := ParseFormat(`{"ext":"mp4","vcodec":"h264","w":7680,"h":4320}`); f.VCodec != "hevc" {
		t.Fatal(f.VCodec)
	}
	if a := strings.Join((&Format{VCodec: "h264", Quality: 4, Pct: 62, Speed: "best"}).VideoArgs("h264_nvenc", 60, 1080, false, 10), " "); !strings.Contains(a, "-cq 22 ") || !strings.Contains(a, "p7") {
		t.Fatal(a)
	}
}

// the owner's own frame, and the size told before saving against the real one
func TestOwnSizeAndTest(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	info := Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30, Tracks: []string{"Game", "Mic"}, Kinds: []string{"game", "mic"}}
	for i, js := range []string{
		`{"ext":"mp4","vcodec":"h264","w":360,"h":640,"fit":"blur"}`, `{"ext":"mp4","vcodec":"h264","w":480,"h":480,"fit":"fill","pos":20}`,
		`{"ext":"mov","vcodec":"prores","w":400,"h":500,"fit":"bars","acodec":"pcm16"}`, `{"ext":"gif","w":200,"h":300,"fit":"blur"}`, `{"ext":"webm","w":640,"h":360,"pct":40}`,
	} {
		for _, vert := range []bool{false, true} {
			f, _ := ParseFormat(js)
			p := New(info)
			p.Segments = []Segment{{ID: "a", In: 0, Out: 3, Speed: 1}, {ID: "b", In: 4, Out: 7.5, Speed: 2}}
			p.Vertical.On, p.Vertical.Layout = vert, "blur"
			cw, ch := 640, 360
			if vert {
				cw, ch = 1080, 1920
			}
			w, h := f.Inner(cw, ch)
			o := testOpts(dir, w, h)
			o.FPS, o.Format, o.Encoder, o.Out = 30, f, "libx264", filepath.Join(dir, "own."+f.Ext)
			if f.Ext == "gif" {
				o.FPS = 15
			}
			args, err := BuildExport(p, o, nil)
			if err != nil {
				t.Fatal(err)
			}
			run(t, args...)
			_, st := probe(t, o.Out)
			if !strings.Contains(st, "width="+strconv.Itoa(f.W)) || !strings.Contains(st, "height="+strconv.Itoa(f.H)) {
				t.Errorf("%d %v: want %dx%d\n%s", i, vert, f.W, f.H, st)
			}
			real, _ := os.Stat(o.Out)
			o.Out = filepath.Join(dir, "part."+f.Ext)
			args, length := BuildSizeTest(p, o)
			run(t, args...)
			part, _ := os.Stat(o.Out)
			got, want := WholeMB(part.Size(), length, p, f), float64(real.Size())/(1<<20)
			t.Logf("%d %v: told %.2f MB, is %.2f MB (%.1f s tried)", i, vert, got, want, length)
			if math.Abs(got-want) > want*0.25+0.05 {
				t.Errorf("%d %v: told %.2f MB, is %.2f MB", i, vert, got, want)
			}
		}
	}
}
