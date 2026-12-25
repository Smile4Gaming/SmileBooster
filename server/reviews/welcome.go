package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"strings"
	"sync"
)

// The picture the Discord server greets new members with: the channel's
// picture with WELCOME on it, and the member's name written under that.
// The bot asks for /api/welcome/<name>.jpg, or .gif for the moving one. Discord user names are plain
// letters, digits, "_" and ".", so the letters come from one picture
// (Russo One, SIL Open Font License) and no font library is needed.

//go:embed welcome-bg.png
var welcomeBG []byte

//go:embed welcome-font.png
var welcomeFont []byte

//go:embed welcome-font.json
var welcomeMetrics []byte

type welcomeArt struct {
	bg     *image.RGBA
	font   *image.Gray
	H      int          `json:"h"`
	Pad    int          `json:"pad"`
	Glyphs [][3]float64 `json:"glyphs"` // x, cell width, advance; from the space on
}

const (
	nameMax     = 32  // longest Discord user name
	nameCenterX = 760 // under the word WELCOME
	nameCenterY = 312
	nameWidth   = 450
	nameScale   = 0.72
)

var welcome = sync.OnceValues(func() (*welcomeArt, error) {
	a := &welcomeArt{}
	if err := json.Unmarshal(welcomeMetrics, a); err != nil {
		return nil, err
	}
	bg, _, err := image.Decode(bytes.NewReader(welcomeBG))
	if err != nil {
		return nil, err
	}
	a.bg = image.NewRGBA(bg.Bounds())
	draw.Draw(a.bg, a.bg.Bounds(), bg, image.Point{}, draw.Src)
	f, _, err := image.Decode(bytes.NewReader(welcomeFont))
	if err != nil {
		return nil, err
	}
	a.font = image.NewGray(f.Bounds())
	draw.Draw(a.font, a.font.Bounds(), f, image.Point{}, draw.Src)
	return a, nil
})

// welcomeName keeps only what can be drawn.
func welcomeName(v string) string {
	v = strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return -1
		}
		return r
	}, v)
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "{") { // the bot did not fill the name in
		return ""
	}
	if len(v) > nameMax {
		v = v[:nameMax]
	}
	return v
}

// nameMask is the name as it lands on the picture: how strong each pixel is,
// centred on (cx, cy) and never wider than width.
func (a *welcomeArt) nameMask(name string, cx, cy, width int, scale float64) *image.Gray {
	total := 0.0
	for i := 0; i < len(name); i++ {
		total += a.Glyphs[name[i]-' '][2]
	}
	if total == 0 {
		return image.NewGray(image.Rectangle{})
	}
	// The name on one line at full size, then shrunk onto the picture.
	line := image.NewGray(image.Rect(0, 0, int(total)+2*a.Pad+2, a.H))
	x := 0.0
	for i := 0; i < len(name); i++ {
		g := a.Glyphs[name[i]-' ']
		for py := 0; py < a.H; py++ {
			for px := 0; px < int(g[1]); px++ {
				dx := int(x+0.5) + px
				if dx >= line.Rect.Dx() {
					break
				}
				if v := a.font.GrayAt(int(g[0])+px, py).Y; v > line.GrayAt(dx, py).Y {
					line.SetGray(dx, py, color.Gray{Y: v})
				}
			}
		}
		x += g[2]
	}
	if total*scale > float64(width) {
		scale = float64(width) / total
	}
	w, h := int(float64(line.Rect.Dx())*scale), int(float64(a.H)*scale)
	x0, y0 := cx-w/2, cy-h/2
	out := image.NewGray(image.Rect(x0, y0, x0+w, y0+h))
	const n = 4 // samples a side for each pixel
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sum := 0
			for sy := 0; sy < n; sy++ {
				for sx := 0; sx < n; sx++ {
					sum += int(line.GrayAt(int((float64(x)+(float64(sx)+.5)/n)/scale), int((float64(y)+(float64(sy)+.5)/n)/scale)).Y)
				}
			}
			out.SetGray(x0+x, y0+y, color.Gray{Y: uint8(sum / (n * n))})
		}
	}
	return out
}

// nameOver puts the name's red over a colour, as strong as al.
func nameOver(c color.RGBA, al uint8) color.RGBA {
	mix := func(b, f int) uint8 { return uint8((b*(255-int(al)) + f*int(al)) / 255) }
	return color.RGBA{mix(int(c.R), 235), mix(int(c.G), 40), mix(int(c.B), 45), 255}
}

func (a *welcomeArt) render(name string) *image.RGBA {
	out := image.NewRGBA(a.bg.Bounds())
	copy(out.Pix, a.bg.Pix)
	m := a.nameMask(name, nameCenterX, nameCenterY, nameWidth, nameScale)
	for y := m.Rect.Min.Y; y < m.Rect.Max.Y; y++ {
		for x := m.Rect.Min.X; x < m.Rect.Max.X; x++ {
			if al := m.GrayAt(x, y).Y; al > 0 {
				out.SetRGBA(x, y, nameOver(out.RGBAAt(x, y), al))
			}
		}
	}
	return out
}

func serveWelcome(w http.ResponseWriter, r *http.Request) {
	if name, ok := strings.CutSuffix(r.PathValue("file"), ".gif"); ok {
		serveWelcomeMoving(w, welcomeName(name))
		return
	}
	a, err := welcome()
	if err != nil {
		http.Error(w, "picture", http.StatusInternalServerError)
		return
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, a.render(welcomeName(strings.TrimSuffix(r.PathValue("file"), ".jpg"))), &jpeg.Options{Quality: 92}); err != nil {
		http.Error(w, "picture", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Robots-Tag", "noindex")
	_, _ = w.Write(b.Bytes())
}
