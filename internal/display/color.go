// Package display changes screen colours (brightness, contrast, gamma per colour
// channel and NVIDIA digital vibrance), like the NVIDIA control panel does, and
// saves each setting as an ICC profile that Windows Color Management can use.
package display

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"unicode/utf16"

	"gamebooster/internal/config"
)

// Ramp is a gamma ramp: 256 steps for red, green and blue (0-65535).
type Ramp [3][256]uint16

// RampFor turns a colour setting into the ramp the graphics card uses.
// Contrast pivots around mid grey, brightness shifts the level, then gamma bends it.
func RampFor(c config.ColorAdjust) Ramp {
	c = c.Clamp()
	var r Ramp
	for ch := 0; ch < 3; ch++ {
		b := float64(c.Brightness[ch]-50) / 100 // -0.5 .. +0.5
		k := float64(c.Contrast[ch]) / 50       // 0 .. 2
		g := c.Gamma[ch]
		for i := 0; i < 256; i++ {
			x := float64(i) / 255
			v := (x-0.5)*k + 0.5 + b
			v = math.Min(1, math.Max(0, v))
			v = math.Pow(v, 1/g)
			r[ch][i] = uint16(math.Round(v * 65535))
		}
	}
	return r
}

// Identity is the ramp that changes nothing.
func Identity() Ramp { return RampFor(config.NeutralColor()) }

// Close reports whether two ramps are the same within a small tolerance (Windows
// and drivers round the values they hand back).
func Close(a, b Ramp) bool {
	for ch := 0; ch < 3; ch++ {
		for i := 0; i < 256; i++ {
			d := int(a[ch][i]) - int(b[ch][i])
			if d > 600 || d < -600 {
				return false
			}
		}
	}
	return true
}

// ICC builds a small ICC v2 display profile (sRGB primaries, gamma 2.2) whose
// "vcgt" tag holds the ramp, so Windows loads the same colours at sign-in when the
// profile is the screen's default and "Use Windows display calibration" is on.
func ICC(name string, r Ramp) []byte {
	be := binary.BigEndian
	s15 := func(v float64) []byte {
		b := make([]byte, 4)
		be.PutUint32(b, uint32(int32(math.Round(v*65536))))
		return b
	}
	xyz := func(x, y, z float64) []byte {
		b := []byte("XYZ \x00\x00\x00\x00")
		b = append(b, s15(x)...)
		b = append(b, s15(y)...)
		return append(b, s15(z)...)
	}
	desc := func(text string) []byte {
		ascii := []byte(text + "\x00")
		var b bytes.Buffer
		b.WriteString("desc\x00\x00\x00\x00")
		_ = binary.Write(&b, be, uint32(len(ascii)))
		b.Write(ascii)
		b.Write(make([]byte, 4+4+2+1+67)) // no Unicode / ScriptCode text
		return b.Bytes()
	}
	text := func(t string) []byte { return append([]byte("text\x00\x00\x00\x00"), []byte(t+"\x00")...) }
	curve := func(gamma float64) []byte {
		b := []byte("curv\x00\x00\x00\x00\x00\x00\x00\x01")
		g := make([]byte, 2)
		be.PutUint16(g, uint16(math.Round(gamma*256)))
		return append(b, g...)
	}
	var vcgt bytes.Buffer
	vcgt.WriteString("vcgt\x00\x00\x00\x00")
	_ = binary.Write(&vcgt, be, uint32(0)) // table
	_ = binary.Write(&vcgt, be, [3]uint16{3, 256, 2})
	_ = binary.Write(&vcgt, be, r)

	trc := curve(2.2)
	tags := []struct {
		sig  string
		data []byte
	}{
		{"desc", desc(name)},
		{"cprt", text("Made with Smile Booster")},
		{"wtpt", xyz(0.9642, 1.0, 0.8249)},
		{"rXYZ", xyz(0.4361, 0.2225, 0.0139)},
		{"gXYZ", xyz(0.3851, 0.7169, 0.0971)},
		{"bXYZ", xyz(0.1431, 0.0606, 0.7141)},
		{"rTRC", trc},
		{"gTRC", trc},
		{"bTRC", trc},
		{"vcgt", vcgt.Bytes()},
	}
	pad := func(n int) int { return (n + 3) &^ 3 }
	off := 128 + 4 + 12*len(tags)
	var table, body bytes.Buffer
	_ = binary.Write(&table, be, uint32(len(tags)))
	for _, t := range tags {
		table.WriteString(t.sig)
		_ = binary.Write(&table, be, uint32(off+body.Len()))
		_ = binary.Write(&table, be, uint32(len(t.data)))
		body.Write(t.data)
		body.Write(make([]byte, pad(len(t.data))-len(t.data)))
	}
	size := 128 + table.Len() + body.Len()
	h := make([]byte, 128)
	be.PutUint32(h[0:], uint32(size))
	be.PutUint32(h[8:], 0x02100000) // version 2.1
	copy(h[12:], "mntr")
	copy(h[16:], "RGB ")
	copy(h[20:], "XYZ ")
	be.PutUint16(h[24:], 2026)
	be.PutUint16(h[26:], 1)
	be.PutUint16(h[28:], 1)
	copy(h[36:], "acsp")
	copy(h[40:], "MSFT")
	copy(h[68:], s15(0.9642))
	copy(h[72:], s15(1.0))
	copy(h[76:], s15(0.8249))
	copy(h[80:], "SMBT")
	out := append(h, table.Bytes()...)
	return append(out, body.Bytes()...)
}

// ProfileFileName is the file name of a profile in Windows' colour folder.
func ProfileFileName(name string) string {
	clean := make([]rune, 0, len(name))
	for _, r := range name {
		if r < 32 || bytes.ContainsRune([]byte(`<>:"/\|?*`), r) {
			r = '_'
		}
		clean = append(clean, r)
	}
	return "Smile Booster - " + string(clean) + ".icm"
}

// ICCInfo describes a colour profile file.
type ICCInfo struct {
	File     string `json:"file"`
	Name     string `json:"name"`
	Display  bool   `json:"display"` // a display (monitor) profile
	Linked   bool   `json:"linked"`  // linked to the chosen screen in Color Management
	HasCurve bool   `json:"hasCurve"`
	ramp     *Ramp
}

// Ramp returns the profile's calibration curve (nil when it has none).
func (i ICCInfo) Curve() *Ramp { return i.ramp }

// ParseICC reads the description, device class and calibration curve ("vcgt")
// of an ICC profile. ok is false when the data is not an ICC profile.
func ParseICC(b []byte) (info ICCInfo, ok bool) {
	be := binary.BigEndian
	if len(b) < 132 || string(b[36:40]) != "acsp" {
		return info, false
	}
	info.Display = string(b[12:16]) == "mntr"
	n := int(be.Uint32(b[128:]))
	for i := 0; i < n && 132+12*i+12 <= len(b); i++ {
		e := b[132+12*i:]
		sig, off, size := string(e[:4]), int(be.Uint32(e[4:])), int(be.Uint32(e[8:]))
		if off < 0 || size < 8 || off+size > len(b) {
			continue
		}
		t := b[off : off+size]
		switch sig {
		case "desc":
			info.Name = iccText(t)
		case "vcgt":
			if r := iccVcgt(t); r != nil {
				info.ramp, info.HasCurve = r, true
			}
		}
	}
	return info, true
}

func iccText(t []byte) string {
	be := binary.BigEndian
	switch string(t[:4]) {
	case "desc":
		if len(t) < 12 {
			return ""
		}
		n := int(be.Uint32(t[8:]))
		if 12+n > len(t) {
			n = len(t) - 12
		}
		return strings.TrimRight(string(t[12:12+n]), "\x00 ")
	case "mluc":
		if len(t) < 28 || be.Uint32(t[8:]) == 0 {
			return ""
		}
		ln, off := int(be.Uint32(t[20:])), int(be.Uint32(t[24:]))
		if off+ln > len(t) || ln < 2 {
			return ""
		}
		u := make([]uint16, ln/2)
		for i := range u {
			u[i] = be.Uint16(t[off+2*i:])
		}
		return strings.TrimRight(string(utf16.Decode(u)), "\x00 ")
	case "text":
		return strings.TrimRight(string(t[8:]), "\x00 ")
	}
	return ""
}

func iccVcgt(t []byte) *Ramp {
	be := binary.BigEndian
	if len(t) < 12 || string(t[:4]) != "vcgt" {
		return nil
	}
	var r Ramp
	switch be.Uint32(t[8:]) {
	case 0: // table
		if len(t) < 18 {
			return nil
		}
		ch, count, size := int(be.Uint16(t[12:])), int(be.Uint16(t[14:])), int(be.Uint16(t[16:]))
		if (ch != 1 && ch != 3) || count < 2 || (size != 1 && size != 2) || len(t) < 18+ch*count*size {
			return nil
		}
		val := func(c, i int) float64 {
			p := 18 + (c*count+i)*size
			if size == 1 {
				return float64(t[p]) / 255
			}
			return float64(be.Uint16(t[p:])) / 65535
		}
		for c := 0; c < 3; c++ {
			src := c
			if ch == 1 {
				src = 0
			}
			for i := 0; i < 256; i++ {
				x := float64(i) * float64(count-1) / 255
				lo := int(x)
				hi := min(lo+1, count-1)
				f := x - float64(lo)
				v := val(src, lo)*(1-f) + val(src, hi)*f
				r[c][i] = uint16(math.Round(math.Min(1, math.Max(0, v)) * 65535))
			}
		}
	case 1: // formula: gamma, min, max per channel (s15.16)
		if len(t) < 12+36 {
			return nil
		}
		f := func(p int) float64 { return float64(int32(be.Uint32(t[p:]))) / 65536 }
		for c := 0; c < 3; c++ {
			g, lo, hi := f(12+12*c), f(16+12*c), f(20+12*c)
			if g <= 0 {
				return nil
			}
			for i := 0; i < 256; i++ {
				v := lo + (hi-lo)*math.Pow(float64(i)/255, g)
				r[c][i] = uint16(math.Round(math.Min(1, math.Max(0, v)) * 65535))
			}
		}
	default:
		return nil
	}
	return &r
}

// IsOurs reports whether a profile file was made by Smile Booster.
func IsOurs(file string) bool { return strings.HasPrefix(file, "Smile Booster - ") }

// RampToSlice / RampFromSlice store a ramp in the settings file.
func RampToSlice(r Ramp) []uint16 {
	out := make([]uint16, 0, 768)
	for c := 0; c < 3; c++ {
		out = append(out, r[c][:]...)
	}
	return out
}

func RampFromSlice(v []uint16) (*Ramp, bool) {
	if len(v) != 768 {
		return nil, false
	}
	var r Ramp
	for c := 0; c < 3; c++ {
		copy(r[c][:], v[256*c:256*(c+1)])
	}
	return &r, true
}
