package studio

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// xfadeName maps the transitions offered in the studio to FFmpeg's xfade.
var xfadeName = map[string]string{
	"fade": "fade", "fadeblack": "fadeblack", "whip": "smoothleft", "zoom": "zoomin",
	"glitch": "pixelize", "dissolve": "dissolve", "slide": "slideleft",
}

// the other transitions are called by FFmpeg's own names
func init() {
	for _, n := range strings.Fields(`fadewhite fadegrays hblur wipeleft wiperight wipeup wipedown wipetl wipetr wipebl wipebr
		diagtl diagtr diagbl diagbr radial slideright slideup slidedown smoothright smoothup smoothdown
		coverleft coverright coverup coverdown revealleft revealright revealup revealdown
		circleopen circleclose circlecrop vertopen vertclose horzopen horzclose squeezeh squeezev
		hlslice hrslice vuslice vdslice`) {
		xfadeName[n] = n
	}
}

// OverlayMedia is what the page drew for one overlay.
type OverlayMedia struct {
	ID   string
	List string // concat list of drawn frames (PNG), times from the overlay's start
	// the same frames and how long each shows, to make the list for a part of the video
	Files []string
	Durs  []float64
	GIF   string // or an animated picture the owner added
	// a video over the video: its shape (white shows) and its border, both WxH
	Mask, Frame string
	W, H        int // size of the frames in pixels
}

// ExportOpts are the choices for one export.
type ExportOpts struct {
	OW, OH      int // final size
	FPS         int
	Encoder     string // e.g. h264_nvenc
	NoB         bool
	Quality     string  // high | balanced | small
	TargetMB    float64 // fit under this size (Discord); 0 = by quality
	HWDecode    bool    // decode on the graphics card
	Overlays    []OverlayMedia
	Luts        map[string]string // colour table file of a piece or a video overlay, by its id
	Backs       map[string]string // the picture behind a piece whose background is taken away, by its id
	CaptionList string            // concat list of caption pictures (OW x CaptionH), from 0
	CaptionY    int
	CapFiles    []string // the caption pictures and how long each shows (to make the list for a part)
	CapDurs     []float64
	Only        string             // "v" = only the picture, "a" = only the sound ("" = both)
	Card        bool               // the picture never leaves an NVIDIA card (only when CardFits)
	Starts      map[string]float64 // when known, reading starts right at what is used: see StreamStarts
	Pace        Pace               // a quicker step of the encoder that was found to look the same (empty = the usual)
	GraphFile   string             // the filter graph is written here (too long for a command line)
	GraphFlag   string             // "-/filter_complex" (FFmpeg 7+) or "-filter_complex_script"
	Out         string
	Format      *Format // the file's type and settings; nil = MP4 with the options above
	VideoArgs   func(enc, q string, fps, h int, noB bool) []string
}

func f3(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

// atempo changes speed without changing pitch (each step 0.5 .. 2).
func atempo(s float64) string {
	var parts []string
	for s > 2.0001 {
		parts = append(parts, "atempo=2")
		s /= 2
	}
	for s < 0.4999 {
		parts = append(parts, "atempo=0.5")
		s /= 0.5
	}
	if math.Abs(s-1) > 0.001 {
		parts = append(parts, "atempo="+f3(s))
	}
	return strings.Join(parts, ",")
}

func even(v float64) int { return int(math.Round(v/2)) * 2 }

// ErrNothing means there is nothing left to export.
var ErrNothing = errors.New("nothing to export")

// BuildExport writes the filter graph to o.GraphFile and returns FFmpeg's
// arguments. Video: decoded (on the graphics card when asked), zoom, pieces
// with speed and transitions, 9:16, size, overlays, captions; encoded with
// the chosen (graphics card) encoder. Sound: each source with its volume and
// mutes, music ducked under the mic, sound effects, then a limiter.
func BuildExport(p *Project, o ExportOpts, zoom []ZoomPart) ([]string, error) {
	p.Normalize()
	n := len(p.Segments)
	if n == 0 {
		return nil, ErrNothing
	}
	fps := o.FPS
	if fps <= 0 {
		fps = p.FPS
	}
	var g []string
	args := []string{"-hide_banner", "-loglevel", "error", "-nostats", "-progress", "pipe:1", "-y"}
	// the videos the pieces come from: an input each, in the order they first appear
	reads := p.reads(o.Starts)
	readOf := make([]*read, n)
	for _, r := range reads {
		if o.Card {
			args = append(args, "-hwaccel", "cuda", "-hwaccel_output_format", "cuda")
		} else if o.HWDecode && o.Only != "a" {
			args = append(args, "-hwaccel", "auto")
		}
		if r.off > 0 {
			args = append(args, "-ss", f3(r.off))
		}
		if r.long > 0 {
			args = append(args, "-t", f3(r.long))
		}
		args = append(args, "-i", cmp.Or(r.src, p.Source))
		for _, i := range r.segs {
			readOf[i] = r
		}
	}
	nextIn := len(reads)

	// ---- video: zoom (the opened clip), then the pieces
	vIn := make([]string, n) // each piece's label, split off its video
	for ri, r := range reads {
		if len(r.segs) == 0 {
			continue
		}
		head := fmt.Sprintf("[%d:v]setpts=PTS-STARTPTS", ri)
		if r.off > 0 { // counted from where reading starts, so every frame keeps its own time
			head = fmt.Sprintf("[%d:v]setpts=PTS-%s/TB", ri, strconv.FormatFloat(o.Starts[startKey(cmp.Or(r.src, p.Source), "v")], 'f', 6, 64))
		}
		if o.Card { // a copy of each frame, so the decoder's own few places are free again
			head += fmt.Sprintf(",fps=%d,scale_cuda=format=yuv420p:passthrough=0", p.FPS)
		} else if r.src == "" {
			head += fmt.Sprintf(",fps=%d", p.FPS)
			if z := ZoomFilter(shiftZoom(zoom, r.off), p.Width, p.Height); z != "" {
				head += "," + strings.ReplaceAll(z, "[zm", fmt.Sprintf("[zm%d_", ri))
			}
		}
		var outs []string
		for _, i := range r.segs {
			vIn[i] = fmt.Sprintf("[sv%d]", i)
			outs = append(outs, vIn[i])
		}
		if len(outs) > 1 {
			head += fmt.Sprintf(",split=%d", len(outs))
		}
		g = append(g, head+strings.Join(outs, ""))
	}
	pcs := p.pieces()
	sar := ""
	if len(pcs) > n || p.mixed() { // gaps and other videos: every piece gets the same pixel shape so they join
		sar = ",setsar=1"
	}
	for k, pc := range pcs {
		if pc.seg < 0 {
			g = append(g, fmt.Sprintf("color=c=black:s=%dx%d:r=%d:d=%s,format=yuv420p,setsar=1[v%d]", p.Width, p.Height, fps, f3(pc.dur), k))
			continue
		}
		s := p.Segments[pc.seg]
		sw, sh := p.Width, p.Height
		if s.Src != "" {
			if m, ok := p.video(s.Src); ok && m.W > 0 && m.H > 0 {
				sw, sh = m.W, m.H
			}
		}
		cut := fmt.Sprintf("%strim=start=%s:end=%s,setpts=(PTS-STARTPTS)/%s,fps=%d", vIn[pc.seg], f3(s.In-readOf[pc.seg].off), f3(s.Out-readOf[pc.seg].off), f3(s.Speed), fps)
		if matte := o.Luts[MatteID(s.ID)]; s.Key != nil && matte != "" {
			back := ""
			if f := o.Backs[s.ID]; f != "" {
				args = append(args, "-loop", "1", "-framerate", strconv.Itoa(fps), "-t", f3(pc.dur+1), "-i", f)
				back = fmt.Sprintf("[%d:v]", nextIn)
				nextIn++
			}
			g = append(g, keyedOut(s, cut, matte, o.Luts[s.ID], back, k, sw, sh, p.Width, p.Height, fps, pc.dur)...)
			continue
		}
		cut += lutStep(o.Luts[s.ID])
		if o.Card {
			g = append(g, fmt.Sprintf("%s[v%d]", cut, k))
			continue
		}
		if s.Look.plain() && len(s.Keys) == 0 && sw == p.Width && sh == p.Height {
			g = append(g, fmt.Sprintf("%s,format=yuv420p%s%s[v%d]", cut, sar, pieceFades(s, false), k))
			continue
		}
		if len(s.Keys) > 0 { // moving over time: turned, sized and placed on every frame
			pl, x, y := keyedPiece(s, sw, sh, p.Width, p.Height)
			g = append(g, fmt.Sprintf("%s%s[pl%d]", cut, pl, k),
				fmt.Sprintf("color=c=black:s=%dx%d:r=%d:d=%s,format=yuv420p[bg%d]", p.Width, p.Height, fps, f3(pc.dur), k),
				fmt.Sprintf("[bg%d][pl%d]overlay=x='%s':y='%s':eval=frame:shortest=1:eof_action=pass,format=yuv420p,setsar=1%s[v%d]",
					k, k, x, y, pieceFades(s, false), k))
			continue
		}
		// made to the frame's size: scaled, turned, placed on black
		g = append(g, fmt.Sprintf("%s,%s[pl%d]", cut, lookFilter(s.Look, sw, sh, p.Width, p.Height), k),
			fmt.Sprintf("color=c=black:s=%dx%d:r=%d:d=%s,format=yuv420p[bg%d]", p.Width, p.Height, fps, f3(pc.dur), k),
			fmt.Sprintf("[bg%d][pl%d]overlay=x=%s:y=%s:shortest=1:eof_action=pass,format=yuv420p,setsar=1%s[v%d]",
				k, k, lookPos(s.Look, p.Width, true), lookPos(s.Look, p.Height, false), pieceFades(s, false), k))
	}
	vj := joinPieces(&g, pcs, "v", false)

	// ---- picture size / 9:16
	vb := "[vb]"
	switch {
	case p.Vertical.On:
		g = append(g, verticalFilter(p, vj, o.OW, o.OH)+vb)
	case o.OW != p.Width || o.OH != p.Height:
		g = append(g, fmt.Sprintf("%sscale=%d:%d:flags=bicubic,setsar=1%s", vj, o.OW, o.OH, vb))
	default:
		g = append(g, vj+"null"+vb)
	}

	// ---- overlays
	cur := vb
	var pipSound []string // the sound of videos over the video
	byID := map[string]OverlayMedia{}
	for _, m := range o.Overlays {
		byID[m.ID] = m
	}
	for j, ov := range p.Overlays {
		m, ok := byID[ov.ID]
		if ov.Kind == "video" {
			if ov.VT > 0 && ov.VT <= len(p.VTracks) {
				if p.VTracks[ov.VT-1].Hide {
					continue
				}
				if p.VTracks[ov.VT-1].Mute {
					ov.Vol = 0
				}
			}
			var snd string
			cur, snd = pipOverlay(p, o, ov, m, j, fps, cur, &args, &nextIn, &g)
			if snd != "" {
				pipSound = append(pipSound, snd)
			}
			continue
		}
		if ov.Kind == "cover" {
			next := fmt.Sprintf("[vo%d]", j)
			g = append(g, coverFilters(ov, o.OW, o.OH, j, cur, next)...)
			cur = next
			continue
		}
		if !ok || (m.List == "" && m.GIF == "") {
			continue
		}
		in := nextIn
		nextIn++
		chain := ""
		if m.GIF != "" {
			args = append(args, "-ignore_loop", "0", "-i", m.GIF)
			chain = fmt.Sprintf("[%d:v]scale=%d:-2,format=rgba,setpts=PTS-STARTPTS+%s/TB", in, even(ov.W*float64(o.OW)), f3(ov.Start))
		} else {
			args = append(args, "-f", "concat", "-safe", "0", "-i", m.List)
			chain = fmt.Sprintf("[%d:v]format=rgba,setpts=PTS-STARTPTS+%s/TB", in, f3(ov.Start))
		}
		d := animDur(ov)
		if m.GIF == "" && (ov.In == "fade" || ov.Out == "fade") { // one drawn picture lasts seconds: the fade needs a picture for every frame, or it stays as clear as its first moment
			chain += fmt.Sprintf(",fps=%d", fps)
		}
		if ov.In == "fade" || (m.GIF != "" && ov.In == "pop") {
			chain += fmt.Sprintf(",fade=t=in:st=%s:d=%s:alpha=1", f3(ov.Start), f3(d))
		}
		if ov.Out == "fade" || (m.GIF != "" && ov.Out == "pop") {
			chain += fmt.Sprintf(",fade=t=out:st=%s:d=%s:alpha=1", f3(ov.End-d), f3(d))
		}
		lbl := fmt.Sprintf("[ov%d]", j)
		g = append(g, chain+lbl)
		cx, cy := ov.X*float64(o.OW), ov.Y*float64(o.OH)
		x := fmt.Sprintf("%s-overlay_w/2", f3(cx))
		y := fmt.Sprintf("%s-overlay_h/2", f3(cy))
		if len(ov.Keys) > 0 { // moving over time (its size and turn are in the drawn frames)
			ts, xs, ys := make([]float64, len(ov.Keys)), make([]float64, len(ov.Keys)), make([]float64, len(ov.Keys))
			for i, kk := range ov.Keys {
				ts[i], xs[i], ys[i] = kk.At, kk.X*float64(o.OW), kk.Y*float64(o.OH)
			}
			tv := fmt.Sprintf("(t-%s)", f3(ov.Start))
			x = fmt.Sprintf("(%s)-overlay_w/2", keyExpr(ts, xs, ov.KeyLin, tv))
			y = fmt.Sprintf("(%s)-overlay_h/2", keyExpr(ts, ys, ov.KeyLin, tv))
		}
		x, y = slideExpr(ov, x, y, float64(o.OW), float64(o.OH), d)
		next := fmt.Sprintf("[vo%d]", j)
		g = append(g, fmt.Sprintf("%s%soverlay=x='%s':y='%s':eval=frame:eof_action=pass:enable='between(t,%s,%s)'%s",
			cur, lbl, x, y, f3(ov.Start), f3(ov.End), next))
		cur = next
	}
	if o.CaptionList != "" && p.Captions.On && len(p.Captions.Lines) > 0 {
		in := nextIn
		nextIn++
		args = append(args, "-f", "concat", "-safe", "0", "-i", o.CaptionList)
		g = append(g, fmt.Sprintf("[%d:v]format=rgba,setpts=PTS-STARTPTS[capv]", in))
		g = append(g, fmt.Sprintf("%s[capv]overlay=x=0:y=%d:eof_action=pass[vcap]", cur, o.CaptionY))
		cur = "[vcap]"
	}
	pix := "yuv420p"
	if o.Format != nil {
		pix = o.Format.PixFmt()
	}
	if o.Card {
		g = append(g, cur+"null[vout]")
	} else {
		g = append(g, cur+p.edgeFade(false)+"format="+pix+"[vout]")
	}
	if o.Only == "v" {
		if err := os.WriteFile(o.GraphFile, []byte(strings.Join(keepFor(g, []string{"[vout]"}), ";\n")), 0o644); err != nil {
			return nil, err
		}
		args = append(args, cmp.Or(o.GraphFlag, "-/filter_complex"), o.GraphFile, "-map", "[vout]", "-an")
		return append(append(args, encodeArgs(o, p.OutDuration())...), o.Out), nil
	}

	// ---- sound: every source through the pieces
	// audio tracks with music go down while the mic talks
	var ducked []int
	inRow := map[int][]int{} // track -> its sounds (index in p.Audio)
	for j, a := range p.Audio {
		inRow[a.Track] = append(inRow[a.Track], j)
	}
	for r := 0; r < len(p.Rows) || r <= maxKey(inRow); r++ {
		for _, j := range inRow[r] {
			if p.Audio[j].Kind == "music" && p.RowFor(p.Audio[j]).Gain() > 0 {
				ducked = append(ducked, r)
				break
			}
		}
	}
	var voice []string
	mic := p.MicTrack()
	micOut := ""
	firstTrack := -1 // the first track that is heard: a video's only sound goes there
	for k, t := range p.Tracks {
		if !t.Mute && t.Volume > 0 {
			firstTrack = k
			break
		}
	}
	for k, t := range p.Tracks {
		if t.Mute || t.Volume == 0 {
			if k == mic {
				mic = -1
			}
			continue
		}
		// this track's sound from each video: the opened clip's own stream, and
		// from another video the stream that matches (an OBS recording with the
		// same tracks), or its only sound on the first track
		aIn := map[int]string{}
		for ri, r := range reads {
			if len(r.segs) == 0 {
				continue
			}
			ms := t.Stream
			if r.src != "" {
				m, _ := p.video(r.src)
				if ms = mediaStream(m, t, k == firstTrack); ms < 0 {
					continue
				}
			}
			at := "PTS-STARTPTS"
			if r.off > 0 {
				at = "PTS-" + strconv.FormatFloat(o.Starts[startKey(cmp.Or(r.src, p.Source), "a"+strconv.Itoa(ms))], 'f', 6, 64) + "/TB"
			}
			head := fmt.Sprintf("[%d:a:%d]asetpts=%s,aformat=sample_rates=48000:channel_layouts=stereo", ri, ms, at)
			var outs []string
			for _, i := range r.segs {
				aIn[i] = fmt.Sprintf("[t%dr%d]", k, i)
				outs = append(outs, aIn[i])
			}
			if len(outs) > 1 {
				head += fmt.Sprintf(",asplit=%d", len(outs))
			}
			g = append(g, head+strings.Join(outs, ""))
		}
		for pk, pc := range pcs {
			from, ok := aIn[pc.seg]
			if pc.seg < 0 || !ok { // a gap, or a video with no sound for this track: silence
				g = append(g, fmt.Sprintf("anullsrc=r=48000:cl=stereo,atrim=duration=%s[t%da%d]", f3(pc.dur), k, pk))
				continue
			}
			s := p.Segments[pc.seg]
			vol := float64(t.Volume) / 100
			for _, m := range s.Mute {
				if m == k {
					vol = 0
				}
			}
			chain := fmt.Sprintf("%satrim=start=%s:end=%s,asetpts=PTS-STARTPTS", from, f3(s.In-readOf[pc.seg].off), f3(s.Out-readOf[pc.seg].off))
			if a := atempo(s.Speed); a != "" {
				chain += "," + a
			}
			chain += fmt.Sprintf(",volume=%s%s[t%da%d]", f3(vol), pieceFades(s, true), k, pk)
			g = append(g, chain)
		}
		out := joinPieces(&g, pcs, fmt.Sprintf("t%da", k), true)
		if fx := FxChain(t.Fx); fx != "" { // the track's own filters (before the mic ducks the music); an echo's tail is cut
			g = append(g, fmt.Sprintf("%s%s,atrim=end=%s[t%dfx]", out, fx, f3(p.OutDuration()), k))
			out = fmt.Sprintf("[t%dfx]", k)
		}
		if k == mic && (p.Duck > 0) && len(ducked) > 0 { // one copy of the mic for each track it ducks
			sc := ""
			for _, r := range ducked {
				sc += fmt.Sprintf("[micsc%d]", r)
			}
			g = append(g, fmt.Sprintf("%sasplit=%d[mic%d]%s", out, len(ducked)+1, k, sc))
			out = fmt.Sprintf("[mic%d]", k)
			micOut = "[micsc"
		}
		voice = append(voice, out)
	}
	dur := p.OutDuration()
	if len(voice) == 0 {
		g = append(g, fmt.Sprintf("anullsrc=r=48000:cl=stereo,atrim=duration=%s[voice]", f3(dur)))
	} else if len(voice) == 1 {
		g = append(g, voice[0]+"anull[voice]")
	} else {
		g = append(g, strings.Join(voice, "")+fmt.Sprintf("amix=inputs=%d:normalize=0:duration=longest:dropout_transition=0[voice]", len(voice)))
	}

	// ---- placed sounds, mixed per audio track (its volume, mute and filters)
	rowIn := map[int][]string{}
	for j, a := range p.Audio {
		in := nextIn
		nextIn++
		args = append(args, "-i", a.File)
		c := fmt.Sprintf("[%d:a]atrim=start=%s:duration=%s,asetpts=PTS-STARTPTS,aformat=sample_rates=48000:channel_layouts=stereo,volume=%s",
			in, f3(a.In), f3(a.Len), f3(float64(a.Volume)/100))
		if a.FadeIn > 0 {
			c += ",afade=t=in:d=" + f3(a.FadeIn)
		}
		if a.FadeOut > 0 {
			c += fmt.Sprintf(",afade=t=out:st=%s:d=%s", f3(a.Len-a.FadeOut), f3(a.FadeOut))
		}
		ms := int(math.Round(a.Start * 1000))
		c += fmt.Sprintf(",adelay=delays=%d:all=1,apad=whole_dur=%s", ms, f3(dur))
		lbl := fmt.Sprintf("[au%d]", j)
		g = append(g, c+lbl)
		rowIn[a.Track] = append(rowIn[a.Track], lbl)
	}
	mixIn := []string{"[voice]"}
	for r := 0; r <= maxKey(inRow); r++ {
		ins := rowIn[r]
		if len(ins) == 0 {
			continue
		}
		row := p.RowFor(AudioClip{Track: r})
		bus := fmt.Sprintf("[row%d]", r)
		chain := "anull"
		if gain := row.Gain(); gain != 1 {
			chain = "volume=" + f3(gain)
		}
		if len(ins) == 1 {
			g = append(g, ins[0]+chain+bus)
		} else {
			g = append(g, strings.Join(ins, "")+fmt.Sprintf("amix=inputs=%d:normalize=0:duration=longest,%s%s", len(ins), chain, bus))
		}
		if fx := FxChain(row.fx()); fx != "" { // the track's filters; an echo's tail is cut
			g = append(g, fmt.Sprintf("%s%s,atrim=end=%s[row%dfx]", bus, fx, f3(dur), r))
			bus = fmt.Sprintf("[row%dfx]", r)
		}
		if micOut != "" && containsInt(ducked, r) {
			// strong compression keyed by the mic; "mix" sets how far it goes down
			g = append(g, fmt.Sprintf("%s%s%d]sidechaincompress=threshold=0.02:ratio=20:attack=30:release=450:mix=%s[row%dd]",
				bus, micOut, r, f3(float64(p.Duck)/100), r))
			bus = fmt.Sprintf("[row%dd]", r)
		}
		mixIn = append(mixIn, bus)
	}
	mixIn = append(mixIn, pipSound...)
	loud := loudChain(p.Loud) + p.edgeFade(true) // the whole sound evened to the platform's loudness, then the video's own fade
	if len(mixIn) == 1 {
		g = append(g, "[voice]alimiter=limit=0.97:level=0"+loud+"[aout]")
	} else {
		g = append(g, strings.Join(mixIn, "")+fmt.Sprintf("amix=inputs=%d:normalize=0:duration=first:dropout_transition=0,alimiter=limit=0.97:level=0%s[aout]", len(mixIn), loud))
	}

	var tail []string
	if o.Format != nil {
		g, tail = o.Format.OutArgs(g, o.Encoder, o.FPS, o.OH, o.NoB, dur)
	}
	if o.Only == "a" {
		g = keepFor(g, []string{"[aout]"})
	}
	graph := strings.Join(g, ";\n")
	if err := os.WriteFile(o.GraphFile, []byte(graph), 0o644); err != nil {
		return nil, err
	}
	flag := o.GraphFlag
	if flag == "" {
		flag = "-/filter_complex"
	}
	if o.Format != nil {
		return append(append(append(args, flag, o.GraphFile), tail...), o.Out), nil
	}
	if o.Only == "a" {
		return append(args, flag, o.GraphFile, "-map", "[aout]", "-vn", "-c:a", "aac", "-b:a", "192k", "-ar", "48000", o.Out), nil
	}
	args = append(args, flag, o.GraphFile, "-map", "[vout]", "-map", "[aout]")
	args = append(args, encodeArgs(o, dur)...)
	args = append(args, "-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-movflags", "+faststart", o.Out)
	return args, nil
}

func maxKey(m map[int][]int) int {
	n := -1
	for k := range m {
		if k > n {
			n = k
		}
	}
	return n
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// animDur is how long an overlay takes to come in or go out.
func animDur(o Overlay) float64 { return math.Min(0.35, (o.End-o.Start)/3) }

// slideExpr moves an overlay in from (or out to) one side.
func slideExpr(o Overlay, x, y string, ow, oh, d float64) (string, string) {
	off := func(kind string) (dx, dy float64) {
		switch kind {
		case "slide-left": // comes from the right, moving left
			return ow * 0.3, 0
		case "slide-right":
			return -ow * 0.3, 0
		case "slide-up":
			return 0, oh * 0.3
		case "slide-down":
			return 0, -oh * 0.3
		}
		return 0, 0
	}
	ix, iy := off(o.In)
	ox, oy := off(o.Out)
	ox, oy = -ox, -oy // goes out the way it is heading
	pin := fmt.Sprintf("pow(1-min(1,max(0,(t-%s)/%s)),2)", f3(o.Start), f3(d))
	pout := fmt.Sprintf("pow(min(1,max(0,(t-%s)/%s)),2)", f3(o.End-d), f3(d))
	if ix != 0 || ox != 0 {
		x += fmt.Sprintf("+%s*%s+%s*%s", f3(ix), pin, f3(ox), pout)
	}
	if iy != 0 || oy != 0 {
		y += fmt.Sprintf("+%s*%s+%s*%s", f3(iy), pin, f3(oy), pout)
	}
	return x, y
}

// edgeFade is the whole video's fade from black at the start and to black at
// the end: "fade=...," before the last picture step, or ",afade=..." for the sound.
func (p *Project) edgeFade(audio bool) string {
	f := p.Fade
	if !f.fades() || (audio && f.NoSound) || (!audio && f.NoPicture) {
		return ""
	}
	name, parts := "fade", []string{}
	if audio {
		name = "afade"
	}
	if f.In > 0 {
		parts = append(parts, fmt.Sprintf("%s=t=in:st=0:d=%s", name, f3(f.In)))
	}
	if f.Out > 0 {
		parts = append(parts, fmt.Sprintf("%s=t=out:st=%s:d=%s", name, f3(math.Max(0, p.OutDuration()-f.Out)), f3(f.Out)))
	}
	if audio {
		return "," + strings.Join(parts, ",")
	}
	return strings.Join(parts, ",") + ","
}

// mediaStream is which sound stream of another video plays on a track: the
// same one as in the opened clip when the video has it (an OBS recording with
// the same tracks), else its first sound on the first heard track; -1 = none.
func mediaStream(m MediaItem, t Track, first bool) int {
	switch {
	case m.Audio > t.Stream && m.Audio > 1:
		return t.Stream
	case first && m.Audio > 0:
		return 0
	}
	return -1
}

// lookFilter scales and turns a piece (sw x sh) for a frame of w x h: the
// whole picture fitted (or filling the frame), times its own size, turned
// around its middle with see-through corners.
func lookFilter(l *Look, sw, sh, w, h int) string {
	fit := math.Min(float64(w)/float64(sw), float64(h)/float64(sh))
	scale, rot := 1.0, 0.0
	if l != nil {
		if l.Fit == "fill" {
			fit = math.Max(float64(w)/float64(sw), float64(h)/float64(sh))
		}
		if l.Scale > 0 {
			scale = l.Scale
		}
		rot = l.Rot
	}
	k := fit * scale
	if big := math.Max(float64(sw), float64(sh)) * k; big > 8192 { // FFmpeg's limit for a picture
		k *= 8192 / big
	}
	even := func(v float64) int { return max(2, int(math.Round(v/2))*2) }
	f := fmt.Sprintf("scale=%d:%d:flags=bicubic,format=yuva420p", even(float64(sw)*k), even(float64(sh)*k))
	if r := math.Mod(rot, 360); r != 0 {
		a := f3(r * math.Pi / 180)
		f += fmt.Sprintf(",rotate=a=%s:ow=rotw(%s):oh=roth(%s):c=black@0", a, a, a)
	}
	return f
}

// keyExpr is a value moving through points as an FFmpeg expression of tv: it
// holds before the first point and after the last, and between two points it
// changes gradually (smooth at both ends, or in a straight line).
func keyExpr(ts, vs []float64, lin bool, tv string) string {
	var b strings.Builder
	b.WriteString(f3(vs[0]))
	for i := 1; i < len(vs); i++ {
		d := vs[i] - vs[i-1]
		if math.Abs(d) < 1e-6 {
			continue
		}
		span := ts[i] - ts[i-1]
		var u string
		if span < 1e-3 {
			u = fmt.Sprintf("gte(%s,%s)", tv, f3(ts[i]))
		} else {
			u = fmt.Sprintf("clip((%s-%s)/%s,0,1)", tv, f3(ts[i-1]), f3(span))
			if !lin {
				u = fmt.Sprintf("%s*%s*(3-2*%s)", u, u, u)
			}
		}
		fmt.Fprintf(&b, "+(%s)*%s", f3(d), u)
	}
	return b.String()
}

// keyedPiece is the picture steps of a piece that moves over time, and where
// it sits (overlay x and y): turned first, then sized on every frame.
func keyedPiece(s Segment, sw, sh, w, h int) (chain, x, y string) {
	n := len(s.Keys)
	ts, xs, ys, ss, rs := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	turns := false
	for i, k := range s.Keys {
		ts[i] = (k.At - s.In) / s.Speed // the points are in source time; t runs in the piece's own time
		xs[i], ys[i], ss[i], rs[i] = k.X*float64(w), k.Y*float64(h), k.Scale, k.Rot*math.Pi/180
		turns = turns || k.Rot != 0
	}
	fit := math.Min(float64(w)/float64(sw), float64(h)/float64(sh))
	if s.Look != nil && s.Look.Fit == "fill" {
		fit = math.Max(float64(w)/float64(sw), float64(h)/float64(sh))
	}
	big := math.Max(float64(sw), float64(sh))
	if turns {
		chain = fmt.Sprintf(",format=yuva420p,rotate=a='%s':ow='hypot(iw,ih)':oh='hypot(iw,ih)':c=black@0", keyExpr(ts, rs, s.KeyLin, "t"))
		big = math.Hypot(float64(sw), float64(sh))
	}
	k := fmt.Sprintf("min(%s*(%s),%s)", f3(fit), keyExpr(ts, ss, s.KeyLin, "t"), f3(8192/big)) // FFmpeg's limit for a picture
	chain += fmt.Sprintf(",scale=w='max(2,trunc(iw*%s/2)*2)':h='max(2,trunc(ih*%s/2)*2)':eval=frame:flags=bicubic", k, k)
	x = fmt.Sprintf("%s+(%s)-overlay_w/2", f3(float64(w)/2), keyExpr(ts, xs, s.KeyLin, "t"))
	y = fmt.Sprintf("%s+(%s)-overlay_h/2", f3(float64(h)/2), keyExpr(ts, ys, s.KeyLin, "t"))
	return chain, x, y
}

// lookPos is where a piece sits on the frame (an overlay x or y): centred,
// moved by the look's offset.
func lookPos(l *Look, size int, x bool) string {
	off := 0.0
	if l != nil {
		if x {
			off = l.X
		} else {
			off = l.Y
		}
	}
	if x {
		return fmt.Sprintf("(main_w-overlay_w)/2+%s", f3(off*float64(size)))
	}
	return fmt.Sprintf("(main_h-overlay_h)/2+%s", f3(off*float64(size)))
}

// pieceFades is a piece's own fade from/to black (or its sound's rise and fall).
func pieceFades(s Segment, audio bool) string {
	f, out := "fade", ""
	if audio {
		f = "afade"
	}
	if s.FadeIn > 0 {
		out += fmt.Sprintf(",%s=t=in:st=0:d=%s", f, f3(s.FadeIn))
	}
	if s.FadeOut > 0 {
		out += fmt.Sprintf(",%s=t=out:st=%s:d=%s", f, f3(math.Max(0, s.Dur()-s.FadeOut)), f3(s.FadeOut))
	}
	return out
}

// piece is one stretch of the final video: a part of the source, or a gap
// (black, no sound) before a part.
type piece struct {
	seg   int // index in Segments; -1 for a gap
	dur   float64
	trans *Transition
}

// pieces lists the final video's stretches in order, gaps included.
func (p *Project) pieces() []piece {
	var out []piece
	for i, s := range p.Segments {
		if s.Gap > 0 {
			out = append(out, piece{seg: -1, dur: s.Gap})
		}
		out = append(out, piece{seg: i, dur: s.Dur(), trans: s.Trans})
	}
	if len(p.Segments) > 0 { // a video on a track above plays on after the main one: over black
		if tail := p.topEnd() - p.mainEnd(); tail > 0.02 {
			out = append(out, piece{seg: -1, dur: tail})
		}
	}
	return out
}

// joinPieces joins the labelled pieces [<pfx>0], [<pfx>1] ... in order: runs
// without a transition are concatenated, transitions cross-fade. Returns the
// label of the result.
func joinPieces(g *[]string, pcs []piece, pfx string, audio bool) string {
	n := len(pcs)
	lbl := func(i int) string { return fmt.Sprintf("[%s%d]", pfx, i) }
	// xfade wants both sides in the same time base: concat changes it, so
	// every block is put back on the frame grid
	tb := map[bool]string{true: "anull", false: "settb=AVTB"}[audio]
	cat := func(ins []string, out string) {
		if len(ins) == 1 {
			*g = append(*g, ins[0]+tb+out)
			return
		}
		v, a := 1, 0
		if audio {
			v, a = 0, 1
		}
		*g = append(*g, strings.Join(ins, "")+fmt.Sprintf("concat=n=%d:v=%d:a=%d,%s", len(ins), v, a, tb)+out)
	}
	// blocks of pieces joined by plain cuts
	var blocks [][]int
	for i := 0; i < n; i++ {
		if i == 0 || pcs[i].trans != nil {
			blocks = append(blocks, []int{i})
		} else {
			blocks[len(blocks)-1] = append(blocks[len(blocks)-1], i)
		}
	}
	durs := make([]float64, len(blocks))
	outs := make([]string, len(blocks))
	for b, ids := range blocks {
		var ins []string
		for _, i := range ids {
			ins = append(ins, lbl(i))
			durs[b] += pcs[i].dur
		}
		outs[b] = fmt.Sprintf("[%sb%d]", pfx, b)
		cat(ins, outs[b])
	}
	cur, curDur := outs[0], durs[0]
	for b := 1; b < len(blocks); b++ {
		t := pcs[blocks[b][0]].trans
		next := fmt.Sprintf("[%sx%d]", pfx, b)
		if audio {
			// fade out, fade in, mixed over each other. (acrossfade drops the
			// sound when the next piece comes from earlier in the source: it
			// takes that piece's early end for its own.)
			fa, fb := fmt.Sprintf("[%sfo%d]", pfx, b), fmt.Sprintf("[%sfi%d]", pfx, b)
			*g = append(*g, fmt.Sprintf("%safade=t=out:st=%s:d=%s%s", cur, f3(curDur-t.Dur), f3(t.Dur), fa),
				fmt.Sprintf("%safade=t=in:st=0:d=%s,adelay=delays=%dS:all=1%s", outs[b], f3(t.Dur), int(math.Round((curDur-t.Dur)*48000)), fb),
				fmt.Sprintf("%s%samix=inputs=2:normalize=0:duration=longest:dropout_transition=0%s", fa, fb, next))
		} else {
			*g = append(*g, fmt.Sprintf("%s%sxfade=transition=%s:duration=%s:offset=%s%s",
				cur, outs[b], xfadeName[t.Type], f3(t.Dur), f3(curDur-t.Dur), next))
		}
		curDur += durs[b] - t.Dur
		cur = next
	}
	return cur
}

// blurDark blurs a picture and makes it a little darker. (boxblur and eq are not
// in the free FFmpeg that comes with the program.)
const blurDark = "gblur=sigma=7:steps=2,lutyuv=y='max(val-18,16)'"

// verticalFilter makes the 9:16 picture from the joined video.
func verticalFilter(p *Project, in string, ow, oh int) string {
	sw, sh := p.Width, p.Height
	game := p.Vertical.Game
	if game == nil {
		game = &Rect{X: sw / 4, Y: 0, W: sw / 2, H: sh}
	}
	gcx, gcy := float64(game.X)+float64(game.W)/2, float64(game.Y)+float64(game.H)/2
	// a crop of the source with the given aspect, around the game's centre
	cropAround := func(aspect float64) string {
		h := float64(sh)
		w := h * aspect
		if w > float64(sw) {
			w = float64(sw)
			h = w / aspect
		}
		x := math.Min(math.Max(gcx-w/2, 0), float64(sw)-w)
		y := math.Min(math.Max(gcy-h/2, 0), float64(sh)-h)
		return fmt.Sprintf("crop=%d:%d:%d:%d", even(w), even(h), even(x), even(y))
	}
	switch p.Vertical.Layout {
	case "split":
		c := p.Vertical.Cam
		camH := even(math.Min(float64(ow)*float64(c.H)/float64(c.W), float64(oh)*0.42))
		gameH := oh - camH
		return fmt.Sprintf("%ssplit=2[vc1][vc2];[vc1]crop=%d:%d:%d:%d,scale=%d:%d,setsar=1[vtop];[vc2]%s,scale=%d:%d,setsar=1[vbot];[vtop][vbot]vstack=inputs=2",
			in, c.W, c.H, c.X, c.Y, ow, camH, cropAround(float64(ow)/float64(gameH)), ow, gameH)
	case "crop":
		return fmt.Sprintf("%s%s,scale=%d:%d,setsar=1", in, cropAround(float64(ow)/float64(oh)), ow, oh)
	}
	// blur: the whole picture in the middle, a blurred copy behind it
	fgH := even(float64(ow) * float64(sh) / float64(sw))
	qw, qh := max(even(float64(ow)/4), 40), max(even(float64(oh)/4), 40) // blurred small: the same look, far less work
	return fmt.Sprintf("%ssplit=2[vb1][vb2];[vb1]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,%s,scale=%d:%d:flags=bicubic,setsar=1[vbg];[vb2]scale=%d:%d,setsar=1[vfg];[vbg][vfg]overlay=(W-w)/2:(H-h)/2",
		in, qw, qh, qw, qh, blurDark, ow, oh, ow, fgH)
}

// encodeArgs are the video encoder options: by quality, or fitted to a size.
func encodeArgs(o ExportOpts, dur float64) []string {
	var a []string
	if o.TargetMB > 0 && dur > 0 {
		kbps := int(o.TargetMB*8*1024*0.92/dur) - 160 // room for the sound and the file itself
		kbps = max(kbps, 250)
		a = []string{"-c:v", o.Encoder, "-b:v", fmt.Sprintf("%dk", kbps), "-maxrate", fmt.Sprintf("%dk", kbps*13/10), "-bufsize", fmt.Sprintf("%dk", kbps*2)}
		if strings.HasSuffix(o.Encoder, "_nvenc") {
			a = append(a, "-preset", "p6", "-rc", "vbr", "-multipass", "fullres")
		}
		a = append(a, "-g", strconv.Itoa(o.FPS*2))
	} else if o.VideoArgs != nil {
		a = o.Pace.apply(o.VideoArgs(o.Encoder, o.Quality, o.FPS, o.OH, o.NoB))
	} else {
		a = []string{"-c:v", o.Encoder}
	}
	if strings.HasPrefix(o.Encoder, "hevc") {
		a = append(a, "-tag:v", "hvc1")
	}
	return append(a, "-r", strconv.Itoa(o.FPS))
}

// ConcatList writes an FFmpeg concat list: each picture shown for its time.
// The last picture is listed twice (FFmpeg ignores the last duration).
func ConcatList(path string, files []string, durs []float64) error {
	var b strings.Builder
	b.WriteString("ffconcat version 1.0\n")
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	for i, f := range files {
		fmt.Fprintf(&b, "file %s\nduration %s\n", q(f), strconv.FormatFloat(durs[i], 'f', 4, 64))
	}
	if len(files) > 0 {
		fmt.Fprintf(&b, "file %s\n", q(files[len(files)-1]))
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}
