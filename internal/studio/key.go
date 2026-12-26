package studio

import "fmt"

// keyedOut makes piece k with its background taken away: what stays of it is
// put, as it sits in the frame, over a colour or a picture (back, an input).
func keyedOut(s Segment, cut, matte, lut, back string, k, sw, sh, w, h, fps int, dur float64) []string {
	pl, x, y := "", "0", "0"
	if len(s.Keys) > 0 {
		c, kx, ky := keyedPiece(s, sw, sh, w, h)
		pl, x, y = ",format=yuva420p"+c, kx, ky
	} else {
		pl, x, y = ","+lookFilter(s.Look, sw, sh, w, h), lookPos(s.Look, w, true), lookPos(s.Look, h, false)
	}
	behind := fmt.Sprintf("%sscale=%d:%d,setsar=1,format=yuv420p[bg%d]", back, w, h, k)
	if back == "" {
		c := "#000000"
		if hexColor.MatchString(s.Key.BgC) {
			c = s.Key.BgC
		}
		behind = fmt.Sprintf("color=c=0x%s:s=%dx%d:r=%d:d=%s,scale=out_color_matrix=bt709:out_range=tv,format=yuv420p[bg%d]", c[1:], w, h, fps, f3(dur), k)
	}
	return []string{
		fmt.Sprintf("%s,split[ka%d_s][kb%d_s]", cut, k, k),
		fmt.Sprintf("[ka%d_s]null%s,setsar=1,format=yuva420p[kc%d_s]", k, lutStep(lut), k),
		fmt.Sprintf("[kb%d_s]scale=in_color_matrix=bt709,format=gbrp,lut3d=file=%s,extractplanes=g,setsar=1[km%d_s]", k, FilterPath(matte), k),
		fmt.Sprintf("[kc%d_s][km%d_s]alphamerge%s[pl%d]", k, k, pl, k),
		behind,
		fmt.Sprintf("[bg%d][pl%d]overlay=x='%s':y='%s':eval=frame:shortest=1:eof_action=pass,format=yuv420p,setsar=1%s[v%d]", k, k, x, y, pieceFades(s, false), k),
	}
}
