package studio

import (
	"fmt"
	"math"
)

// PipSize is a video overlay's size in a picture of ow x oh: W of its width,
// with the video's own shape (a circle shows its square middle).
func PipSize(ov Overlay, m MediaItem, ow int) (w, h int) {
	w = int(math.Max(2, float64(even(ov.W*float64(ow)))))
	h = w
	if s, _ := ov.Style["shape"].(string); s != "circle" && m.W > 0 {
		h = int(math.Max(2, float64(even(float64(w)*float64(m.H)/float64(m.W)))))
	}
	return w, h
}

// MatteID names the table that takes a video's green (or blue) background away.
func MatteID(id string) string { return id + ":m" }

// pipOverlay puts a video over the video: sized, coloured, cut to its shape,
// with its border, turned and moved like any overlay. It gives the picture's
// next label and its sound's ("" when silent).
func pipOverlay(p *Project, o ExportOpts, ov Overlay, m OverlayMedia, j, fps int, cur string, args *[]string, nextIn *int, g *[]string) (string, string) {
	mi, ok := p.video(ov.Src)
	if !ok {
		return cur, ""
	}
	in := *nextIn
	*nextIn++
	length := ov.End - ov.Start
	if ov.Speed <= 0 {
		ov.Speed = 1
	}
	if o.HWDecode {
		*args = append(*args, "-hwaccel", "auto")
	}
	*args = append(*args, "-ss", f3(ov.From), "-t", f3(length*ov.Speed), "-i", ov.Src)
	w, h := PipSize(ov, mi, o.OW)
	crop := ""
	if w == h && mi.W != mi.H {
		crop = "crop='min(iw,ih)':'min(iw,ih)',"
	}
	lbl := fmt.Sprintf("[pip%d]", j)
	head := fmt.Sprintf("[%d:v:0]setpts=(PTS-STARTPTS)/%s,fps=%d,%sscale=%d:%d:flags=bicubic", in, f3(ov.Speed), fps, crop, w, h)
	if matte := o.Luts[MatteID(ov.ID)]; matte != "" { // its background goes: a second table says how much of each colour stays
		*g = append(*g, fmt.Sprintf("%s,split[ka%d][kb%d]", head, j, j),
			fmt.Sprintf("[ka%d]null%s,setsar=1,format=yuva420p[kc%d]", j, lutStep(o.Luts[ov.ID]), j),
			fmt.Sprintf("[kb%d]scale=in_color_matrix=bt709,format=gbrp,lut3d=file=%s,extractplanes=g,setsar=1[km%d]", j, FilterPath(matte), j),
			fmt.Sprintf("[kc%d][km%d]alphamerge%s", j, j, lbl))
		m.Mask = "" // no shape around someone cut out
	} else {
		*g = append(*g, fmt.Sprintf("%s%s,setsar=1,format=yuva420p%s", head, lutStep(o.Luts[ov.ID]), lbl))
	}
	if m.Mask != "" {
		*args = append(*args, "-i", m.Mask)
		*g = append(*g, fmt.Sprintf("[%d:v]format=gray,scale=%d:%d[pm%d]", *nextIn, w, h, j), fmt.Sprintf("%s[pm%d]alphamerge[pa%d]", lbl, j, j))
		*nextIn++
		lbl = fmt.Sprintf("[pa%d]", j)
	}
	if m.Frame != "" {
		*args = append(*args, "-i", m.Frame)
		*g = append(*g, fmt.Sprintf("[%d:v]format=rgba,scale=%d:%d[pf%d]", *nextIn, w, h, j), fmt.Sprintf("%sformat=rgba[pr%d]", lbl, j),
			fmt.Sprintf("[pr%d][pf%d]overlay=0:0:format=rgb[pb%d]", j, j, j))
		*nextIn++
		lbl = fmt.Sprintf("[pb%d]", j)
	}
	// turned and sized over time (one still point when it does not move)
	keys := ov.Keys
	if len(keys) == 0 {
		keys = []Key{{X: ov.X, Y: ov.Y, Scale: 1, Rot: ov.Rot}}
	}
	chain := lbl + "format=yuva420p"
	if len(ov.Keys) > 0 || ov.Rot != 0 {
		c, _, _ := keyedPiece(Segment{Speed: 1, Keys: keys, KeyLin: ov.KeyLin}, w, h, w, h)
		chain += c
	}
	chain += fmt.Sprintf(",setpts=PTS+%s/TB", f3(ov.Start))
	d := animDur(ov)
	if ov.In == "fade" || ov.In == "pop" {
		chain += fmt.Sprintf(",fade=t=in:st=%s:d=%s:alpha=1", f3(ov.Start), f3(d))
	}
	if ov.Out == "fade" || ov.Out == "pop" {
		chain += fmt.Sprintf(",fade=t=out:st=%s:d=%s:alpha=1", f3(ov.End-d), f3(d))
	}
	if ov.FadeIn > 0 {
		chain += fmt.Sprintf(",fade=t=in:st=%s:d=%s:alpha=1", f3(ov.Start), f3(ov.FadeIn))
	}
	if ov.FadeOut > 0 {
		chain += fmt.Sprintf(",fade=t=out:st=%s:d=%s:alpha=1", f3(ov.End-ov.FadeOut), f3(ov.FadeOut))
	}
	*g = append(*g, fmt.Sprintf("%s[ov%d]", chain, j))
	ts, xs, ys := make([]float64, len(keys)), make([]float64, len(keys)), make([]float64, len(keys))
	for i, k := range keys {
		ts[i], xs[i], ys[i] = k.At, k.X*float64(o.OW), k.Y*float64(o.OH)
	}
	tv := fmt.Sprintf("(t-%s)", f3(ov.Start))
	x := fmt.Sprintf("(%s)-overlay_w/2", keyExpr(ts, xs, ov.KeyLin, tv))
	y := fmt.Sprintf("(%s)-overlay_h/2", keyExpr(ts, ys, ov.KeyLin, tv))
	x, y = slideExpr(ov, x, y, float64(o.OW), float64(o.OH), d)
	next := fmt.Sprintf("[vo%d]", j)
	*g = append(*g, fmt.Sprintf("%s[ov%d]overlay=x='%s':y='%s':eval=frame:eof_action=pass:enable='between(t,%s,%s)'%s",
		cur, j, x, y, f3(ov.Start), f3(ov.End), next))
	snd := ""
	if ov.Vol > 0 && mi.Audio > 0 {
		snd = fmt.Sprintf("[ps%d]", j)
		fx := ""
		if a := atempo(ov.Speed); a != "" {
			fx = "," + a
		}
		if ov.FadeIn > 0 {
			fx += ",afade=t=in:d=" + f3(ov.FadeIn)
		}
		if ov.FadeOut > 0 {
			fx += fmt.Sprintf(",afade=t=out:st=%s:d=%s", f3(length-ov.FadeOut), f3(ov.FadeOut))
		}
		*g = append(*g, fmt.Sprintf("[%d:a:0]asetpts=PTS-STARTPTS,aformat=sample_rates=48000:channel_layouts=stereo%s,volume=%s,adelay=delays=%d:all=1,apad=whole_dur=%s%s",
			in, fx, f3(float64(ov.Vol)/100), int(math.Round(ov.Start*1000)), f3(p.OutDuration()), snd))
	}
	return next, snd
}
