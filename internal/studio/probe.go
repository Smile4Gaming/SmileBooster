package studio

import (
	"bufio"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Probe is what FFmpeg says about a file ("ffmpeg -i file").
type Probe struct {
	Duration float64
	Width    int
	Height   int
	FPS      int
	VCodec   string
	Audio    []string // title of each audio track ("" when it has none)
}

var (
	reDur    = regexp.MustCompile(`Duration: (\d+):(\d+):(\d+(?:\.\d+)?)`)
	reVideo  = regexp.MustCompile(`Stream #\d+:\d+.*?: Video: (\w+).*?, (\d{2,5})x(\d{2,5})[ ,]`)
	reFPS    = regexp.MustCompile(`, ([\d.]+) fps`)
	reAudio  = regexp.MustCompile(`Stream #\d+:\d+.*?: Audio: `)
	reStream = regexp.MustCompile(`^\s*Stream #`)
	reTurn   = regexp.MustCompile(`displaymatrix: rotation of (-?[\d.]+) degrees`)
	reTitle  = regexp.MustCompile(`^\s+(title|handler_name)\s*: (.*)$`)
)

// ParseProbe reads FFmpeg's description of the input.
func ParseProbe(log string) Probe {
	var p Probe
	if m := reDur.FindStringSubmatch(log); m != nil {
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		s, _ := strconv.ParseFloat(m[3], 64)
		p.Duration = float64(h*3600+mi*60) + s
	}
	sc := bufio.NewScanner(strings.NewReader(log))
	inAudio, inVideo := -1, false
	titleKind := map[int]string{}
	for sc.Scan() {
		line := sc.Text()
		if reStream.MatchString(line) {
			inAudio, inVideo = -1, false
			if m := reVideo.FindStringSubmatch(line); m != nil && p.Width == 0 && !strings.Contains(line, "attached pic") {
				p.VCodec, inVideo = m[1], true
				p.Width, _ = strconv.Atoi(m[2])
				p.Height, _ = strconv.Atoi(m[3])
				if f := reFPS.FindStringSubmatch(line); f != nil {
					v, _ := strconv.ParseFloat(f[1], 64)
					p.FPS = int(v + 0.5)
				}
			}
			if reAudio.MatchString(line) {
				p.Audio = append(p.Audio, "")
				inAudio = len(p.Audio) - 1
			}
			continue
		}
		if m := reTurn.FindStringSubmatch(line); m != nil && inVideo { // held upright: a phone's video is stored on its side
			if v, _ := strconv.ParseFloat(m[1], 64); int(math.Abs(v)+0.5)%180 == 90 {
				p.Width, p.Height = p.Height, p.Width
			}
		}
		if inAudio >= 0 {
			if m := reTitle.FindStringSubmatch(line); m != nil {
				v := strings.TrimSpace(m[2])
				// "title" wins over "handler_name" (which may be a generic "SoundHandler")
				if titleKind[inAudio] != "title" && v != "" && v != "SoundHandler" {
					p.Audio[inAudio] = v
					titleKind[inAudio] = m[1]
				}
			}
		}
	}
	if p.FPS <= 0 || p.FPS > 240 {
		p.FPS = 60
	}
	return p
}
