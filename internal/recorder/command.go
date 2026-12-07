package recorder

import (
	"fmt"
	"strconv"
	"strings"
)

// Encoder names, best first. The first one that works on this PC is used.
var encoderOrder = map[string][]string{
	"hevc": {"hevc_nvenc", "hevc_amf", "hevc_qsv", "h264_mf"},
	"h264": {"h264_nvenc", "h264_amf", "h264_qsv", "h264_mf"},
	// AV1 in hardware needs a newer card (RTX 40+, RX 7000+, Intel Arc);
	// libsvtav1 does it on the processor, which costs a lot of CPU
	"av1": {"av1_nvenc", "av1_amf", "av1_qsv", "libsvtav1"},
}

// AudioIn is one audio source fed to FFmpeg through a named pipe.
type AudioIn struct {
	Pipe  string // \\.\pipe\...
	Title string // track name in the file
}

// Plan is everything needed to build one segment's FFmpeg command.
type Plan struct {
	T0      float64 // segment start, seconds since 1970 (precise system time)
	LeadIn  float64 // seconds after T0 where the recording really starts
	Output  int     // DXGI output index of the screen on the main graphics card
	SrcW    int     // screen size
	SrcH    int
	Height  int // output height, 0 = same as the screen
	FPS     int
	Encoder string // e.g. hevc_nvenc
	// instant replay: cut the output into Segment-second files and keep the
	// last Wrap of them (Out is then a pattern such as rp1_%03d.mkv)
	Segment, Wrap int
	NoBFrame      bool   // the GPU can't do B-frames with this codec
	Quality       string // high | balanced | small
	Cursor        bool
	Mix           bool
	// SoftScale moves the frames to the CPU for scaling and colour conversion.
	// Used for NVENC when scaling (FFmpeg's GPU scaler, scale_d3d11, asks for a
	// texture type NVIDIA drivers refuse) and as the fallback when a GPU path fails.
	SoftScale bool
	Audio     []AudioIn
	Cam       *CamIn // the webcam drawn into the picture (nil = none)
	Out       string // .mkv file
}

// CamIn is the webcam placed on the recording.
type CamIn struct {
	Device string // DirectShow name, e.g. "OBS Virtual Camera"
	X, Y   int    // place in the output picture
	W, H   int
}

// CamRect works out where the webcam goes in a w x h picture: a corner or the
// middle of a side, sized as a percentage of the width, 16:9, away from the edge.
func CamRect(pos string, size, w, h int) (x, y, cw, ch int) {
	size = min(max(size, 12), 40)
	cw = (w * size / 100) &^ 1
	ch = (cw * 9 / 16) &^ 1
	m := (w * 2 / 100) &^ 1
	switch pos {
	case "tl":
		return m, m, cw, ch
	case "tr":
		return w - cw - m, m, cw, ch
	case "bl":
		return m, h - ch - m, cw, ch
	case "ml":
		return m, (h - ch) / 2 &^ 1, cw, ch
	case "mr":
		return w - cw - m, (h - ch) / 2 &^ 1, cw, ch
	}
	return w - cw - m, h - ch - m, cw, ch // br
}

// NeedsSoftScale reports whether this plan should scale on the CPU from the start.
func (p Plan) NeedsSoftScale() bool {
	_, _, scaled := p.outSize()
	return scaled && strings.HasSuffix(p.Encoder, "_nvenc")
}

func secs(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }

// outSize returns the encoded size (even numbers, aspect kept).
func (p Plan) outSize() (w, h int, scaled bool) {
	if p.Height <= 0 || p.SrcH <= 0 || p.Height >= p.SrcH {
		return p.SrcW, p.SrcH, false
	}
	h = p.Height &^ 1
	w = int(float64(p.SrcW)*float64(h)/float64(p.SrcH)+0.5) &^ 1
	return w, h, true
}

// quality returns the constant-quality value for the encoder family.
func quality(enc, q string) int {
	idx := map[string]int{"high": 0, "balanced": 1, "small": 2}[q]
	table := map[string][3]int{
		"hevc_nvenc": {20, 24, 28}, "h264_nvenc": {18, 21, 25},
		"hevc_amf": {20, 24, 28}, "h264_amf": {18, 21, 25},
		"hevc_qsv": {21, 25, 29}, "h264_qsv": {19, 22, 26},
		"h264_mf": {80, 70, 58}, // 0..100, higher = better
		// AV1: NVENC and SVT-AV1 use 0..63, AMF and QSV a 0..255 q index
		"av1_nvenc": {28, 32, 36}, "libsvtav1": {28, 32, 36},
		"av1_amf": {100, 120, 140}, "av1_qsv": {100, 120, 140},
	}
	if t, ok := table[enc]; ok {
		return t[idx]
	}
	return 23
}

// maxRate caps the bitrate by output height (keeps fast scenes sane).
func maxRate(h int) int {
	switch {
	case h >= 2000:
		return 120
	case h >= 1400:
		return 70
	case h >= 1000:
		return 45
	}
	return 25
}

// VideoArgs returns the encoder options for one encoder.
func VideoArgs(enc, q string, fps, h int, noB bool) []string {
	cq := strconv.Itoa(quality(enc, q))
	mr := maxRate(h)
	gop := strconv.Itoa(fps * 2) // a keyframe every 2 s: fast seeking in editors
	rate := []string{"-maxrate", fmt.Sprintf("%dM", mr), "-bufsize", fmt.Sprintf("%dM", mr*2)}
	var a []string
	switch enc {
	case "hevc_nvenc", "h264_nvenc", "av1_nvenc":
		preset := "p5"
		if h >= 2000 || fps > 60 {
			preset = "p4" // leaves the encoder headroom at 4K or high frame rates
		}
		a = []string{"-c:v", enc, "-preset", preset, "-tune", "hq", "-rc", "vbr", "-cq", cq, "-b:v", "0"}
		a = append(a, rate...)
		a = append(a, "-spatial-aq", "1", "-g", gop)
		if !noB {
			a = append(a, "-bf", "2")
		} else {
			a = append(a, "-bf", "0")
		}
		switch enc {
		case "hevc_nvenc", "av1_nvenc":
			a = append(a, "-profile:v", "main")
		default:
			a = append(a, "-profile:v", "high")
		}
	case "hevc_amf", "h264_amf":
		a = []string{"-c:v", enc, "-usage", "transcoding", "-quality", "quality", "-rc", "cqp",
			"-qp_i", cq, "-qp_p", strconv.Itoa(quality(enc, q) + 2), "-g", gop}
		if !noB && enc == "h264_amf" {
			a = append(a, "-qp_b", strconv.Itoa(quality(enc, q)+4), "-bf", "2")
		}
	case "av1_amf":
		a = []string{"-c:v", enc, "-usage", "transcoding", "-quality", "quality", "-rc", "cqp",
			"-qp_i", cq, "-qp_p", strconv.Itoa(quality(enc, q) + 8), "-g", gop}
	case "hevc_qsv", "h264_qsv", "av1_qsv":
		a = []string{"-c:v", enc, "-preset", "medium", "-global_quality", cq, "-g", gop}
	case "libsvtav1": // on the processor: a fast preset keeps up in real time
		preset := "10"
		if h > 1080 || fps > 60 {
			preset = "12"
		}
		a = []string{"-c:v", enc, "-preset", preset, "-crf", cq, "-g", gop, "-svtav1-params", "tune=0:fast-decode=1"}
	default: // h264_mf: Windows' own encoder (any GPU, or the CPU)
		a = []string{"-c:v", "h264_mf", "-rate_control", "quality", "-quality", cq, "-g", gop}
	}
	return a
}

// filterGraph builds the -filter_complex graph: trim every stream at the same
// moment, start all at zero, constant frame rate, optional GPU scaling, and
// the track layout (mix first, then each source).
func (p Plan) filterGraph() (graph string, vOut string, aOut []string) {
	w, h, scaled := p.outSize()
	lead := secs(p.LeadIn)
	v := fmt.Sprintf("[0:v]trim=start=%s,setpts=PTS-%s/TB,fps=%d:start_time=0", lead, lead, p.FPS)
	// scale_d3d11 converts to NV12 with the BT.601 matrix (same as the encoders'
	// own RGB conversion) but copies the RGB tags: set the right ones.
	gpuNV12 := func(size string) string {
		return ",scale_d3d11=" + size + "format=nv12,setparams=colorspace=bt470bg:range=tv:color_primaries=bt709:color_trc=bt709"
	}
	size := ""
	if scaled {
		size = fmt.Sprintf("width=%d:height=%d:", w, h)
	}
	switch {
	case p.SoftScale:
		v += softPath(scaled, w, h)
	case strings.HasSuffix(p.Encoder, "_nvenc"), strings.HasSuffix(p.Encoder, "_amf"):
		if scaled { // otherwise the encoder takes the BGRA GPU frames directly
			v += gpuNV12(size)
		}
	case strings.HasSuffix(p.Encoder, "_qsv"):
		v += gpuNV12(size) + ",hwmap=derive_device=qsv,format=qsv"
	case p.Encoder == "libsvtav1":
		v += softPathFmt(scaled, w, h, "yuv420p")
	default: // software path
		v += softPath(scaled, w, h)
	}
	parts := []string{v + "[v]"}
	if c := p.Cam; c != nil {
		// the screen comes to the processor, the camera is laid on top, then the
		// picture goes on as the encoder wants it
		pix := "nv12"
		if p.Encoder == "libsvtav1" {
			pix = "yuv420p"
		}
		base := fmt.Sprintf("[0:v]trim=start=%s,setpts=PTS-%s/TB,fps=%d:start_time=0,hwdownload,format=bgra", lead, lead, p.FPS)
		if scaled {
			base += fmt.Sprintf(",scale=%d:%d:flags=bicubic", w, h)
		}
		ci := len(p.Audio) + 1
		parts = []string{base + "[vs]",
			fmt.Sprintf("[%d:v]trim=start=%s,setpts=PTS-%s/TB,fps=%d,scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,format=bgra[cam]",
				ci, lead, lead, p.FPS, c.W, c.H, c.W, c.H),
			fmt.Sprintf("[vs][cam]overlay=%d:%d:eof_action=pass:repeatlast=1,format=%s,setparams=colorspace=bt470bg:range=tv:color_primaries=bt709:color_trc=bt709[v]", c.X, c.Y, pix)}
		if strings.HasSuffix(p.Encoder, "_qsv") {
			parts[2] = strings.Replace(parts[2], "[v]", ",hwupload=extra_hw_frames=8,format=qsv[v]", 1)
		}
	}
	n := len(p.Audio)
	var mixIn []string
	for i := range p.Audio {
		chain := fmt.Sprintf("[%d:a]atrim=start=%s,asetpts=PTS-STARTPTS", i+1, lead)
		if p.Mix && n > 1 {
			parts = append(parts, fmt.Sprintf("%s,asplit=2[a%d][m%d]", chain, i, i))
			mixIn = append(mixIn, fmt.Sprintf("[m%d]", i))
		} else {
			parts = append(parts, fmt.Sprintf("%s[a%d]", chain, i))
		}
		aOut = append(aOut, fmt.Sprintf("[a%d]", i))
	}
	if len(mixIn) > 0 {
		parts = append(parts, strings.Join(mixIn, "")+
			fmt.Sprintf("amix=inputs=%d:normalize=0:duration=longest:dropout_transition=0,alimiter=limit=0.95:level=0:latency=1[mix]", len(mixIn)))
		aOut = append([]string{"[mix]"}, aOut...)
	}
	return strings.Join(parts, ";"), "[v]", aOut
}

// softPath copies the screen frames to system memory, scales them if needed and
// converts to NV12 there (BT.601 matrix, tagged like the GPU path).
func softPath(scaled bool, w, h int) string { return softPathFmt(scaled, w, h, "nv12") }

// softPathFmt copies the frames to the processor, optionally scales them, and
// converts them to the encoder's pixel format (SVT-AV1 takes yuv420p, not nv12).
func softPathFmt(scaled bool, w, h int, pix string) string {
	v := ",hwdownload,format=bgra"
	if scaled {
		v += fmt.Sprintf(",scale=%d:%d:flags=bicubic", w, h)
	}
	return v + ",format=" + pix + ",setparams=colorspace=bt470bg:range=tv:color_primaries=bt709:color_trc=bt709"
}

// Args builds the FFmpeg command line for one segment.
func (p Plan) Args() []string {
	a := []string{"-hide_banner", "-loglevel", "warning", "-nostats", "-progress", "pipe:1", "-y", "-copyts"}
	cursor := "0"
	if p.Cursor {
		cursor = "1"
	}
	// a short queue: each waiting 4K frame holds ~33 MB of graphics memory
	a = append(a, "-use_wallclock_as_timestamps", "1", "-itsoffset", "-"+secs(p.T0),
		"-thread_queue_size", "32", "-f", "lavfi", "-i",
		// ddagrab captures from the main graphics card (adapter 0) only
		fmt.Sprintf("ddagrab=output_idx=%d:framerate=%d:draw_mouse=%s:dup_frames=1", p.Output, p.FPS, cursor))
	for _, in := range p.Audio {
		// WAV with 10 ms packets: FFmpeg keeps every input within 100 ms of the
		// others, so audio must arrive in small pieces or the screen input gets
		// paused (dropped frames). Raw PCM would come in 85 ms packets.
		a = append(a, "-thread_queue_size", "4096", "-f", "wav", "-max_size", strconv.Itoa(packetFrames*frameBytes), "-i", in.Pipe)
	}
	if c := p.Cam; c != nil {
		// the webcam: timed by the same clock as the screen
		a = append(a, "-thread_queue_size", "64", "-use_wallclock_as_timestamps", "1", "-itsoffset", "-"+secs(p.T0),
			"-f", "dshow", "-rtbufsize", "256M", "-i", "video="+c.Device)
	}
	graph, vOut, aOut := p.filterGraph()
	a = append(a, "-filter_complex", graph, "-map", vOut)
	_, h, _ := p.outSize()
	a = append(a, VideoArgs(p.Encoder, p.Quality, p.FPS, h, p.NoBFrame)...)
	titles := p.TrackTitles()
	for i, o := range aOut {
		a = append(a, "-map", o)
		a = append(a, fmt.Sprintf("-metadata:s:a:%d", i), "title="+titles[i])
		disp := "0"
		if i == 0 {
			disp = "default"
		}
		a = append(a, fmt.Sprintf("-disposition:a:%d", i), disp)
	}
	if len(aOut) > 0 {
		a = append(a, "-c:a", "aac", "-b:a", "192k", "-ar", strconv.Itoa(sampleRate))
	}
	if p.Segment > 0 {
		return append(a, "-f", "segment", "-segment_time", strconv.Itoa(p.Segment), "-segment_format", "matroska",
			"-reset_timestamps", "1", "-segment_wrap", strconv.Itoa(max(p.Wrap, 2)), p.Out)
	}
	a = append(a, "-f", "matroska", p.Out)
	return a
}

// ReplaySegment is the length of one instant-replay piece (two keyframes).
const ReplaySegment = 4

// ReplayWrap is how many pieces are kept for a buffer of the given length.
func ReplayWrap(seconds int) int { return seconds/ReplaySegment + 3 }

// ReplayCutArgs turns the joined replay pieces into the final MP4: only the
// last seconds, stream copy (no quality loss).
func ReplayCutArgs(joined string, seconds int, out string, hevc bool, titles []string) []string {
	a := []string{"-hide_banner", "-loglevel", "error", "-y", "-sseof", "-" + strconv.Itoa(seconds), "-i", joined, "-map", "0", "-c", "copy"}
	if hevc {
		a = append(a, "-tag:v", "hvc1")
	}
	for i, t := range titles {
		a = append(a, fmt.Sprintf("-metadata:s:a:%d", i), "title="+t, fmt.Sprintf("-metadata:s:a:%d", i), "handler_name="+t)
	}
	return append(a, "-movflags", "+faststart", out)
}

// TrackTitles is the name of every audio track in file order.
func (p Plan) TrackTitles() []string {
	var t []string
	if p.Mix && len(p.Audio) > 1 {
		t = append(t, "Mix")
	}
	for _, in := range p.Audio {
		t = append(t, in.Title)
	}
	return t
}

// FinishArgs builds the command that turns the recorded segment(s) into the
// final MP4 (stream copy, no quality loss): one segment is remuxed, several
// are joined. chapters (may be "") is an FFMETADATA file with the markers.
func FinishArgs(list string, single bool, chapters, out string, hevc bool, titles []string) []string {
	a := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if single {
		a = append(a, "-i", list)
	} else {
		a = append(a, "-f", "concat", "-safe", "0", "-i", list)
	}
	if chapters != "" {
		a = append(a, "-f", "ffmetadata", "-i", chapters, "-map_chapters", "1")
	}
	a = append(a, "-map", "0", "-c", "copy")
	if hevc {
		a = append(a, "-tag:v", "hvc1") // the HEVC tag Apple/Premiere/QuickTime expect
	}
	for i, t := range titles {
		a = append(a, fmt.Sprintf("-metadata:s:a:%d", i), "title="+t, fmt.Sprintf("-metadata:s:a:%d", i), "handler_name="+t)
	}
	return append(a, "-movflags", "+faststart", out)
}

// ChaptersFile returns FFMETADATA text with one chapter per marker (seconds).
func ChaptersFile(markers []float64, total float64) string {
	if len(markers) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(";FFMETADATA1\n")
	if markers[0] > 0 { // players start the first chapter at 0: keep the markers at their real times
		fmt.Fprintf(&b, "[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=%d\ntitle=Start\n", int64(markers[0]*1000))
	}
	for i, m := range markers {
		end := total
		if i+1 < len(markers) {
			end = markers[i+1]
		}
		if end <= m {
			end = m + 1
		}
		fmt.Fprintf(&b, "[CHAPTER]\nTIMEBASE=1/1000\nSTART=%d\nEND=%d\ntitle=Marker %d\n", int64(m*1000), int64(end*1000), i+1)
	}
	return b.String()
}

// ConcatList returns an FFmpeg concat-demuxer list for the segment files.
func ConcatList(files []string) string {
	var b strings.Builder
	for _, f := range files {
		b.WriteString("file '" + strings.ReplaceAll(f, "'", `'\''`) + "'\n")
	}
	return b.String()
}

// ProbeArgs tests one encoder on a tiny generated clip.
func ProbeArgs(enc string, noB bool) []string {
	a := []string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=black:s=1280x720:r=60", "-frames:v", "10"}
	a = append(a, VideoArgs(enc, "balanced", 60, 720, noB)...)
	return append(a, "-f", "null", "-")
}
