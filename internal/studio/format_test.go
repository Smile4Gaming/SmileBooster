package studio

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatFixes(t *testing.T) {
	f, ok := ParseFormat(`{"ext":"webm","vcodec":"h264","acodec":"aac","arate":44100,"quality":9,"fps":999}`)
	if !ok || f.VCodec != "vp9" || f.ACodec != "opus" || f.ARate != 48000 || f.Quality != 5 || f.FPS != 240 || f.Rate != "quality" {
		t.Fatalf("%+v", f)
	}
	if f, _ := ParseFormat(`{"ext":"gif","rate":"size","mb":5}`); f.FPS != 15 || f.Height != 360 || f.Rate != "quality" {
		t.Fatalf("%+v", f)
	}
	if f, _ := ParseFormat(`{"ext":"mp4","rate":"size","mb":16,"akbps":128}`); f.videoKbps(60) < 1800 || f.videoKbps(60) > 2100 {
		t.Fatal(f.videoKbps(60))
	}
	for _, bad := range []string{``, `{}`, `{"ext":"exe"}`, `{"ext":"../mp4"}`} {
		if _, ok := ParseFormat(bad); ok {
			t.Fatalf("%q should not pass", bad)
		}
	}
}

func TestKeepFor(t *testing.T) {
	g := []string{"[0:v]split=2[a][b]", "[a]scale=2:2[x];[b]eq=eval='st(0;1)'[y]", "[x][y]hstack[vout]", "[0:a:0]asplit=2[p][q]", "[p][q]amix[aout]"}
	if k := keepFor(g, []string{"[aout]"}); len(k) != 2 || !strings.HasPrefix(k[0], "[0:a:0]") {
		t.Fatal(k)
	}
	if k := keepFor(g, []string{"[vout]"}); len(k) != 4 {
		t.Fatal(k)
	}
}

// every file type with every sound and picture it can hold is really made
func TestFormats(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	info := Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30, Tracks: []string{"Game", "Mic"}, Kinds: []string{"game", "mic"}}
	soft := map[string]string{"h264": "libx264", "hevc": "libx265", "av1": "libsvtav1"}
	names := map[string]string{"h264": "h264", "hevc": "hevc", "av1": "av1", "vp9": "vp9", "prores": "prores", "dnxhr": "dnxhd", "mpeg4": "mpeg4", "mjpeg": "mjpeg", "gif": "gif",
		"aac": "aac", "mp3": "mp3", "opus": "opus", "flac": "flac", "pcm16": "pcm_s16le", "pcm24": "pcm_s24le"}
	for ext, c := range formatCodecs {
		vs := c[0]
		if len(vs) == 0 {
			vs = []string{""}
		}
		for i, v := range vs {
			for j, au := range c[1] {
				if i > 0 && j > 0 { // each picture with one sound, and the first picture with every sound
					continue
				}
				js, _ := json.Marshal(Format{Ext: ext, VCodec: v, ACodec: au, Height: 180, FPS: 15, Quality: 1 + (i+j)%5})
				f, ok := ParseFormat(string(js))
				if !ok || f.VCodec != v || f.ACodec != au {
					t.Fatalf("%s %s %s: %+v", ext, v, au, f)
				}
				p := New(info)
				p.Segments = []Segment{{ID: "a", In: 0, Out: 1, Speed: 1}, {ID: "b", In: 3, Out: 4, Speed: 1, Trans: &Transition{Type: "fade", Dur: 0.4}}}
				o := testOpts(dir, 320, 180)
				o.FPS, o.Format, o.Encoder, o.Out = f.FPS, f, soft[f.Hardware()], filepath.Join(dir, ext+"_"+v+"_"+au+"."+ext)
				args, err := BuildExport(p, o, nil)
				if err != nil {
					t.Fatal(err)
				}
				run(t, args...)
				dur, st := probe(t, o.Out)
				if math.Abs(dur-p.OutDuration()) > 0.2 {
					t.Errorf("%s %s %s: %.2f s, want %.2f", ext, v, au, dur, p.OutDuration())
				}
				log := run(t, "-i", o.Out, "-c", "copy", "-f", "null", "-")
				if v != "" && (!strings.Contains(log, "Video: "+names[v]) || !strings.Contains(st, "width=320")) {
					t.Errorf("%s %s: picture\n%s", ext, v, log)
				}
				if has := strings.Contains(log, "Audio: "); has != (au != "none") || (has && !strings.Contains(log, "Audio: "+names[au])) {
					t.Errorf("%s %s: sound\n%s", ext, au, log)
				}
			}
		}
	}
	// held to a size
	f, _ := ParseFormat(`{"ext":"mp4","vcodec":"h264","rate":"size","mb":1,"akbps":64}`)
	p, o := New(info), testOpts(dir, 640, 360)
	o.FPS, o.Format, o.Encoder, o.Out = 30, f, "libx264", filepath.Join(dir, "one.mp4")
	args, _ := BuildExport(p, o, nil)
	run(t, args...)
	if st, _ := os.Stat(o.Out); st.Size() > 1<<20 || st.Size() < 150<<10 {
		t.Fatalf("size %d", st.Size())
	}
}
