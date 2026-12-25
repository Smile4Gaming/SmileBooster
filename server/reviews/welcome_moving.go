package main

import (
	"bytes"
	_ "embed"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"net/http"
	"sync"
)

// The moving welcome picture. welcome-moving.png holds every frame, one under
// the other, in one palette whose last place is left free: it marks what did
// not change since the frame before, which keeps the picture small.

//go:embed welcome-moving.png
var welcomeMoving []byte

const (
	movingFrames = 24
	movingDelay  = 8       // hundredths of a second
	movingScale  = 0.78125 // of the still picture's size
	movingClear  = 255
)

var movingArt = sync.OnceValues(func() (*image.Paletted, error) {
	im, err := png.Decode(bytes.NewReader(welcomeMoving))
	if err != nil {
		return nil, err
	}
	p, ok := im.(*image.Paletted)
	if !ok || p.Rect.Dy()%movingFrames != 0 {
		return nil, errors.New("welcome-moving.png is not as expected")
	}
	pal := make(color.Palette, movingClear, movingClear+1)
	for i := range pal {
		pal[i] = color.RGBA{A: 255}
	}
	copy(pal, p.Palette)
	p.Palette = append(pal, color.RGBA{})
	return p, nil
})

// movingBusy lets two pictures be made at a time.
var movingBusy = make(chan struct{}, 2)

func (a *welcomeArt) renderMoving(name string) (*gif.GIF, error) {
	all, err := movingArt()
	if err != nil {
		return nil, err
	}
	at := func(v int) int { return int(float64(v)*movingScale + .5) }
	mask := a.nameMask(name, at(nameCenterX), at(nameCenterY), at(nameWidth), nameScale*movingScale)
	solid := all.Palette[:movingClear]
	near := map[[2]uint8]uint8{} // (colour, strength) to the closest colour
	w, h := all.Rect.Dx(), all.Rect.Dy()/movingFrames
	out := &gif.GIF{Config: image.Config{ColorModel: all.Palette, Width: w, Height: h}}
	shown := make([]uint8, w*h)
	for f := range movingFrames {
		full := make([]uint8, w*h)
		for y := range h {
			copy(full[y*w:(y+1)*w], all.Pix[(f*h+y)*all.Stride:])
		}
		for y := mask.Rect.Min.Y; y < mask.Rect.Max.Y; y++ {
			for x := mask.Rect.Min.X; x < mask.Rect.Max.X; x++ {
				al := mask.GrayAt(x, y).Y
				if al == 0 || x < 0 || y < 0 || x >= w || y >= h {
					continue
				}
				k := [2]uint8{full[y*w+x], al}
				v, ok := near[k]
				if !ok {
					v = uint8(solid.Index(nameOver(color.RGBAModel.Convert(solid[k[0]]).(color.RGBA), al)))
					near[k] = v
				}
				full[y*w+x] = v
			}
		}
		im := image.NewPaletted(image.Rect(0, 0, w, h), all.Palette)
		for i, v := range full {
			if f > 0 && v == shown[i] {
				v = movingClear
			}
			im.Pix[i] = v
		}
		shown = full
		out.Image = append(out.Image, im)
		out.Delay = append(out.Delay, movingDelay)
		out.Disposal = append(out.Disposal, gif.DisposalNone)
	}
	return out, nil
}

func serveWelcomeMoving(w http.ResponseWriter, name string) {
	movingBusy <- struct{}{}
	defer func() { <-movingBusy }()
	a, err := welcome()
	if err != nil {
		http.Error(w, "picture", http.StatusInternalServerError)
		return
	}
	g, err := a.renderMoving(name)
	var b bytes.Buffer
	if err == nil {
		err = gif.EncodeAll(&b, g)
	}
	if err != nil {
		http.Error(w, "picture", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/gif")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Robots-Tag", "noindex")
	_, _ = w.Write(b.Bytes())
}
