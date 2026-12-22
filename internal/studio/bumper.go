package studio

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// BumperSound is one sound in an intro or outro.
type BumperSound struct {
	File string  `json:"file"`
	At   float64 `json:"at"`
	Vol  float64 `json:"vol"` // 1 = as it is
}

// Bumper is an intro or outro the page has drawn: its pictures are b_00001.jpg
// and on in the job's folder.
type Bumper struct {
	Kind   string        `json:"kind"` // "intro" | "outro"
	FPS    int           `json:"fps"`
	Frames int           `json:"frames"`
	H      int           `json:"h"`
	Sounds []BumperSound `json:"sounds"`
}

// BumperMaxFrames is 20 seconds at 60 frames a second, with some room.
const BumperMaxFrames = 1260

// Check cleans what the page sent; false means it can't be made.
func (b *Bumper) Check() bool {
	if b.Kind != "outro" {
		b.Kind = "intro"
	}
	if b.FPS < 10 || b.FPS > 60 || b.Frames < 2 || b.Frames > BumperMaxFrames {
		return false
	}
	var keep []BumperSound
	for _, s := range b.Sounds {
		if math.IsNaN(s.At) || s.At < 0 || s.At >= b.Len() || s.Vol <= 0 || len(keep) >= 12 {
			continue
		}
		s.Vol = math.Min(s.Vol, 2)
		keep = append(keep, s)
	}
	b.Sounds = keep
	return true
}

// Len is its length in seconds.
func (b *Bumper) Len() float64 { return float64(b.Frames) / float64(b.FPS) }

// Args is the FFmpeg command that makes a video of the pictures in dir with the
// sounds mixed in; it always has a sound track, silent when there are none.
func (b *Bumper) Args(dir, dst string, enc []string) []string {
	n := f3(b.Len())
	args := []string{"-hide_banner", "-loglevel", "error", "-nostats", "-progress", "pipe:1", "-y",
		"-framerate", strconv.Itoa(b.FPS), "-start_number", "1", "-i", filepath.Join(dir, "b_%05d.jpg"),
		"-f", "lavfi", "-t", n, "-i", "anullsrc=r=48000:cl=stereo"}
	var g []string
	mix := "[1:a]"
	for i, s := range b.Sounds {
		args = append(args, "-t", n, "-i", s.File)
		g = append(g, fmt.Sprintf("[%d:a:0]aresample=48000,aformat=channel_layouts=stereo,volume=%s,adelay=delays=%d:all=1[s%d]", i+2, f3(s.Vol), int(s.At*1000), i))
		mix += fmt.Sprintf("[s%d]", i)
	}
	// the page's pictures are full range with JPEG's colours; video wants bt709
	g = append(g, "[0:v]scale=in_range=pc:in_color_matrix=bt601:out_range=tv:out_color_matrix=bt709,format=yuv420p,setsar=1[v]",
		fmt.Sprintf("%samix=inputs=%d:duration=first:normalize=0,alimiter=limit=0.95:level=0,afade=t=out:st=%s:d=0.35[a]", mix, len(b.Sounds)+1, f3(math.Max(0, b.Len()-0.35))))
	args = append(args, "-filter_complex", strings.Join(g, ";"), "-map", "[v]", "-map", "[a]", "-frames:v", strconv.Itoa(b.Frames), "-t", n)
	args = append(args, enc...)
	return append(args, "-color_range", "tv", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709",
		"-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-movflags", "+faststart", dst)
}
