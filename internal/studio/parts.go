package studio

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Saving fast without losing anything: the picture is made in parts, several
// at once, with the very same settings as one long save; the parts are then
// joined as they are, with the sound made once for the whole video. A cut
// between parts is always a whole number of seconds after a piece's start, so
// the parts hold exactly the frames one long save would.

// ---------------------------------------------------------------- reading only what is used

// read is one reading of a video file: from off, for the pieces segs.
type read struct {
	src  string // "" = the opened clip
	off  float64
	long float64 // 0 = to the end
	segs []int
}

func startKey(file, stream string) string { return strings.ToLower(file) + "|" + stream }

const (
	readGap  = 15 // seconds between two pieces that are not worth a new reading
	maxReads = 10
)

// reads groups the pieces by the file they come from. Without starts every
// file is read once, from its beginning. With them, pieces far apart (or out
// of order) get a reading of their own that starts right before them.
func (p *Project) reads(starts map[string]float64) []*read {
	if starts == nil {
		out := []*read{{}}
		for i, s := range p.Segments {
			var at *read
			for _, r := range out {
				if strings.EqualFold(r.src, s.Src) {
					at = r
				}
			}
			if at == nil {
				at = &read{src: s.Src}
				out = append(out, at)
			}
			at.segs = append(at.segs, i)
		}
		return out
	}
	var out []*read
	last := map[string]*read{}
	for i, s := range p.Segments {
		k := strings.ToLower(s.Src)
		r := last[k]
		if r != nil {
			d := s.In - p.Segments[r.segs[len(r.segs)-1]].Out
			if (d < -0.001 || d > readGap) && len(out) < maxReads {
				r = nil
			}
		}
		if r == nil {
			r = &read{src: s.Src}
			out, last[k] = append(out, r), r
		}
		r.segs = append(r.segs, i)
	}
	for _, r := range out {
		from, to := math.Inf(1), 0.0
		for _, i := range r.segs {
			from, to = math.Min(from, p.Segments[i].In), math.Max(to, p.Segments[i].Out)
		}
		file := r.src
		if file == "" {
			file = p.Source
		}
		if _, known := starts[startKey(file, "v")]; known && from > 3 {
			r.off = math.Floor(from) - 1
		}
		r.long = to - r.off + 2
	}
	return out
}

// mixed says pieces come from more than one file.
func (p *Project) mixed() bool {
	for _, s := range p.Segments {
		if s.Src != "" {
			return true
		}
	}
	return false
}

func shiftZoom(z []ZoomPart, off float64) []ZoomPart {
	if off == 0 {
		return z
	}
	out := make([]ZoomPart, len(z))
	for i, part := range z {
		out[i] = ZoomPart{From: part.From - off, To: part.To - off, Keys: append([]ZoomKey(nil), part.Keys...)}
		for k := range out[i].Keys {
			out[i].Keys[k].T -= off
		}
	}
	return out
}

// StartArgs asks the engine when each stream of a file begins.
func StartArgs(file string) []string {
	return []string{"-hide_banner", "-loglevel", "error", "-i", file, "-map", "0:v:0", "-map", "0:a?", "-c", "copy", "-t", "0.5", "-f", "framecrc", "-"}
}

// ParseStarts reads its answer into starts (nothing when the picture's start is not there).
func ParseStarts(file, out string, starts map[string]float64) bool {
	tb, first := map[int]float64{}, map[int]float64{}
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if v, ok := strings.CutPrefix(l, "#tb "); ok {
			var n int
			var a, b float64
			if c, _ := fmt.Sscanf(v, "%d: %f/%f", &n, &a, &b); c == 3 && b > 0 {
				tb[n] = a / b
			}
			continue
		}
		f := strings.Split(l, ",")
		if len(f) < 3 || strings.HasPrefix(l, "#") {
			continue
		}
		n, e1 := strconv.Atoi(strings.TrimSpace(f[0]))
		pts, e2 := strconv.ParseFloat(strings.TrimSpace(f[2]), 64)
		if e1 != nil || e2 != nil {
			continue
		}
		t := pts * tb[n]
		if old, ok := first[n]; !ok || t < old {
			first[n] = t
		}
	}
	if _, ok := first[0]; !ok {
		return false
	}
	for n, t := range first {
		k := "v"
		if n > 0 {
			k = "a" + strconv.Itoa(n-1)
		}
		starts[startKey(file, k)] = math.Max(0, t)
	}
	return true
}

// ---------------------------------------------------------------- the parts

// CardFits says the picture can stay on the card from start to end: plain cuts
// (and speed) of the opened clip, at its own size, with nothing on top.
func CardFits(p *Project, o ExportOpts, zoom []ZoomPart) bool {
	if !strings.HasSuffix(o.Encoder, "_nvenc") || o.Format != nil || o.TargetMB > 0 || p.mixed() || p.Vertical.On ||
		o.OW != p.Width || o.OH != p.Height || len(p.Overlays) > 0 || len(zoom) > 0 || (p.Captions.On && len(p.Captions.Lines) > 0 && len(o.CapFiles) > 0) ||
		(p.Fade.fades() && !p.Fade.NoPicture) {
		return false
	}
	for _, pc := range p.pieces() {
		if pc.seg < 0 || pc.trans != nil {
			return false
		}
		s := p.Segments[pc.seg]
		if !s.Look.plain() || len(s.Keys) > 0 || s.FadeIn > 0 || s.FadeOut > 0 || o.Luts[s.ID] != "" || s.Key != nil {
			return false
		}
	}
	return true
}

// CanPart says this save can be made in parts.
func CanPart(o ExportOpts) bool {
	return o.Format == nil && o.TargetMB == 0 && (strings.HasSuffix(o.Encoder, "_nvenc") || strings.HasSuffix(o.Encoder, "_amf") || strings.HasSuffix(o.Encoder, "_qsv"))
}

// cut is a place the video can be parted: piece seg, at this moment of its file.
type cut struct {
	at  float64 // in the final video
	seg int
	src float64
}

// cuts finds the best places to part the video in about n equal parts.
func (p *Project) cuts(n int, gif func(Overlay) bool) []cut {
	st, total := p.Starts(), p.OutDuration()
	var all []cut
	for i, s := range p.Segments {
		if s.Speed != 1 {
			continue
		}
		head, tail := math.Max(0.5, s.FadeIn), math.Max(0.5, s.FadeOut)
		if s.Trans != nil {
			head = math.Max(head, 2*s.Trans.Dur+0.1)
		}
		if i+1 < len(p.Segments) && p.Segments[i+1].Trans != nil {
			tail = math.Max(tail, 2*p.Segments[i+1].Trans.Dur+0.1)
		}
	next:
		for k := 1.0; k <= s.Out-s.In-tail; k++ {
			at := st[i] + k
			if k < head || at < p.Fade.In || at > total-p.Fade.Out {
				continue
			}
			for _, o := range p.Overlays { // not while something comes in or goes out, or moves
				if at <= o.Start || at >= o.End {
					continue
				}
				if len(o.Keys) > 0 || gif(o) || at-o.Start < math.Max(1.1, o.FadeIn) || o.End-at < math.Max(1.1, o.FadeOut) {
					continue next
				}
			}
			all = append(all, cut{at, i, s.In + k})
		}
	}
	var out []cut
	for i := 1; i < n; i++ {
		want, best := total*float64(i)/float64(n), -1
		for k, c := range all {
			if best < 0 || math.Abs(c.at-want) < math.Abs(all[best].at-want) {
				best = k
			}
		}
		if best < 0 || math.Abs(all[best].at-want) > total/float64(n)/2 {
			continue
		}
		if len(out) > 0 && all[best].at-out[len(out)-1].at < 5 {
			continue
		}
		out = append(out, all[best])
	}
	return out
}

// part is one part of the final video as a project of its own.
type part struct {
	p        *Project
	from, to float64
}

// partsOf parts the project at these places.
func (p *Project) partsOf(cs []cut) []part {
	var out []part
	total := p.OutDuration()
	for i := 0; i <= len(cs); i++ {
		q := *p
		q.Markers, q.Audio = nil, nil
		pt := part{p: &q, from: 0, to: total}
		first, last := 0, len(p.Segments)-1
		if i > 0 {
			pt.from, first = cs[i-1].at, cs[i-1].seg
		}
		if i < len(cs) {
			pt.to, last = cs[i].at, cs[i].seg
		}
		q.Segments = nil
		for k := first; k <= last; k++ {
			s := p.Segments[k]
			if s.Trans != nil {
				t := *s.Trans
				s.Trans = &t
			}
			if i > 0 && k == first {
				s.In, s.Gap, s.Trans, s.FadeIn = cs[i-1].src, 0, nil, 0
			}
			if i < len(cs) && k == last {
				s.Out, s.FadeOut = cs[i].src, 0
			}
			q.Segments = append(q.Segments, s)
		}
		q.Overlays = []Overlay{}
		for _, o := range p.Overlays {
			if o.End <= pt.from+0.001 || o.Start >= pt.to-0.001 {
				continue
			}
			if o.Start < pt.from {
				sp := o.Speed
				if sp <= 0 {
					sp = 1
				}
				o.From += (pt.from - o.Start) * sp
				o.Start, o.In, o.FadeIn = pt.from, "none", 0
			}
			if o.End > pt.to {
				o.End, o.Out, o.FadeOut = pt.to, "none", 0
			}
			o.Start, o.End = o.Start-pt.from, o.End-pt.from
			q.Overlays = append(q.Overlays, o)
		}
		if i > 0 {
			q.Fade.In = 0
		}
		if i < len(cs) {
			q.Fade.Out = 0
		}
		out = append(out, pt)
	}
	return out
}

// partList is the pictures shown from one moment to another, and for how long.
func partList(files []string, durs []float64, from, to float64) (f []string, d []float64) {
	t := 0.0
	for i := range files {
		a, b := math.Max(t, from), math.Min(t+durs[i], to)
		if i == len(files)-1 { // the last one stays
			b = to
		}
		t += durs[i]
		if b-a > 0.0005 {
			f, d = append(f, files[i]), append(d, b-a)
		}
	}
	return f, d
}

// Runner runs the engine: progress gets the seconds of video made and how many frames.
type Runner func(ctx context.Context, args []string, progress func(sec float64, frames int)) error

// PartsResult is what a save in parts was made with.
type PartsResult struct {
	Parts, Frames int
	Join          time.Duration
}

// ExportParts saves the project in about n parts, w at once, using dir for
// what is made on the way. o.Out gets the finished video.
func ExportParts(ctx context.Context, p *Project, o ExportOpts, zoom []ZoomPart, n, w int, dir string, run Runner, progress func(float64)) (PartsResult, error) {
	var res PartsResult
	p.Normalize()
	pts := p.partsOf(p.cuts(n, func(ov Overlay) bool {
		for _, m := range o.Overlays {
			if m.ID == ov.ID {
				return m.GIF != "" || (ov.Kind != "video" && len(m.Files) == 0)
			}
		}
		return false
	}))
	res.Parts = len(pts)
	if len(pts) < 2 {
		return res, ErrOnePart
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	total := p.OutDuration()
	ext := filepath.Ext(o.Out)
	file := func(i int) string { return filepath.Join(dir, fmt.Sprintf("part%d%s", i, ext)) }
	sound := filepath.Join(dir, "sound.m4a")
	defer func() {
		for i := range pts {
			_ = os.Remove(file(i))
		}
		_ = os.Remove(sound)
	}()

	var mu sync.Mutex
	var fail error
	done, frames := make([]float64, len(pts)), make([]int, len(pts))
	told := func(i int, sec float64, fr int) {
		mu.Lock()
		done[i], frames[i] = math.Min(sec, pts[i].to-pts[i].from), max(fr, frames[i])
		sum := 0.0
		for _, v := range done {
			sum += v
		}
		mu.Unlock()
		if progress != nil {
			progress(math.Min(0.99, sum/total))
		}
	}
	bad := func(err error) {
		mu.Lock()
		if fail == nil {
			fail = err
			stop()
		}
		mu.Unlock()
	}
	partArgs := func(i int) ([]string, error) {
		q := o
		q.Only, q.Out, q.GraphFile = "v", file(i), filepath.Join(dir, fmt.Sprintf("graph%d.txt", i))
		q.Overlays = nil
		byID := map[string]Overlay{}
		for _, ov := range p.Overlays {
			byID[ov.ID] = ov
		}
		for k, m := range o.Overlays {
			ov, ok := byID[m.ID]
			if ok && len(m.Files) > 0 && m.GIF == "" {
				f, d := partList(m.Files, m.Durs, math.Max(0, pts[i].from-ov.Start), math.Min(ov.End, pts[i].to)-ov.Start)
				if len(f) == 0 {
					continue
				}
				m.List = filepath.Join(dir, fmt.Sprintf("ov%d_%d.txt", i, k))
				if err := ConcatList(m.List, f, d); err != nil {
					return nil, err
				}
			}
			q.Overlays = append(q.Overlays, m)
		}
		if len(o.CapFiles) > 0 {
			f, d := partList(o.CapFiles, o.CapDurs, pts[i].from, pts[i].to)
			q.CaptionList = filepath.Join(dir, fmt.Sprintf("cap%d.txt", i))
			if err := ConcatList(q.CaptionList, f, d); err != nil {
				return nil, err
			}
		}
		return BuildExport(pts[i].p, q, zoom)
	}
	// every command is made before the first one runs: they share the project
	todo := make([][]string, len(pts))
	for i := range pts {
		a, err := partArgs(i)
		if err != nil {
			return res, err
		}
		todo[i] = a
	}
	so := o
	so.Only, so.Out, so.Card, so.GraphFile = "a", sound, false, filepath.Join(dir, "graph_sound.txt")
	whole := *p
	soundArgs, err := BuildExport(&whole, so, nil)
	if err != nil {
		return res, err
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // the sound, once for the whole video
		defer wg.Done()
		if err := run(ctx, soundArgs, nil); err != nil {
			bad(err)
		}
	}()
	jobs := make(chan int, len(pts))
	for i := range pts {
		jobs <- i
	}
	close(jobs)
	for k := 0; k < w; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				if err := run(ctx, todo[i], func(sec float64, fr int) { told(i, sec, fr) }); err != nil {
					bad(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if fail != nil {
		return res, fail
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	// joined as they are: each part lasts exactly its frames
	t0 := time.Now()
	var b strings.Builder
	b.WriteString("ffconcat version 1.0\n")
	for i := range pts {
		if frames[i] <= 0 {
			return res, fmt.Errorf("part %d has no frames", i)
		}
		res.Frames += frames[i]
		fmt.Fprintf(&b, "file '%s'\nduration %s\n", strings.ReplaceAll(filepath.ToSlash(file(i)), "'", `'\''`), strconv.FormatFloat(float64(frames[i])/float64(o.FPS), 'f', 6, 64))
	}
	list := filepath.Join(dir, "parts.txt")
	if err := os.WriteFile(list, []byte(b.String()), 0o644); err != nil {
		return res, err
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-nostats", "-progress", "pipe:1", "-y", "-f", "concat", "-safe", "0", "-i", list, "-i", sound,
		"-map", "0:v:0", "-map", "1:a:0", "-c", "copy"}
	if strings.HasPrefix(o.Encoder, "hevc") {
		args = append(args, "-tag:v", "hvc1")
	}
	args = append(args, "-movflags", "+faststart", o.Out)
	err = run(ctx, args, nil)
	res.Join = time.Since(t0)
	return res, err
}

// ErrOnePart: nothing to part (a short video, or no good place).
var ErrOnePart = fmt.Errorf("one part")

// ---------------------------------------------------------------- which way is fastest on this PC

// Way is one way to save: how many parts at once (1 = as one), on the card only or not.
type Way struct {
	N    int  `json:"n"`
	Card bool `json:"card,omitempty"`
}

func (w Way) key() string { return fmt.Sprintf("%d%v", w.N, w.Card) }

// Speeds remembers how fast each way was on this PC (frames a second), by the
// kind of save.
type Speeds map[string]map[string]float64

// NextWay picks the way for a save: one not tried yet, then the fastest.
func (s Speeds) NextWay(kind string, card bool) Way {
	ways := []Way{{N: 3}, {N: 2}, {N: 4}}
	if card {
		ways = []Way{{N: 2, Card: true}, {N: 3}, {N: 3, Card: true}}
	}
	for _, w := range ways {
		if _, ok := s[kind][w.key()]; !ok {
			return w
		}
	}
	sort.SliceStable(ways, func(i, j int) bool { return s[kind][ways[i].key()] > s[kind][ways[j].key()] })
	return ways[0]
}

// Note keeps a way's speed (0 = it failed here: not tried again).
func (s Speeds) Note(kind string, w Way, fps float64) {
	if s[kind] == nil {
		s[kind] = map[string]float64{}
	}
	if old := s[kind][w.key()]; old > 0 && fps > 0 { // a busy PC once does not decide
		fps = (old + fps) / 2
	}
	s[kind][w.key()] = math.Round(fps*10) / 10
}
