package studio

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// FreezeMax is how long a still can be stretched on the timeline.
const FreezeMax = 30

func f6(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }

// FreezeArgs makes a silent video of one frame of src (at the time `at`).
func FreezeArgs(src, dst string, at float64, enc []string) []string {
	const fps = 10 // it does not move: a few frames a second are enough
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-ss", f6(math.Max(0, at)), "-i", src, "-map", "0:v:0", "-an",
		"-vf", fmt.Sprintf("trim=end_frame=1,setpts=PTS-STARTPTS,format=yuv420p,loop=loop=%d:size=1:start=0,setpts=N/%d/TB", FreezeMax*fps-1, fps), "-r", strconv.Itoa(fps)}
	args = append(args, enc...)
	return append(args, "-movflags", "+faststart", dst)
}

// ReverseJob plays a stretch of a video backwards into a new file.
type ReverseJob struct {
	Src, Dst, Tmp string // Tmp: an empty folder for the parts
	In, Out       float64
	FPS, W, H     int
	Audio         int      // how many sound tracks (each one is turned around too)
	Enc           []string // video encoder settings
	HWDecode      bool
}

// Run does it in short parts, last one first: turning a video around needs its
// frames in memory, and a whole clip would not fit.
func (j ReverseJob) Run(run func([]string) error, progress func(float64)) error {
	if j.FPS <= 0 || j.W <= 0 || j.H <= 0 || j.Out-j.In < 0.05 {
		return fmt.Errorf("nothing to reverse")
	}
	fps := float64(j.FPS)
	frames := clamp(math.Floor(500e6/(float64(j.W)*float64(j.H)*1.5)), 8, 120)
	total := math.Max(1, math.Round((j.Out-j.In)*fps))
	n := int(math.Ceil(total / frames))
	var list strings.Builder
	list.WriteString("ffconcat version 1.0\n")
	for k := 0; k < n; k++ {
		i := float64(n - 1 - k)
		cnt := math.Min(frames, total-i*frames)
		// a quarter of a frame early, so rounding never drops the first one
		from := math.Max(0, j.In+(i*frames-0.25)/fps)
		part := fmt.Sprintf("part%04d.mp4", k)
		args := []string{"-hide_banner", "-loglevel", "error", "-y"}
		if j.HWDecode {
			args = append(args, "-hwaccel", "auto")
		}
		args = append(args, "-ss", f6(from), "-t", f6((cnt+1)/fps), "-i", j.Src, "-map", "0:v:0", "-an",
			"-vf", fmt.Sprintf("setpts=PTS-STARTPTS,fps=%d,trim=end_frame=%d,format=yuv420p,reverse,setpts=N/%d/TB", j.FPS, int(cnt), j.FPS), "-r", strconv.Itoa(j.FPS))
		args = append(append(args, j.Enc...), filepath.Join(j.Tmp, part))
		if err := run(args); err != nil {
			return err
		}
		list.WriteString("file " + part + "\n")
		progress(float64(k+1) / float64(n) * 0.95)
	}
	lf := filepath.Join(j.Tmp, "list.txt")
	if err := os.WriteFile(lf, []byte(list.String()), 0o644); err != nil {
		return err
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "concat", "-safe", "0", "-i", lf}
	if j.Audio > 0 {
		args = append(args, "-ss", f6(j.In), "-t", f6(j.Out-j.In), "-i", j.Src)
		var g []string
		for k := 0; k < j.Audio; k++ {
			g = append(g, fmt.Sprintf("[1:a:%d]areverse[a%d]", k, k))
		}
		args = append(args, "-filter_complex", strings.Join(g, ";"))
	}
	args = append(args, "-map", "0:v:0", "-c:v", "copy")
	for k := 0; k < j.Audio; k++ {
		args = append(args, "-map", fmt.Sprintf("[a%d]", k))
	}
	if j.Audio > 0 {
		args = append(args, "-c:a", "aac", "-b:a", "192k")
	}
	if err := run(append(args, "-movflags", "+faststart", j.Dst)); err != nil {
		return err
	}
	progress(1)
	return nil
}
