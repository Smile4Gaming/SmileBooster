package recorder

import (
	"compress/gzip"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// CursorTrail is where the mouse was during a recording, for the studio's zoom
// that follows the mouse. T is seconds into the clip; X and Y are pixels on the
// recorded screen (before any scaling), -1 when the mouse was hidden or on
// another screen. A point is only kept when the mouse moved (or once a second).
type CursorTrail struct {
	W int       `json:"w"`
	H int       `json:"h"`
	T []float32 `json:"t"`
	X []int16   `json:"x"`
	Y []int16   `json:"y"`
}

// Add records one sample.
func (c *CursorTrail) Add(t float64, x, y int) {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		x, y = -1, -1
	}
	if n := len(c.T); n > 0 && int(c.X[n-1]) == x && int(c.Y[n-1]) == y && t-float64(c.T[n-1]) < 1 {
		return
	}
	c.T = append(c.T, float32(t))
	c.X = append(c.X, int16(x))
	c.Y = append(c.Y, int16(y))
}

// DropBefore forgets points older than t (the replay buffer keeps only the end).
func (c *CursorTrail) DropBefore(t float64) {
	i := 0
	for i < len(c.T) && float64(c.T[i]) < t {
		i++
	}
	if i > 0 {
		i-- // keep the last point before t: it says where the mouse was at t
		c.T, c.X, c.Y = append(c.T[:0], c.T[i:]...), append(c.X[:0], c.X[i:]...), append(c.Y[:0], c.Y[i:]...)
	}
}

// Window is the part between from and to, with times starting at 0.
func (c *CursorTrail) Window(from, to float64) CursorTrail {
	out := CursorTrail{W: c.W, H: c.H}
	for i, t := range c.T {
		ft := float64(t)
		if ft > to {
			break
		}
		if ft < from {
			if i+1 < len(c.T) && float64(c.T[i+1]) > from { // where it was at the start
				out.T, out.X, out.Y = append(out.T, 0), append(out.X, c.X[i]), append(out.Y, c.Y[i])
			}
			continue
		}
		out.T, out.X, out.Y = append(out.T, float32(ft-from)), append(out.X, c.X[i]), append(out.Y, c.Y[i])
	}
	return out
}

// Empty says nothing useful was recorded (mouse hidden all the time, e.g. in a shooter).
func (c *CursorTrail) Empty() bool {
	for _, x := range c.X {
		if x >= 0 {
			return false
		}
	}
	return true
}

// CursorFile is where a clip's trail is kept: in the program's data folder,
// not next to the video, so the recordings folder stays clean.
func CursorFile(dataDir, clip string) string {
	h := sha1.Sum([]byte(strings.ToLower(clip)))
	return filepath.Join(dataDir, "cursor", hex.EncodeToString(h[:8])+".json.gz")
}

// Save writes the trail (gzip JSON).
func (c *CursorTrail) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	err = json.NewEncoder(z).Encode(c)
	if e := z.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

// LoadCursor reads a saved trail.
func LoadCursor(path string) (CursorTrail, error) {
	var c CursorTrail
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return c, err
	}
	defer z.Close()
	err = json.NewDecoder(z).Decode(&c)
	return c, err
}
