package studio

import (
	"fmt"
	"math"
	"strings"
)

// A size test saves a few short parts of the video exactly as the whole will be
// saved, and works out from them how big the file will be. How much a picture
// can be pressed depends on what is in it, so this is far closer than any table.
const (
	testParts = 6
	testLen   = 2.0 // one keyframe and all that follows it, as in the whole file
)

type sizePart struct {
	src      string
	at, take float64 // seconds of the file
	speed    float64
}

// sizeParts are the parts to try, spread evenly over the edited video. A short
// video is tried whole.
func sizeParts(p *Project) (parts []sizePart, total float64) {
	var whole float64
	for _, s := range p.Segments {
		whole += (s.Out - s.In) / s.Speed
	}
	n := int(math.Min(testParts, math.Max(1, math.Floor(whole/testLen))))
	each := math.Min(testLen, whole/float64(n))
	for i := range n {
		t := (float64(i)+0.5)*whole/float64(n) - each/2
		for _, s := range p.Segments {
			d := (s.Out - s.In) / s.Speed
			if t >= d {
				t -= d
				continue
			}
			take := math.Min(each, d-t)
			if take < 0.2 {
				break
			}
			at := s.In + t*s.Speed
			src := s.Src
			if src == "" {
				src = p.Source
			}
			parts, total = append(parts, sizePart{src, at, take * s.Speed, s.Speed}), total+take
			break
		}
	}
	return parts, total
}

// BuildSizeTest is FFmpeg's command for the test; the file it makes holds
// length seconds of picture and no sound.
func BuildSizeTest(p *Project, o ExportOpts) (args []string, length float64) {
	parts, total := sizeParts(p)
	if len(parts) == 0 {
		return nil, 0
	}
	args = []string{"-hide_banner", "-loglevel", "error", "-nostats", "-progress", "pipe:1", "-y"}
	var g []string
	var all strings.Builder
	for i, q := range parts {
		if o.HWDecode {
			args = append(args, "-hwaccel", "auto")
		}
		args = append(args, "-ss", f3(q.at), "-t", f3(q.take), "-i", q.src)
		size := fmt.Sprintf("scale=%d:%d:flags=bicubic,setsar=1", o.OW, o.OH)
		if p.Vertical.On {
			size = strings.ReplaceAll(verticalFilter(p, "", o.OW, o.OH), "[v", fmt.Sprintf("[s%dv", i))
		}
		g = append(g, fmt.Sprintf("[%d:v:0]setpts=(PTS-STARTPTS)/%s,fps=%d,scale=%d:%d,%s,format=yuv420p[s%d]", i, f3(q.speed), o.FPS, p.Width, p.Height, size, i))
		fmt.Fprintf(&all, "[s%d]", i)
	}
	pix := "yuv420p"
	if o.Format != nil {
		pix = o.Format.PixFmt()
	}
	g = append(g, fmt.Sprintf("%sconcat=n=%d:v=1:a=0,format=%s[vout]", all.String(), len(parts), pix))
	var tail []string
	if o.Format != nil {
		f := *o.Format
		f.ACodec = "none"
		g, tail = f.OutArgs(g, o.Encoder, o.FPS, o.OH, o.NoB, total)
	} else {
		tail = append([]string{"-map", "[vout]", "-an"}, encodeArgs(o, total)...)
	}
	args = append(args, "-filter_complex", strings.Join(g, ";"))
	return append(append(args, tail...), o.Out), total
}

// WholeMB is the size of the whole file from the test's, with its sound.
func WholeMB(testBytes int64, length float64, p *Project, f *Format) float64 {
	dur, sound := p.OutDuration(), 192.0
	if f != nil {
		sound = float64(f.soundKbps())
	}
	frames := float64(testBytes) / length * dur
	return (frames + sound*1000/8*dur) * 1.002 / (1 << 20)
}
