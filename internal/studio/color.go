package studio

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// Color is how the colours of a video are changed: a ready look (or the
// owner's own LUT file) at some strength, over a few basic settings. The page
// turns it into a colour table; the preview and the saving use the same one.
type Color struct {
	Look   string  `json:"look,omitempty"`   // a ready look, or "file"
	File   string  `json:"file,omitempty"`   // the LUT file, for "file"
	Amount float64 `json:"amount,omitempty"` // strength of the look, 1..100
	Bright float64 `json:"bright,omitempty"` // -100..100
	Con    float64 `json:"con,omitempty"`
	Sat    float64 `json:"sat,omitempty"`
	Warm   float64 `json:"warm,omitempty"`
}

func (c *Color) normalize() *Color {
	if c == nil {
		return nil
	}
	n := *c
	for _, v := range []*float64{&n.Bright, &n.Con, &n.Sat, &n.Warm} {
		*v = math.Round(clamp(*v, -100, 100))
	}
	n.Amount = math.Round(clamp(n.Amount, 0, 100))
	if n.Look != "file" {
		n.File = ""
	}
	if n.Look == "" || n.Amount == 0 || (n.Look == "file" && n.File == "") {
		n.Look, n.File, n.Amount = "", "", 0
	}
	if n == (Color{}) {
		return nil
	}
	return &n
}

// LutSize is the colour table's steps per side.
const LutSize = 33

// WriteCube writes a colour table (LutSize³ RGB bytes, red changing fastest,
// in base64) as a .cube file for FFmpeg.
func WriteCube(path, data string) error {
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return err
	}
	if len(b) != LutSize*LutSize*LutSize*3 {
		return errors.New("bad colour table")
	}
	var s strings.Builder
	fmt.Fprintf(&s, "LUT_3D_SIZE %d\n", LutSize)
	for i := 0; i < len(b); i += 3 {
		fmt.Fprintf(&s, "%.5f %.5f %.5f\n", float64(b[i])/255, float64(b[i+1])/255, float64(b[i+2])/255)
	}
	return os.WriteFile(path, []byte(s.String()), 0o644)
}

// ReadCube reads a .cube file (3D or 1D) into a colour table of LutSize steps.
func ReadCube(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	n, one := 0, false
	lo, hi := [3]float64{0, 0, 0}, [3]float64{1, 1, 1}
	var v [][3]float64
	nums := func(p []string) ([3]float64, bool) {
		var o [3]float64
		if len(p) < 3 {
			return o, false
		}
		for i := range o {
			x, err := strconv.ParseFloat(p[i], 64)
			if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
				return o, false
			}
			o[i] = x
		}
		return o, true
	}
	bad := errors.New("not a LUT file")
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Fields(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if len(p) == 0 || strings.HasPrefix(p[0], "#") {
			continue
		}
		switch p[0] {
		case "LUT_3D_SIZE", "LUT_1D_SIZE":
			if len(p) < 2 {
				return nil, bad
			}
			n, _ = strconv.Atoi(p[1])
			one = p[0] == "LUT_1D_SIZE"
			if n < 2 || (!one && n > 129) || n > 65536 {
				return nil, bad
			}
		case "DOMAIN_MIN":
			if o, ok := nums(p[1:]); ok {
				lo = o
			}
		case "DOMAIN_MAX":
			if o, ok := nums(p[1:]); ok {
				hi = o
			}
		default:
			if o, ok := nums(p); ok {
				if v = append(v, o); len(v) > 129*129*129 {
					return nil, bad
				}
			}
		}
	}
	if sc.Err() != nil || n == 0 || (one && len(v) != n) || (!one && len(v) != n*n*n) {
		return nil, bad
	}
	out := make([]byte, 0, LutSize*LutSize*LutSize*3)
	at := func(x float64, c int) (int, float64) { // where 0..1 falls in the file's own steps
		d := hi[c] - lo[c]
		if d <= 0 {
			d = 1
		}
		q := clamp((x-lo[c])/d, 0, 1) * float64(n-1)
		i := int(math.Min(math.Floor(q), float64(n-2)))
		return i, q - float64(i)
	}
	put := func(x float64) { out = append(out, byte(math.Round(clamp(x, 0, 1)*255))) }
	for b := 0; b < LutSize; b++ {
		for g := 0; g < LutSize; g++ {
			for r := 0; r < LutSize; r++ {
				in := [3]float64{float64(r) / (LutSize - 1), float64(g) / (LutSize - 1), float64(b) / (LutSize - 1)}
				if one {
					for c := 0; c < 3; c++ {
						i, k := at(in[c], c)
						put(v[i][c]*(1-k) + v[i+1][c]*k)
					}
					continue
				}
				ri, rk := at(in[0], 0)
				gi, gk := at(in[1], 1)
				bi, bk := at(in[2], 2)
				for c := 0; c < 3; c++ {
					sum := 0.0
					for q := 0; q < 8; q++ {
						x, y, z := q&1, q>>1&1, q>>2&1
						w := (rk*float64(x) + (1-rk)*float64(1-x)) * (gk*float64(y) + (1-gk)*float64(1-y)) * (bk*float64(z) + (1-bk)*float64(1-z))
						if w > 0 {
							sum += w * v[(bi+z)*n*n+(gi+y)*n+ri+x][c]
						}
					}
					put(sum)
				}
			}
		}
	}
	return out, nil
}

// lutStep is the picture step that applies a colour table (the colours go
// through RGB and back by the same rule).
func lutStep(path string) string {
	if path == "" {
		return ""
	}
	return ",scale=in_color_matrix=bt709,format=gbrp,lut3d=file=" + FilterPath(path) + ",scale=out_color_matrix=bt709:out_range=tv,format=yuv420p"
}
