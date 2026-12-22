package studio

import (
	"math"
	"sort"
)

// BeatRate is the sample rate FindBeats works on.
const BeatRate = 16000

const (
	beatHop = 160 // 100 looks a second
	beatWin = 1024
)

// BeatInfo is a song's beat: how fast, when each beat is, and which one of
// every four is the strong one.
type BeatInfo struct {
	BPM   float64   `json:"bpm"`
	Beats []float64 `json:"beats"`
	Down  int       `json:"down"` // Beats[Down], Beats[Down+4]... are the strong ones
	Len   float64   `json:"len"`
}

// FindBeats finds the beat of a song (mono, BeatRate samples a second): where
// the sound jumps, how often that repeats, and the steady row of beats that
// fits the jumps best. Beats is empty when there is no clear beat.
func FindBeats(x []float32) BeatInfo {
	info := BeatInfo{Len: math.Round(float64(len(x))/BeatRate*1000) / 1000}
	n := (len(x) - beatWin) / beatHop
	if n < 300 {
		return info
	}
	fps := float64(BeatRate) / beatHop
	flux, low := onsets(x, n)
	// how much there is to hear at each look, to leave out silence
	var sum, sq float64
	for _, v := range flux {
		sum += v
		sq += v * v
	}
	mean := sum / float64(n)
	sd := math.Sqrt(math.Max(0, sq/float64(n)-mean*mean))
	if sd < 1e-3 {
		return info
	}
	for i := range flux {
		flux[i] /= sd
	}
	// tempo: which distance between jumps repeats most (60-190 a minute, near 120 first)
	ac := func(lag int) float64 {
		s := 0.0
		for i := lag; i < n; i++ {
			s += flux[i] * flux[i-lag]
		}
		return s / float64(n-lag)
	}
	lo, hi := int(fps*60/190), int(fps*60/60)
	table := make([]float64, hi*2+3)
	for l := lo - 1; l < len(table) && l < n/2; l++ {
		table[l] = ac(l)
	}
	best, lag := 0.0, 0
	for l := lo; l <= hi; l++ {
		o := math.Log2(fps * 60 / float64(l) / 120)
		v := (table[l] + 0.5*math.Max(table[2*l], math.Max(table[2*l-1], table[2*l+1]))) * math.Exp(-0.5*o*o/(0.7*0.7))
		if v > best {
			best, lag = v, l
		}
	}
	if lag == 0 || table[lag] < 0.12 {
		return info
	}
	period := float64(lag)
	if d := table[lag-1] - 2*table[lag] + table[lag+1]; d < 0 {
		period += 0.5 * (table[lag-1] - table[lag+1]) / d
	}
	// the row of beats: each look keeps the best row that could end there
	score := make([]float64, n)
	prev := make([]int, n)
	const tight = 100
	for i := range score {
		score[i], prev[i] = flux[i], -1
		b := math.Inf(-1)
		for j := i - int(period*2); j <= i-int(period/2); j++ {
			if j < 0 {
				continue
			}
			g := math.Log(float64(i-j) / period)
			if v := score[j] - tight*g*g; v > b {
				b, prev[i] = v, j
			}
		}
		if prev[i] >= 0 && b > 0 {
			score[i] += b
		} else {
			prev[i] = -1
		}
	}
	end := n - 1
	for i := max(0, n-int(period*1.5)); i < n; i++ {
		if score[i] > score[end] {
			end = i
		}
	}
	var at []int
	for i := end; i >= 0; i = prev[i] {
		at = append(at, i)
	}
	sort.Ints(at)
	// drop beats laid over silence at the start and end
	near := func(i int) float64 {
		m := 0.0
		for j := max(0, i-4); j <= min(n-1, i+4); j++ {
			m = math.Max(m, flux[j])
		}
		return m
	}
	for len(at) > 0 && near(at[0]) < 0.5 {
		at = at[1:]
	}
	for len(at) > 0 && near(at[len(at)-1]) < 0.5 {
		at = at[:len(at)-1]
	}
	if len(at) < 4 {
		return info
	}
	bestDown := -1.0
	for d := 0; d < 4; d++ {
		s, k := 0.0, 0
		for i := d; i < len(at); i += 4 {
			m := 0.0
			for j := max(0, at[i]-3); j <= min(n-1, at[i]+3); j++ {
				m = math.Max(m, low[j])
			}
			s += m
			k++
		}
		if k > 0 && s/float64(k) > bestDown*1.02 {
			bestDown, info.Down = s/float64(k), d
		}
	}
	for _, i := range at {
		// a jump is seen once most of it is inside the window
		info.Beats = append(info.Beats, math.Round((float64(i*beatHop)+beatWin*0.77)/BeatRate*1000)/1000)
	}
	info.BPM = math.Round(fps*60/period*10) / 10
	return info
}

// onsets says for each look how much louder the sound got in 24 pitch bands
// (flux) and in the bass alone (low), without its slow changes.
func onsets(x []float32, n int) (flux, low []float64) {
	const bands = 24
	win := make([]float64, beatWin)
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/beatWin)
	}
	edge := make([]int, bands+1)
	for b := range edge {
		f := 40 * math.Pow(7600.0/40, float64(b)/bands)
		edge[b] = max(int(f*beatWin/BeatRate), b+1)
	}
	flux, low = make([]float64, n), make([]float64, n)
	re, im := make([]float64, beatWin), make([]float64, beatWin)
	last := make([]float64, bands)
	for t := 0; t < n; t++ {
		for i := range re {
			re[i], im[i] = float64(x[t*beatHop+i])*win[i], 0
		}
		fft(re, im)
		for b := 0; b < bands; b++ {
			e := 0.0
			for k := edge[b]; k < edge[b+1] && k < beatWin/2; k++ {
				e += re[k]*re[k] + im[k]*im[k]
			}
			v := math.Log1p(e * 20)
			if t > 0 {
				if d := v - last[b]; d > 0 {
					flux[t] += d
					if b < 7 {
						low[t] += d
					}
				}
			}
			last[b] = v
		}
	}
	// take away the slow part (one second around)
	const w = 50
	sum := make([]float64, n+1)
	for i, v := range flux {
		sum[i+1] = sum[i] + v
	}
	for i := range flux {
		a, b := max(0, i-w), min(n, i+w)
		flux[i] = math.Max(0, flux[i]-(sum[b]-sum[a])/float64(b-a))
	}
	return flux, low
}

// fft is the usual in-place transform (length a power of two).
func fft(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for l := 2; l <= n; l <<= 1 {
		s, c := math.Sincos(-2 * math.Pi / float64(l))
		for i := 0; i < n; i += l {
			wr, wi := 1.0, 0.0
			for k := i; k < i+l/2; k++ {
				q := k + l/2
				tr, ti := re[q]*wr-im[q]*wi, re[q]*wi+im[q]*wr
				re[q], im[q] = re[k]-tr, im[k]-ti
				re[k] += tr
				im[k] += ti
				wr, wi = wr*c-wi*s, wr*s+wi*c
			}
		}
	}
}
