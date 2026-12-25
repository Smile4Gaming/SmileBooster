// Package qr draws a QR code (byte mode, medium error correction, up to 213
// letters), so a phone's camera can open a link shown on the screen.
package qr

import (
	"errors"
	"fmt"
	"strings"
)

// per version 1..10 at level M: check bytes in a block, then the blocks as
// count and data bytes, twice.
var layout = [11][5]int{{}, {10, 1, 16, 0, 0}, {16, 1, 28, 0, 0}, {26, 1, 44, 0, 0}, {18, 2, 32, 0, 0}, {24, 2, 43, 0, 0},
	{16, 4, 27, 0, 0}, {18, 4, 31, 0, 0}, {22, 2, 38, 2, 39}, {22, 3, 36, 2, 37}, {26, 4, 43, 1, 44}}

var align = [11][]int{{}, {}, {6, 18}, {6, 22}, {6, 26}, {6, 30}, {6, 34}, {6, 22, 38}, {6, 24, 42}, {6, 26, 46}, {6, 28, 50}}

var expT, logT [256]int

func init() {
	x := 1
	for i := range 255 {
		expT[i], logT[x] = x, i
		if x <<= 1; x > 255 {
			x ^= 0x11d
		}
	}
	expT[255] = expT[0]
}

func mul(a, b int) int {
	if a == 0 || b == 0 {
		return 0
	}
	return expT[(logT[a]+logT[b])%255]
}

func check(data []byte, n int) []byte {
	gen := []int{1}
	for i := range n {
		next := make([]int, len(gen)+1)
		for k, g := range gen {
			next[k] ^= g
			next[k+1] ^= mul(g, expT[i])
		}
		gen = next
	}
	rem := make([]int, len(data)+n)
	for i, b := range data {
		rem[i] = int(b)
	}
	for i := range data {
		if f := rem[i]; f != 0 {
			for k, g := range gen {
				rem[i+k] ^= mul(g, f)
			}
		}
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(rem[len(data)+i])
	}
	return out
}

// Encode makes the code: rows of dark (true) and light squares.
func Encode(text string) ([][]bool, error) {
	ver, room := 0, 0
	for v := 1; v <= 10; v++ {
		l := layout[v]
		room = l[1]*l[2] + l[3]*l[4]
		head := 2
		if v == 10 {
			head = 3
		}
		if len(text)+head <= room {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, errors.New("too long")
	}
	var bits []bool
	put := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, v>>i&1 == 1)
		}
	}
	put(4, 4)
	put(len(text), map[bool]int{true: 16, false: 8}[ver == 10])
	for _, c := range []byte(text) {
		put(int(c), 8)
	}
	put(0, min(4, room*8-len(bits)))
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	for pad := 0xEC; len(bits) < room*8; pad ^= 0xEC ^ 0x11 {
		put(pad, 8)
	}
	data := make([]byte, room)
	for i, b := range bits {
		if b {
			data[i/8] |= 0x80 >> (i % 8)
		}
	}
	// split in blocks, add their check bytes, and mix them
	l := layout[ver]
	var blocks, checks [][]byte
	at := 0
	for g := 1; g <= 3; g += 2 {
		for range l[g] {
			blocks = append(blocks, data[at:at+l[g+1]])
			checks = append(checks, check(data[at:at+l[g+1]], l[0]))
			at += l[g+1]
		}
	}
	var all []byte
	for i := range max(l[2], l[4]) {
		for _, b := range blocks {
			if i < len(b) {
				all = append(all, b[i])
			}
		}
	}
	for i := range l[0] {
		for _, c := range checks {
			all = append(all, c[i])
		}
	}

	n := 17 + 4*ver
	m, fixed := grid(n), grid(n)
	set := func(r, c int, v bool) {
		if r >= 0 && c >= 0 && r < n && c < n {
			m[r][c], fixed[r][c] = v, true
		}
	}
	for _, p := range [][2]int{{0, 0}, {0, n - 7}, {n - 7, 0}} {
		for r := -1; r <= 7; r++ {
			for c := -1; c <= 7; c++ {
				in := r >= 0 && r <= 6 && c >= 0 && c <= 6
				set(p[0]+r, p[1]+c, in && (r == 0 || r == 6 || c == 0 || c == 6 || (r >= 2 && r <= 4 && c >= 2 && c <= 4)))
			}
		}
	}
	for _, r := range align[ver] {
		for _, c := range align[ver] {
			if fixed[r][c] {
				continue
			}
			for y := -2; y <= 2; y++ {
				for x := -2; x <= 2; x++ {
					set(r+y, c+x, max(y, -y, x, -x) != 1)
				}
			}
		}
	}
	for i := 8; i < n-8; i++ {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}
	for i := range 9 { // kept for the format
		set(8, i, m[8][i])
		set(i, 8, m[i][8])
		if i < 8 {
			set(8, n-1-i, false)
			set(n-1-i, 8, false)
		}
	}
	set(n-8, 8, true)
	if ver >= 7 {
		v := ver << 12
		for i := 17; i >= 12; i-- {
			if v>>i&1 == 1 {
				v ^= 0x1f25 << (i - 12)
			}
		}
		v |= ver << 12
		for i := range 18 {
			set(i/3, n-11+i%3, v>>i&1 == 1)
			set(n-11+i%3, i/3, v>>i&1 == 1)
		}
	}
	k := 0
	for c, up := n-1, true; c > 0; c, up = c-2, !up {
		if c == 6 {
			c--
		}
		for i := range n {
			r := i
			if up {
				r = n - 1 - i
			}
			for _, x := range []int{c, c - 1} {
				if !fixed[r][x] {
					m[r][x] = k < len(all)*8 && all[k/8]>>(7-k%8)&1 == 1
					k++
				}
			}
		}
	}
	var best [][]bool
	low := 1 << 30
	for mask := range 8 {
		t := grid(n)
		for r := range n {
			for c := range n {
				t[r][c] = m[r][c] != (!fixed[r][c] && masked(mask, r, c))
			}
		}
		format(t, mask)
		if p := penalty(t); p < low {
			low, best = p, t
		}
	}
	return best, nil
}

func grid(n int) [][]bool {
	g := make([][]bool, n)
	for i := range g {
		g[i] = make([]bool, n)
	}
	return g
}

func masked(k, r, c int) bool {
	switch k {
	case 0:
		return (r+c)%2 == 0
	case 1:
		return r%2 == 0
	case 2:
		return c%3 == 0
	case 3:
		return (r+c)%3 == 0
	case 4:
		return (r/2+c/3)%2 == 0
	case 5:
		return r*c%2+r*c%3 == 0
	case 6:
		return (r*c%2+r*c%3)%2 == 0
	}
	return ((r+c)%2+r*c%3)%2 == 0
}

// format writes the level (M) and the mask, twice.
func format(m [][]bool, mask int) {
	n := len(m)
	v := mask << 10
	for i := 14; i >= 10; i-- {
		if v>>i&1 == 1 {
			v ^= 0x537 << (i - 10)
		}
	}
	v = (mask<<10 | v) ^ 0x5412
	for i := range 15 {
		b := v>>i&1 == 1
		switch {
		case i < 6:
			m[i][8] = b
		case i < 8:
			m[i+1][8] = b
		default:
			m[n-15+i][8] = b
		}
		switch {
		case i < 8:
			m[8][n-1-i] = b
		case i == 8:
			m[8][7] = b
		default:
			m[8][14-i] = b
		}
	}
}

func penalty(m [][]bool) int {
	n, p, dark := len(m), 0, 0
	at := func(r, c int, turn bool) bool {
		if turn {
			return m[c][r]
		}
		return m[r][c]
	}
	for _, turn := range []bool{false, true} {
		for r := range n {
			run := 1
			for c := 1; c <= n; c++ {
				if c < n && at(r, c, turn) == at(r, c-1, turn) {
					run++
					continue
				}
				if run >= 5 {
					p += run - 2
				}
				run = 1
			}
		}
	}
	for r := range n {
		for c := range n {
			if m[r][c] {
				dark++
			}
			if r+1 < n && c+1 < n && m[r][c] == m[r][c+1] && m[r][c] == m[r+1][c] && m[r][c] == m[r+1][c+1] {
				p += 3
			}
		}
	}
	d := dark*100/(n*n) - 50
	return p + max(d, -d)/5*10
}

// SVG draws the code with the quiet edge a camera needs around it.
func SVG(text string) (string, error) {
	m, err := Encode(text)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	n := len(m) + 8
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges" role="img"><path fill="#fff" d="M0 0h%dv%dH0z"/><path fill="#000" d="`, n, n, n, n)
	for r, row := range m {
		for c := 0; c < len(row); c++ {
			if !row[c] {
				continue
			}
			w := 1
			for c+w < len(row) && row[c+w] {
				w++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", c+4, r+4, w, w)
			c += w
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}
