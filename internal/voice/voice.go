// Package voice spots one word the owner taught it, so he can save an instant
// replay by saying it. It works offline and stays light: it only looks closer
// when the mic hears speech, and compares that speech with three recordings of
// his word (MFCC features matched with dynamic time warping). Nothing is sent
// anywhere and no sound is kept.
package voice

import (
	"errors"
	"math"
	"math/cmplx"
	"sort"
)

const (
	Rate     = 16000 // analysis sample rate
	frameLen = 400   // 25 ms
	hop      = 160   // 10 ms
	nfft     = 512
	nMel     = 26
	nCep     = 12
)

// Model is what training produces; it is saved and loaded as JSON.
type Model struct {
	Templates [][][]float64 `json:"templates"` // per recording: frames x coefficients
	Spread    float64       `json:"spread"`    // how far apart the recordings are from each other
	Threshold float64       `json:"threshold"` // DTW distance that still counts as the word
	Frames    float64       `json:"frames"`    // average length of the word in frames
}

// Ready says the model can be used.
func (m *Model) Ready() bool {
	return m != nil && len(m.Templates) >= 2 && m.Threshold > 0 && m.Spread > 0
}

// ---------------------------------------------------------------- features

var (
	hamming = func() []float64 {
		w := make([]float64, frameLen)
		for i := range w {
			w[i] = 0.54 - 0.46*math.Cos(2*math.Pi*float64(i)/float64(frameLen-1))
		}
		return w
	}()
	melBank = makeMel()
)

func hzToMel(f float64) float64 { return 2595 * math.Log10(1+f/700) }
func melToHz(m float64) float64 { return 700 * (math.Pow(10, m/2595) - 1) }

func makeMel() [][]float64 {
	lo, hi := hzToMel(100), hzToMel(7600)
	pts := make([]float64, nMel+2)
	for i := range pts {
		pts[i] = melToHz(lo + (hi-lo)*float64(i)/float64(nMel+1))
	}
	bins := nfft/2 + 1
	bank := make([][]float64, nMel)
	for m := 0; m < nMel; m++ {
		bank[m] = make([]float64, bins)
		for k := 0; k < bins; k++ {
			f := float64(k) * Rate / nfft
			switch {
			case f >= pts[m] && f <= pts[m+1]:
				bank[m][k] = (f - pts[m]) / (pts[m+1] - pts[m])
			case f > pts[m+1] && f <= pts[m+2]:
				bank[m][k] = (pts[m+2] - f) / (pts[m+2] - pts[m+1])
			}
		}
	}
	return bank
}

// fft is an in-place radix-2 FFT.
func fft(a []complex128) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := 0; k < size/2; k++ {
				u, v := a[start+k], a[start+k+size/2]*wk
				a[start+k], a[start+k+size/2] = u+v, u-v
				wk *= w
			}
		}
	}
}

// MFCC returns the cepstral features of 16 kHz mono samples, with the
// average taken out (so the mic's colour and the loudness don't matter).
func MFCC(x []float32) [][]float64 {
	if len(x) < frameLen {
		return nil
	}
	buf := make([]complex128, nfft)
	var out [][]float64
	for start := 0; start+frameLen <= len(x); start += hop {
		for i := range buf {
			buf[i] = 0
		}
		prev := float64(0)
		if start > 0 {
			prev = float64(x[start-1])
		}
		for i := 0; i < frameLen; i++ {
			s := float64(x[start+i])
			buf[i] = complex((s-0.97*prev)*hamming[i], 0)
			prev = s
		}
		fft(buf)
		logMel := make([]float64, nMel)
		for m := 0; m < nMel; m++ {
			e := 1e-10
			for k, w := range melBank[m] {
				if w > 0 {
					p := cmplx.Abs(buf[k])
					e += w * p * p
				}
			}
			logMel[m] = math.Log(e)
		}
		c := make([]float64, nCep)
		for i := 1; i <= nCep; i++ { // c0 (loudness) left out
			sum := 0.0
			for m := 0; m < nMel; m++ {
				sum += logMel[m] * math.Cos(math.Pi*float64(i)*(float64(m)+0.5)/nMel)
			}
			c[i-1] = sum
		}
		out = append(out, c)
	}
	mean := make([]float64, nCep)
	for _, f := range out {
		for i, v := range f {
			mean[i] += v
		}
	}
	for i := range mean {
		mean[i] /= float64(len(out))
	}
	for _, f := range out {
		for i := range f {
			f[i] -= mean[i]
		}
	}
	return out
}

// DTW is the time-warped distance between two feature sequences, per step.
func DTW(a, b [][]float64) float64 {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return math.Inf(1)
	}
	band := max(n, m)/2 + 2
	inf := math.Inf(1)
	prev := make([]float64, m+1)
	cur := make([]float64, m+1)
	for j := range prev {
		prev[j] = inf
	}
	prev[0] = 0
	for i := 1; i <= n; i++ {
		cur[0] = inf
		center := i * m / n
		for j := 1; j <= m; j++ {
			if j < center-band || j > center+band {
				cur[j] = inf
				continue
			}
			d := 0.0
			for k := range a[i-1] {
				x := a[i-1][k] - b[j-1][k]
				d += x * x
			}
			d = math.Sqrt(d)
			cur[j] = d + min(prev[j], cur[j-1], prev[j-1])
		}
		prev, cur = cur, prev
	}
	return prev[m] / float64(n+m)
}

// ---------------------------------------------------------------- speech cutting

// Utterance cuts the spoken part out of a recording (16 kHz mono): the
// loudest stretch above the background, with a little room around it.
func Utterance(x []float32) []float32 {
	const win = 160 // 10 ms
	n := len(x) / win
	if n < 10 {
		return nil
	}
	en := make([]float64, n)
	for i := 0; i < n; i++ {
		s := 0.0
		for _, v := range x[i*win : (i+1)*win] {
			s += float64(v) * float64(v)
		}
		en[i] = math.Sqrt(s / win)
	}
	sorted := append([]float64(nil), en...)
	sort.Float64s(sorted)
	floor := sorted[n/10]
	peak := sorted[n-1]
	thr := math.Max(floor*3, floor+(peak-floor)*0.15)
	if peak < 0.01 || thr <= 0 {
		return nil // too quiet: nothing was said
	}
	first, last := -1, -1
	for i, e := range en {
		if e > thr {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 || last-first < 15 { // under 150 ms is not a word
		return nil
	}
	first = max(first-5, 0)
	last = min(last+5, n-1)
	return x[first*win : (last+1)*win]
}

// ---------------------------------------------------------------- training

// ErrTooShort means a recording had no clear word in it.
var ErrTooShort = errors.New("no clear word in the recording")

// Train builds a model from recordings of the word (16 kHz mono). sensitivity
// is 1 (strict, fewer false saves) to 3 (loose, hears it more easily).
func Train(recs [][]float32, sensitivity int) (Model, error) {
	var tpl [][][]float64
	for _, r := range recs {
		u := Utterance(r)
		if u == nil {
			return Model{}, ErrTooShort
		}
		f := MFCC(u)
		if len(f) < 15 {
			return Model{}, ErrTooShort
		}
		tpl = append(tpl, f)
	}
	if len(tpl) < 2 {
		return Model{}, ErrTooShort
	}
	var ds []float64
	frames := 0.0
	for i := range tpl {
		frames += float64(len(tpl[i]))
		for j := i + 1; j < len(tpl); j++ {
			ds = append(ds, DTW(tpl[i], tpl[j]))
		}
	}
	mean := 0.0
	for _, d := range ds {
		mean += d
	}
	mean /= float64(len(ds))
	m := Model{Templates: tpl, Spread: mean, Frames: frames / float64(len(tpl))}
	m.SetSensitivity(sensitivity)
	return m, nil
}

// SetSensitivity sets the threshold from the spread between the recordings.
func (m *Model) SetSensitivity(sensitivity int) {
	k := map[int]float64{1: 1.15, 2: 1.35, 3: 1.6}[sensitivity]
	if k == 0 {
		k = 1.35
	}
	m.Threshold = m.Spread * k
}

// Match reports how close an utterance is to the word (lower is closer) and
// whether it counts.
func (m *Model) Match(u []float32) (float64, bool) {
	f := MFCC(u)
	if !m.Ready() || len(f) < 10 {
		return math.Inf(1), false
	}
	ratio := float64(len(f)) / m.Frames
	if ratio < 0.5 || ratio > 2 { // far shorter or longer than the word
		return math.Inf(1), false
	}
	best := math.Inf(1)
	for _, t := range m.Templates {
		best = math.Min(best, DTW(f, t))
	}
	return best, best <= m.Threshold
}

// ---------------------------------------------------------------- listening

// Down turns captured audio (48 kHz interleaved stereo) into 16 kHz mono.
type Down struct{ rem []float32 }

// Push converts what it can and keeps the rest for the next call.
func (d *Down) Push(frames []float32) []float32 {
	d.rem = append(d.rem, frames...)
	n := len(d.rem) / 6 * 6
	mono := make([]float32, 0, n/6)
	for i := 0; i < n; i += 6 { // both channels, 3 samples averaged
		s := d.rem[i] + d.rem[i+1] + d.rem[i+2] + d.rem[i+3] + d.rem[i+4] + d.rem[i+5]
		mono = append(mono, s/6)
	}
	d.rem = append(d.rem[:0], d.rem[n:]...)
	return mono
}

// Detector listens to the mic and calls OnWord when the word is said.
type Detector struct {
	model    Model
	OnWord   func(distance float64)
	OnHeard  func(distance float64, ok bool) // every bit of speech (for the test button)
	floor    float64
	inSpeech bool
	speech   []float32
	pre      []float32
	quiet    int
	down     Down
}

// NewDetector starts listening with a trained model.
func NewDetector(m Model) *Detector { return &Detector{model: m, floor: 0.005} }

// Feed takes captured audio: 48 kHz interleaved stereo.
func (d *Detector) Feed(frames []float32) { d.Feed16k(d.down.Push(frames)) }

// Feed16k takes 16 kHz mono samples.
func (d *Detector) Feed16k(x []float32) {
	const win = 160
	for len(x) >= win {
		block := x[:win]
		x = x[win:]
		s := 0.0
		for _, v := range block {
			s += float64(v) * float64(v)
		}
		e := math.Sqrt(s / win)
		// the background level follows quiet moments slowly
		if !d.inSpeech {
			if e < d.floor {
				d.floor = 0.9*d.floor + 0.1*e
			} else {
				d.floor = 0.999*d.floor + 0.001*e
			}
		}
		loud := e > math.Max(d.floor*4, 0.008)
		switch {
		case !d.inSpeech && loud:
			d.inSpeech, d.quiet = true, 0
			d.speech = append(append(d.speech[:0], d.pre...), block...)
		case d.inSpeech:
			d.speech = append(d.speech, block...)
			if loud {
				d.quiet = 0
			} else {
				d.quiet++
			}
			if d.quiet >= 25 || len(d.speech) > Rate*5/2 { // 250 ms of quiet, or 2.5 s
				d.inSpeech = false
				u := d.speech
				if len(u) >= Rate/4 && len(u) <= Rate*5/2 {
					if w := Utterance(u); w != nil {
						dist, ok := d.model.Match(w)
						if d.OnHeard != nil {
							d.OnHeard(dist, ok)
						}
						if ok && d.OnWord != nil {
							d.OnWord(dist)
						}
					}
				}
				d.speech = d.speech[:0]
			}
		}
		d.pre = append(d.pre, block...)
		if len(d.pre) > win*10 { // 100 ms before the speech starts
			d.pre = d.pre[len(d.pre)-win*10:]
		}
	}
}
