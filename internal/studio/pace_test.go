package studio

import (
	"bufio"
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestPaceArgs(t *testing.T) {
	a := []string{"-c:v", "h264_nvenc", "-preset", "p5", "-cq", "18", "-b:v", "0"}
	if got := strings.Join(Pace{"p2", 2}.apply(a), " "); got != "-c:v h264_nvenc -preset p2 -cq 16 -b:v 0" {
		t.Error(got)
	}
	if a[3] != "p5" || !slices.Equal(Pace{}.apply(a), a) {
		t.Error("the usual options changed")
	}
	if l := paces(a); len(l) != 12 || l[0].Preset != "p1" {
		t.Error(l)
	}
	if l := paces([]string{"-c:v", "h264_nvenc", "-preset", "p4", "-cq", "18"}); len(l) != 9 {
		t.Error(l)
	}
	if paces([]string{"-c:v", "h264_amf", "-quality", "quality"}) != nil {
		t.Error("only for encoders with these steps")
	}
	if (closeness{mean: .98, low: .95}).asGood(closeness{mean: .9801, low: .9}) || (closeness{mean: .98, low: .9}).asGood(closeness{mean: .97, low: .91}) {
		t.Error("worse is not as good")
	}
}

// The search on a real video, with x264's steps in the place of the card's.
func TestFindPace(t *testing.T) {
	ffmpegOK(t)
	if out, _ := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color", "-frames:v", "1", "-c:v", "libx264", "-crf", "20", "-f", "null", "-").CombinedOutput(); len(out) > 0 {
		t.Skip("no x264 here")
	}
	dir := t.TempDir()
	clip := makeClip(t, dir)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30, Tracks: []string{"Mix"}, Kinds: []string{"mix"}})
	o := testOpts(dir, 640, 360)
	o.VideoArgs = func(enc, q string, fps, h int, noB bool) []string {
		return []string{"-c:v", enc, "-preset", "p5", "-cq", "23"}
	}
	var tried []string
	run := func(ctx context.Context, args []string, line func(string)) error {
		args = slices.Clone(args)
		for i := range args {
			switch args[i] {
			case "-cq":
				args[i] = "-crf"
				tried = append(tried, args[i-1]+"/"+args[i+1])
			}
		}
		for i := range args {
			if s := map[string]string{"p1": "ultrafast", "p2": "superfast", "p3": "veryfast", "p4": "faster", "p5": "medium"}[args[i]]; s != "" {
				args[i] = s
			}
		}
		c := exec.CommandContext(ctx, "ffmpeg", args...)
		var e strings.Builder
		c.Stderr = &e
		out, _ := c.StdoutPipe()
		if err := c.Start(); err != nil {
			return err
		}
		for sc := bufio.NewScanner(out); sc.Scan(); {
			if line != nil {
				line(sc.Text())
			}
		}
		err := c.Wait()
		if err != nil {
			t.Logf("%v: %s", args, e.String())
		}
		return err
	}
	best, note, err := FindPace(context.Background(), p, o, Pace{}, filepath.Join(dir, "pace"), run)
	t.Log(best, "|", note)
	if err != nil || !strings.HasPrefix(note, "usual 0.9") {
		t.Fatal(err, note)
	}
	if best.Preset != "" { // what was found is tried first next time, and is enough
		tried = nil
		again, _, err := FindPace(context.Background(), p, o, best, filepath.Join(dir, "pace"), run)
		if err != nil || again != best || len(tried) != 2 || !strings.HasSuffix(tried[1], "/"+strconv.Itoa(23-best.Less)) {
			t.Errorf("%v %v %v", again, tried, err)
		}
	}
	if l, _ := filepath.Glob(filepath.Join(dir, "pace*")); len(l) != 0 {
		t.Error("left behind:", l)
	}
}
