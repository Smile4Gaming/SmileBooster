package studio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The encoder in the graphics card sets how fast a video is saved. Its quicker
// steps press a picture a little less well, which a little more data makes up
// for. Whether it really does is not guessed: parts of the video itself are
// saved both ways and compared with the original, and a quicker step is used
// only when its picture is as close to it as the usual one's, or closer.

// Pace is a step of the encoder: its preset (p1 is the quickest) and how much
// lower its quality number is (lower = more data). Empty = the usual.
type Pace struct {
	Preset string `json:"preset,omitempty"`
	Less   int    `json:"less,omitempty"`
}

func (c Pace) String() string {
	if c.Preset == "" {
		return "usual"
	}
	return fmt.Sprintf("%s -%d", c.Preset, c.Less)
}

// apply puts the step into the encoder's options.
func (c Pace) apply(args []string) []string {
	if c.Preset == "" {
		return args
	}
	out := slices.Clone(args)
	for i := 0; i+1 < len(out); i++ {
		switch out[i] {
		case "-preset":
			out[i+1] = c.Preset
		case "-cq":
			if n, err := strconv.Atoi(out[i+1]); err == nil {
				out[i+1] = strconv.Itoa(max(1, n-c.Less))
			}
		}
	}
	return out
}

// paces are the steps worth a try for these options, quickest first.
func paces(args []string) []Pace {
	i := slices.Index(args, "-preset")
	if i < 0 || i+1 >= len(args) || !slices.Contains(args, "-cq") {
		return nil
	}
	usual := args[i+1]
	var out []Pace
	for _, p := range []string{"p1", "p2", "p3", "p4"} {
		if p < usual {
			out = append(out, Pace{p, 1}, Pace{p, 2}, Pace{p, 3})
		}
	}
	return out
}

// closeness is how close a saved picture is to the original (1 = the same).
type closeness struct {
	mean, low float64 // of all pictures, and of the worst twentieth
	bytes     int64
}

// asGood: no worse on the whole, nor where it is hardest. (The last digits of
// the measure are noise.)
func (c closeness) asGood(usual closeness) bool {
	return c.mean >= usual.mean-0.00002 && c.low >= usual.low-0.0001
}

const paceSize = 1.35 // the most a file may grow

// ParseSSIM reads the comparison's lines ("n:1 Y:0.99 U:.. V:.. All:0.98 (18.2)").
func ParseSSIM(lines []string) (c closeness, ok bool) {
	var all []float64
	for _, l := range lines {
		if _, v, found := strings.Cut(l, "All:"); found && strings.HasPrefix(l, "n:") {
			v, _, _ = strings.Cut(v, " ")
			if x, err := strconv.ParseFloat(v, 64); err == nil && !math.IsNaN(x) {
				all = append(all, x)
			}
		}
	}
	if len(all) < 10 {
		return c, false
	}
	sum := 0.0
	for _, x := range all {
		sum += x
	}
	sort.Float64s(all)
	n := max(1, len(all)/20)
	low := 0.0
	for _, x := range all[:n] {
		low += x
	}
	return closeness{mean: sum / float64(len(all)), low: low / float64(n)}, true
}

// LineRunner runs the engine and hands over the lines it prints.
type LineRunner func(ctx context.Context, args []string, line func(string)) error

// FindPace looks for the quickest step that keeps this video's quality. first
// is tried before the others (what was found for the last video). The answer is
// empty when the usual step is the best. note says what was measured.
func FindPace(ctx context.Context, p *Project, o ExportOpts, first Pace, dir string, run LineRunner) (best Pace, note string, err error) {
	if o.VideoArgs == nil {
		return best, "", nil
	}
	tries := paces(o.VideoArgs(o.Encoder, o.Quality, o.FPS, o.OH, o.NoB))
	if len(tries) == 0 {
		return best, "", nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return best, "", err
	}
	defer os.RemoveAll(dir)
	// the original of a few parts, kept without any loss
	ref := filepath.Join(dir, "original.mkv")
	lossless := o
	lossless.Out, lossless.Format, lossless.TargetMB, lossless.Pace = ref, nil, 0, Pace{}
	lossless.VideoArgs = func(string, string, int, int, bool) []string {
		return []string{"-c:v", "ffv1", "-level", "3", "-slices", "16", "-g", "1"}
	}
	lossless.Encoder = "ffv1"
	args, _ := BuildSizeTest(p, lossless)
	if args == nil {
		return best, "", errors.New("nothing to try")
	}
	if err := run(ctx, args, nil); err != nil {
		return best, "", err
	}
	quiet := []string{"-hide_banner", "-loglevel", "error", "-nostats", "-y"}
	measure := func(c Pace) (closeness, error) {
		out := filepath.Join(dir, "try.mp4")
		q := o
		q.Pace = c
		a := append(append(slices.Clone(quiet), "-i", ref, "-an", "-pix_fmt", "yuv420p"), encodeArgs(q, 0)...)
		if err := run(ctx, append(a, out), nil); err != nil {
			return closeness{}, err
		}
		st, err := os.Stat(out)
		if err != nil {
			return closeness{}, err
		}
		var lines []string
		if err := run(ctx, append(slices.Clone(quiet), "-i", out, "-i", ref, "-lavfi", "[0:v][1:v]ssim=stats_file=-", "-f", "null", "-"), func(l string) { lines = append(lines, l) }); err != nil {
			return closeness{}, err
		}
		m, ok := ParseSSIM(lines)
		if !ok {
			return m, errors.New("the comparison gave nothing")
		}
		m.bytes = st.Size()
		return m, nil
	}
	usual, err := measure(Pace{})
	if err != nil {
		return best, "", err
	}
	note = fmt.Sprintf("usual %.5f/%.5f %d KB", usual.mean, usual.low, usual.bytes>>10)
	good := func(c Pace) (bool, float64, error) {
		m, err := measure(c)
		if err != nil {
			return false, 0, err
		}
		grew := float64(m.bytes) / float64(max(usual.bytes, 1))
		note += fmt.Sprintf("; %s %.5f/%.5f x%.2f", c, m.mean, m.low, grew)
		return m.asGood(usual) && grew <= paceSize, grew, nil
	}
	if first.Preset != "" && slices.Contains(tries, first) {
		ok, _, err := good(first)
		if err != nil {
			return best, note, err
		}
		if ok {
			return first, note, nil
		}
	}
	skip := ""
	for _, c := range tries {
		if c == first || c.Preset == skip {
			continue
		}
		ok, grew, err := good(c)
		if err != nil {
			return best, note, err
		}
		if ok {
			return c, note, nil
		}
		if grew > paceSize { // more data only makes it bigger still
			skip = c.Preset
		}
	}
	return best, note, nil
}
