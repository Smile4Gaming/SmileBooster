package studio

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Format is a way to save the video: the file's type and everything about it.
// The page has ready ones, and the owner makes and keeps his own.
type Format struct {
	Name    string  `json:"name"`
	Ext     string  `json:"ext"`
	VCodec  string  `json:"vcodec,omitempty"`
	Height  int     `json:"height"`      // the short side; 0 = as the clip
	W       int     `json:"w,omitempty"` // the exact size, when the owner gives one
	H       int     `json:"h,omitempty"`
	Fit     string  `json:"fit,omitempty"` // another shape than the video: blur | bars | fill
	Pos     int     `json:"pos,omitempty"` // fill: what stays, 1 (left or top) .. 100; 50 = the middle
	FPS     int     `json:"fps"`           // 0 = as the clip
	Rate    string  `json:"rate"`          // quality | kbps | size
	Quality int     `json:"quality"`
	Pct     int     `json:"pct,omitempty"`   // the exact quality, 1..100; 0 = by Quality
	Speed   string  `json:"speed,omitempty"` // fast | best; "" = in between
	Kbps    int     `json:"kbps,omitempty"`
	MB      float64 `json:"mb,omitempty"`
	ACodec  string  `json:"acodec,omitempty"`
	AKbps   int     `json:"akbps,omitempty"`
	ARate   int     `json:"arate,omitempty"`
}

// what each file type can hold; the first is what it gets when the choice doesn't fit
var formatCodecs = map[string][2][]string{
	"mp4":  {{"h264", "hevc", "av1"}, {"aac", "mp3", "none"}},
	"mov":  {{"h264", "hevc", "prores", "dnxhr"}, {"aac", "pcm16", "pcm24", "none"}},
	"mkv":  {{"h264", "hevc", "av1", "vp9"}, {"aac", "mp3", "opus", "flac", "pcm16", "none"}},
	"webm": {{"vp9", "av1"}, {"opus", "none"}},
	"avi":  {{"mpeg4", "h264", "mjpeg"}, {"mp3", "pcm16", "none"}},
	"gif":  {{"gif"}, {"none"}},
	"mp3":  {nil, {"mp3"}},
	"m4a":  {nil, {"aac"}},
	"wav":  {nil, {"pcm16", "pcm24"}},
	"flac": {nil, {"flac"}},
	"opus": {nil, {"opus"}},
}

// GIFMax is the longest animated picture that is made (every frame is held in memory).
const GIFMax = 60

// ParseFormat reads a format from the page and makes it one that works.
func ParseFormat(js string) (*Format, bool) {
	var f Format
	if len(js) > 4096 || json.Unmarshal([]byte(js), &f) != nil {
		return nil, false
	}
	f.Ext = strings.ToLower(f.Ext)
	c, ok := formatCodecs[f.Ext]
	if !ok {
		return nil, false
	}
	pick := func(v string, list []string) string {
		if len(list) == 0 {
			return ""
		}
		if slices.Contains(list, v) {
			return v
		}
		return list[0]
	}
	f.VCodec, f.ACodec = pick(f.VCodec, c[0]), pick(f.ACodec, c[1])
	lim := func(v, lo, hi, def int) int {
		if v == 0 {
			return def
		}
		return min(max(v, lo), hi)
	}
	f.Height, f.FPS = lim(f.Height, 120, 4320, 0), lim(f.FPS, 5, 240, 0)
	f.Quality, f.AKbps = lim(f.Quality, 1, 5, 4), lim(f.AKbps, 32, 512, 192)
	f.Pct, f.Pos = lim(f.Pct, 1, 100, 0), lim(f.Pos, 1, 100, 50)
	if f.Pct > 0 {
		f.Quality = 1 + int(math.Round(float64(f.Pct)/25))
	}
	if f.Speed != "fast" && f.Speed != "best" {
		f.Speed = ""
	}
	if f.Fit != "bars" && f.Fit != "fill" {
		f.Fit = "blur"
	}
	if f.W > 0 && f.H > 0 && f.VCodec != "" {
		f.W, f.H = even(float64(lim(f.W, 160, 7680, 0))), even(float64(lim(f.H, 160, 7680, 0)))
		if big := max(f.W, f.H); f.Ext == "gif" && big > 1280 {
			f.W, f.H = max(even(float64(f.W)*1280/float64(big)), 32), max(even(float64(f.H)*1280/float64(big)), 32)
		} else if f.VCodec == "h264" && big > 4096 { // more than H.264 encoders take
			if slices.Contains(c[0], "hevc") {
				f.VCodec = "hevc"
			} else {
				f.W, f.H = even(float64(f.W)*4096/float64(big)), even(float64(f.H)*4096/float64(big))
			}
		}
	} else {
		f.W, f.H = 0, 0
	}
	if f.ARate != 44100 || f.ACodec == "opus" { // Opus always works at 48000
		f.ARate = 48000
	}
	if f.ACodec == "mp3" {
		f.AKbps = min(f.AKbps, 320)
	}
	switch {
	case f.Rate == "kbps" && f.Kbps > 0 && f.takesRate():
		f.Kbps = lim(f.Kbps, 200, 400000, 8000)
	case f.Rate == "size" && f.MB > 0 && f.takesRate():
		f.MB = math.Min(math.Max(f.MB, 1), 100000)
	default:
		f.Rate = "quality"
	}
	if f.Ext == "gif" {
		f.Height, f.FPS = lim(f.Height, 120, 720, 360), lim(f.FPS, 5, 25, 15)
	}
	return &f, true
}

// AudioOnly says the file has no picture.
func (f *Format) AudioOnly() bool { return f.VCodec == "" }

// takesRate says the picture can be held to a number of kilobits.
func (f *Format) takesRate() bool {
	return slices.Contains([]string{"h264", "hevc", "av1", "vp9", "mpeg4"}, f.VCodec)
}

// Hardware is the kind of encoder to look for on the graphics card ("" = none needed).
func (f *Format) Hardware() string {
	if f.VCodec == "h264" || f.VCodec == "hevc" || f.VCodec == "av1" {
		return f.VCodec
	}
	return ""
}

// PixFmt is the picture format the encoder takes.
func (f *Format) PixFmt() string {
	switch f.VCodec {
	case "prores":
		return "yuv422p10le"
	case "dnxhr":
		if f.Quality == 5 {
			return "yuv422p10le"
		}
		return "yuv422p"
	case "mjpeg":
		return "yuvj420p"
	}
	return "yuv420p"
}

// videoKbps is the bit rate for a chosen rate or size (0 = go by quality).
func (f *Format) videoKbps(dur float64) int {
	switch f.Rate {
	case "kbps":
		return f.Kbps
	case "size":
		if dur <= 0 {
			return 0
		}
		return max(150, int(f.MB*8*1024*1.024*0.96/dur)-f.soundKbps())
	}
	return 0
}

// VideoArgs are the encoder options; enc is the graphics card's encoder when
// Hardware asked for one.
func (f *Format) VideoArgs(enc string, fps, h int, noB bool, dur float64) []string {
	q, k := f.Quality-1, f.videoKbps(dur)
	at := func(v ...int) string { // the encoder's number for the quality; the exact one lies between two levels
		if f.Pct == 0 {
			return strconv.Itoa(v[q])
		}
		x := float64(f.Pct) / 25
		i := min(int(x), len(v)-2)
		return strconv.Itoa(int(math.Round(float64(v[i]) + (float64(v[i+1])-float64(v[i]))*(x-float64(i)))))
	}
	pace := func(fast, mid, best string) string {
		return cmp.Or(map[string]string{"fast": fast, "best": best}[f.Speed], mid)
	}
	rate := func() []string {
		return []string{"-b:v", fmt.Sprintf("%dk", k), "-maxrate", fmt.Sprintf("%dk", k*13/10), "-bufsize", fmt.Sprintf("%dk", k*2)}
	}
	gop := strconv.Itoa(fps * 2)
	var a []string
	switch f.VCodec {
	case "vp9":
		speed := pace("6", "4", "2")
		if h > 1080 && f.Speed == "" {
			speed = "5"
		}
		a = []string{"-c:v", "libvpx-vp9", "-deadline", "good", "-cpu-used", speed, "-row-mt", "1", "-tile-columns", "2", "-g", gop}
		if k > 0 {
			a = append(a, rate()...)
		} else {
			a = append(a, "-crf", at(44, 38, 32, 27, 21), "-b:v", "0")
		}
	case "prores":
		a = []string{"-c:v", "prores_ks", "-profile:v", at(0, 1, 2, 3, 3), "-vendor", "apl0"}
		if f.Quality == 5 {
			a = append(a, "-bits_per_mb", "8000")
		}
	case "dnxhr":
		a = []string{"-c:v", "dnxhd", "-profile:v", []string{"dnxhr_lb", "dnxhr_lb", "dnxhr_sq", "dnxhr_hq", "dnxhr_hqx"}[q]}
	case "mpeg4":
		a = []string{"-c:v", "mpeg4", "-vtag", "xvid", "-g", gop}
		if k > 0 {
			a = append(a, rate()...)
		} else {
			a = append(a, "-q:v", at(11, 8, 5, 3, 2))
		}
	case "mjpeg":
		a = []string{"-c:v", "mjpeg", "-q:v", at(11, 8, 5, 3, 2)}
	case "gif":
		return []string{"-c:v", "gif", "-loop", "0", "-r", strconv.Itoa(fps)}
	default:
		a = []string{"-c:v", enc}
		hevc, av1 := strings.HasPrefix(enc, "hevc"), strings.Contains(enc, "av1")
		cq := at(32, 28, 24, 20, 16)
		if hevc {
			cq = at(34, 30, 26, 22, 18)
		} else if av1 {
			cq = at(44, 38, 32, 26, 20)
		}
		switch {
		case strings.HasSuffix(enc, "_nvenc"):
			a = append(a, "-preset", pace("p3", "p5", "p7"), "-tune", "hq", "-rc", "vbr", "-spatial-aq", "1", "-g", gop, "-bf", map[bool]string{true: "0", false: "2"}[noB])
			if k > 0 {
				a = append(append(a, rate()...), "-multipass", "fullres")
			} else {
				a = append(a, "-cq", cq, "-b:v", "0")
			}
		case strings.HasSuffix(enc, "_amf"):
			a = append(a, "-usage", "transcoding", "-quality", pace("speed", "quality", "quality"), "-g", gop)
			if k > 0 {
				a = append(append(a, "-rc", "vbr_peak"), rate()...)
			} else {
				a = append(a, "-rc", "cqp", "-qp_i", cq, "-qp_p", cq)
			}
		case strings.HasSuffix(enc, "_qsv"):
			a = append(a, "-preset", pace("veryfast", "medium", "veryslow"), "-g", gop)
			if k > 0 {
				a = append(a, rate()...)
			} else {
				a = append(a, "-global_quality", cq)
			}
		case enc == "libsvtav1":
			a = append(a, "-preset", pace("10", "8", "5"), "-g", gop)
			if k > 0 {
				a = append(a, "-b:v", fmt.Sprintf("%dk", k))
			} else {
				a = append(a, "-crf", cq)
			}
		case enc == "h264_mf":
			a = append(a, "-g", gop)
			if k > 0 {
				a = append(a, "-rate_control", "u_vbr", "-b:v", fmt.Sprintf("%dk", k))
			} else {
				a = append(a, "-rate_control", "quality", "-quality", at(45, 60, 72, 85, 95))
			}
		default: // other encoders (tests)
			if k > 0 {
				a = append(a, rate()...)
			}
		}
		if hevc && (f.Ext == "mp4" || f.Ext == "mov") {
			a = append(a, "-tag:v", "hvc1")
		}
	}
	return append(a, "-r", strconv.Itoa(fps))
}

// AudioArgs are the sound's options.
func (f *Format) AudioArgs() []string {
	kb := fmt.Sprintf("%dk", f.AKbps)
	r := []string{"-ar", strconv.Itoa(f.ARate)}
	switch f.ACodec {
	case "none":
		return []string{"-an"}
	case "mp3":
		return append([]string{"-c:a", "libmp3lame", "-b:a", kb}, r...)
	case "opus":
		return append([]string{"-c:a", "libopus", "-b:a", kb}, r...)
	case "flac":
		return append([]string{"-c:a", "flac"}, r...)
	case "pcm16":
		return append([]string{"-c:a", "pcm_s16le"}, r...)
	case "pcm24":
		return append([]string{"-c:a", "pcm_s24le"}, r...)
	}
	return append([]string{"-c:a", "aac", "-b:a", kb}, r...)
}

// OutArgs are the end of the command for this format, and the graph changed to
// make only what the file holds.
func (f *Format) OutArgs(g []string, enc string, fps, h int, noB bool, dur float64) (graph []string, args []string) {
	graph = f.fitGraph(g)
	if f.W > 0 {
		h = min(f.W, f.H)
	}
	video, audio := !f.AudioOnly(), f.ACodec != "none"
	vout := "[vout]"
	if f.Ext == "gif" { // its 256 colours are picked from the video itself
		graph = append(graph, "[vout]split=2[gf1][gf2]", "[gf1]palettegen=stats_mode=diff[gpal]", "[gf2][gpal]paletteuse=dither=bayer:bayer_scale=3:diff_mode=rectangle[gifout]")
		vout = "[gifout]"
	}
	var want []string
	if video {
		want = append(want, vout)
		args = append(args, "-map", vout)
	}
	if audio {
		want = append(want, "[aout]")
		args = append(args, "-map", "[aout]")
	}
	if !video || !audio {
		graph = keepFor(graph, want)
	}
	if video {
		args = append(args, f.VideoArgs(enc, fps, h, noB, dur)...)
	}
	args = append(args, f.AudioArgs()...)
	if f.Ext == "mp4" || f.Ext == "mov" || f.Ext == "m4a" {
		args = append(args, "-movflags", "+faststart")
	}
	return graph, args
}

var (
	labelsIn  = regexp.MustCompile(`^(\s*\[[^\[\]]+\])+`)
	labelsOut = regexp.MustCompile(`(\[[^\[\]]+\]\s*)+$`)
	oneLabel  = regexp.MustCompile(`\[[^\[\]]+\]`)
)

// keepFor drops the steps of a filter graph that the wanted results don't use,
// so nothing is worked out for nothing (and no result is left unused, which
// FFmpeg refuses).
func keepFor(g []string, want []string) []string {
	var steps []string
	for _, s := range g { // one entry can hold several steps; a ; inside quotes is part of a formula
		quoted, from := false, 0
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case '\'':
				quoted = !quoted
			case ';':
				if !quoted {
					steps = append(steps, s[from:i])
					from = i + 1
				}
			}
		}
		steps = append(steps, s[from:])
	}
	makes := map[string]int{}
	for i, s := range steps {
		for _, l := range oneLabel.FindAllString(labelsOut.FindString(s), -1) {
			makes[l] = i
		}
	}
	keep := make([]bool, len(steps))
	todo := append([]string(nil), want...)
	for len(todo) > 0 {
		l := todo[0]
		todo = todo[1:]
		i, ok := makes[l]
		if !ok || keep[i] { // an input of the files, or already followed
			continue
		}
		keep[i] = true
		todo = append(todo, oneLabel.FindAllString(labelsIn.FindString(steps[i]), -1)...)
	}
	var out []string
	for i, s := range steps {
		if keep[i] {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

// Inner is the size the edited video (cw x ch) is made at for this format; it
// is then put in the format's own frame when the two have different shapes.
func (f *Format) Inner(cw, ch int) (int, int) {
	if f.W == 0 || cw <= 0 || ch <= 0 {
		return even(float64(cw)), even(float64(ch))
	}
	kw, kh := float64(f.W)/float64(cw), float64(f.H)/float64(ch)
	if math.Abs(kw/kh-1) < 0.012 { // the same shape
		return f.W, f.H
	}
	k := math.Min(kw, kh)
	if f.Fit == "fill" {
		k = math.Max(kw, kh)
		return max(even(float64(cw)*k), f.W), max(even(float64(ch)*k), f.H)
	}
	return max(min(even(float64(cw)*k), f.W), 2), max(min(even(float64(ch)*k), f.H), 2)
}

// fitGraph puts the finished picture in the format's own frame.
func (f *Format) fitGraph(g []string) []string {
	if f.W == 0 || f.AudioOnly() {
		return g
	}
	out := make([]string, len(g))
	for i, s := range g {
		out[i] = strings.ReplaceAll(s, "[vout]", "[vwhole]")
	}
	end := fmt.Sprintf(",setsar=1,format=%s[vout]", f.PixFmt())
	switch f.Fit {
	case "fill":
		p := float64(f.Pos-1) / 99
		if f.Pos == 50 {
			p = 0.5
		}
		return append(out, fmt.Sprintf("[vwhole]crop=%d:%d:(iw-ow)*%s:(ih-oh)*%s%s", f.W, f.H, f3(p), f3(p), end))
	case "bars":
		return append(out, fmt.Sprintf("[vwhole]pad=%d:%d:(ow-iw)/2:(oh-ih)/2:black%s", f.W, f.H, end))
	}
	return append(out, "[vwhole]split=2[vfb][vfw]",
		fmt.Sprintf("[vfb]scale=%d:%d:force_original_aspect_ratio=increase:flags=bilinear,crop=%d:%d,boxblur=6:2,eq=brightness=-0.08,scale=%d:%d:flags=bicubic,setsar=1[vfbg]",
			max(even(float64(f.W)/4), 40), max(even(float64(f.H)/4), 40), max(even(float64(f.W)/4), 40), max(even(float64(f.H)/4), 40), f.W, f.H),
		"[vfbg][vfw]overlay=(W-w)/2:(H-h)/2"+end)
}

// soundKbps is about what the sound takes.
func (f *Format) soundKbps() int {
	switch f.ACodec {
	case "none":
		return 0
	case "pcm16":
		return f.ARate * 32 / 1000
	case "pcm24":
		return f.ARate * 48 / 1000
	case "flac":
		return 900
	}
	return f.AKbps
}
