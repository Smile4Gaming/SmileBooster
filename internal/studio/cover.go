package studio

import (
	"fmt"
	"math"
	"regexp"
)

// A cover hides a part of the picture (a name, the chat, a map): blurred, in
// big squares, or one colour. It is made from the finished picture, so what is
// under it is really gone from the saved video.

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// normCover keeps a cover whole inside the frame. The page does the same.
func (o *Overlay) normCover() {
	o.W, o.H = clamp(o.W, 0.02, 1), clamp(o.H, 0.02, 1)
	in := func(v, size float64) float64 { return clamp(v, size/2, 1-size/2) }
	o.X, o.Y = in(o.X, o.W), in(o.Y, o.H)
	for i := range o.Keys {
		o.Keys[i].X, o.Keys[i].Y = in(o.Keys[i].X, o.W), in(o.Keys[i].Y, o.H)
		o.Keys[i].Scale, o.Keys[i].Rot = 1, 0
	}
	o.In, o.Out, o.Loop, o.Rot = "none", "none", "", 0
}

// coverCell is the size of a square, from how strong the owner wants it (0..100).
func coverCell(amt float64, ow, oh int) float64 {
	return float64(min(ow, oh)) * (0.014 + 0.046*clamp(amt, 0, 100)/100)
}

func coverFilters(ov Overlay, ow, oh, j int, cur, next string) []string {
	w, h := min(max(even(ov.W*float64(ow)), 16), even(float64(ow))), min(max(even(ov.H*float64(oh)), 16), even(float64(oh)))
	pos := func(vals []float64, single float64, full, size int) string {
		if len(ov.Keys) == 0 {
			return fmt.Sprint(int(clamp(math.Round((single*float64(full)-float64(size)/2)/2)*2, 0, float64((full-size)/2*2))))
		}
		ts := make([]float64, len(ov.Keys))
		for i, k := range ov.Keys {
			ts[i], vals[i] = k.At, vals[i]*float64(full)-float64(size)/2
		}
		return fmt.Sprintf("2*round(clip(%s,0,%d)/2)", keyExpr(ts, vals, ov.KeyLin, fmt.Sprintf("(t-%s)", f3(ov.Start))), (full-size)/2*2)
	}
	xs, ys := make([]float64, len(ov.Keys)), make([]float64, len(ov.Keys))
	for i, k := range ov.Keys {
		xs[i], ys[i] = k.X, k.Y
	}
	x, y := pos(xs, ov.X, ow, w), pos(ys, ov.Y, oh, h)
	amt := 50.0
	if v, ok := ov.Style["amt"].(float64); ok {
		amt = v
	}
	cell := coverCell(amt, ow, oh)
	grid := func(size int, per float64) int { return max(2, int(math.Round(float64(size)*per/cell))) }
	var how string
	switch mode, _ := ov.Style["mode"].(string); mode {
	case "solid":
		c, _ := ov.Style["color"].(string)
		if !hexColor.MatchString(c) {
			c = "#000000"
		}
		how = fmt.Sprintf("drawbox=x=0:y=0:w=iw:h=ih:color=0x%s:t=fill", c[1:])
	case "pixel":
		how = fmt.Sprintf("format=yuv444p,scale=%d:%d:flags=area,scale=%d:%d:flags=neighbor", grid(w, 1), grid(h, 1), w, h)
	default:
		how = fmt.Sprintf("format=yuv444p,scale=%d:%d:flags=area,gblur=sigma=1.6,scale=%d:%d:flags=bicubic", grid(w, 2), grid(h, 2), w, h)
	}
	a, b, c := fmt.Sprintf("[cva%d]", j), fmt.Sprintf("[cvb%d]", j), fmt.Sprintf("[cvc%d]", j)
	return []string{
		cur + "split" + a + b,
		fmt.Sprintf("%scrop=w=%d:h=%d:x='%s':y='%s',%s%s", b, w, h, x, y, how, c),
		fmt.Sprintf("%s%soverlay=x='%s':y='%s':eval=frame:enable='between(t,%s,%s)'%s", a, c, x, y, f3(ov.Start), f3(ov.End), next),
	}
}
