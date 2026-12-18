package studio

import (
	"fmt"
	"math"
	"strings"
)

// AudioFx are the sound filters of one mixer channel (a recorded source, the
// music or the effects). Zero means off; strengths are 0..100.
type AudioFx struct {
	Preset   string  `json:"preset,omitempty"`   // the ready-made set it started from
	Off      bool    `json:"off,omitempty"`      // all off for now (the settings are kept)
	Gain     float64 `json:"gain,omitempty"`     // dB, -20..20
	HighPass int     `json:"highpass,omitempty"` // Hz below which sound is cut, 0 or 40..400
	Gate     int     `json:"gate,omitempty"`     // noise gate: silence between words
	Denoise  int     `json:"denoise,omitempty"`  // steady noise (fan, AC) taken out
	Comp     int     `json:"comp,omitempty"`     // compressor: loud and quiet brought closer
	Limit    bool    `json:"limit,omitempty"`    // limiter: never clips
	Bass     float64 `json:"bass,omitempty"`     // dB, -12..12 (low shelf, 100 Hz)
	Mid      float64 `json:"mid,omitempty"`      // dB, -12..12 (1 kHz)
	Treble   float64 `json:"treble,omitempty"`   // dB, -12..12 (high shelf, 8 kHz)
	DeEss    int     `json:"deess,omitempty"`    // sharp "s" sounds softened
	Echo     int     `json:"echo,omitempty"`     // room / echo
	Pitch    int     `json:"pitch,omitempty"`    // semitones, -12..12
}

func clampF(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
func clampI(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// normalize keeps every setting in its range (nil when nothing is on).
func (fx *AudioFx) normalize() *AudioFx {
	if fx == nil {
		return nil
	}
	fx.Gain = math.Round(clampF(fx.Gain, -20, 20)*10) / 10
	if fx.HighPass > 0 {
		fx.HighPass = clampI(fx.HighPass, 40, 400)
	} else {
		fx.HighPass = 0
	}
	fx.Gate, fx.Denoise, fx.Comp = clampI(fx.Gate, 0, 100), clampI(fx.Denoise, 0, 100), clampI(fx.Comp, 0, 100)
	fx.DeEss, fx.Echo = clampI(fx.DeEss, 0, 100), clampI(fx.Echo, 0, 100)
	fx.Bass, fx.Mid, fx.Treble = clampF(fx.Bass, -12, 12), clampF(fx.Mid, -12, 12), clampF(fx.Treble, -12, 12)
	fx.Pitch = clampI(fx.Pitch, -12, 12)
	if *fx == (AudioFx{Preset: fx.Preset, Off: fx.Off}) { // nothing set
		return nil
	}
	return fx
}

func (b *Bus) fx() *AudioFx {
	if b == nil {
		return nil
	}
	return b.Fx
}

// dbAmp turns decibels into FFmpeg's plain level.
func dbAmp(db float64) string { return f3(math.Pow(10, db/20)) }

// FxChain is the FFmpeg filters for a channel's settings, in the order a
// sound engineer would use them ("" when there is nothing to do). The sound
// coming in must be 48 kHz.
func FxChain(fx *AudioFx) string {
	if fx == nil || fx.Off {
		return ""
	}
	var c []string
	if fx.HighPass > 0 {
		c = append(c, fmt.Sprintf("highpass=f=%d:poles=2", fx.HighPass))
	}
	if s := float64(fx.Denoise); s > 0 {
		// noise reduction in dB, following the noise as it changes
		c = append(c, fmt.Sprintf("afftdn=nr=%s:nf=-50:tn=1", f3(6+s*0.3)))
	}
	if s := float64(fx.Gate); s > 0 {
		// stronger: opens later (louder voice needed) and goes quieter when closed
		c = append(c, fmt.Sprintf("agate=threshold=%s:range=%s:ratio=3:attack=5:release=200:detection=rms",
			dbAmp(-50+s*0.25), dbAmp(-10-s*0.3)))
	}
	if fx.Bass != 0 {
		c = append(c, fmt.Sprintf("bass=g=%s:f=100:w=0.7", f3(fx.Bass)))
	}
	if fx.Mid != 0 {
		c = append(c, fmt.Sprintf("equalizer=f=1000:t=q:w=1:g=%s", f3(fx.Mid)))
	}
	if fx.Treble != 0 {
		c = append(c, fmt.Sprintf("treble=g=%s:f=8000:w=0.7", f3(fx.Treble)))
	}
	if s := float64(fx.DeEss); s > 0 {
		c = append(c, fmt.Sprintf("deesser=i=%s:m=0.5:f=0.5:s=o", f3(s/100)))
	}
	if s := float64(fx.Comp); s > 0 {
		c = append(c, fmt.Sprintf("acompressor=threshold=%s:ratio=%s:attack=10:release=150:knee=4:makeup=%s",
			dbAmp(-10-s*0.2), f3(2+s*0.06), dbAmp(s*0.06)))
	}
	if fx.Pitch != 0 {
		// play faster/slower (higher/lower), then bring the speed back
		r := math.Pow(2, float64(fx.Pitch)/12)
		c = append(c, fmt.Sprintf("asetrate=%d,aresample=48000,atempo=%s", int(math.Round(48000*r)), f3(1/r)))
	}
	if s := float64(fx.Echo); s > 0 {
		d1 := 40 + s*1.6
		dec := 0.12 + s*0.0045
		c = append(c, fmt.Sprintf("aecho=0.9:0.9:%d|%d:%s|%s", int(d1), int(d1*1.9), f3(dec), f3(dec*0.55)))
	}
	if fx.Gain != 0 {
		c = append(c, fmt.Sprintf("volume=%sdB", f3(fx.Gain)))
	}
	if fx.Limit {
		c = append(c, "alimiter=limit=0.891:level=0:attack=5:release=60")
	}
	return strings.Join(c, ",")
}

// LoudTarget is a platform's loudness: integrated LUFS and true-peak dBTP
// (ok false = keep the sound as it is). YouTube plays everything at about
// -14 LUFS; TikTok and Twitch publish no number, -14 is the usual standard.
func LoudTarget(name string) (lufs, peak float64, ok bool) {
	switch name {
	case "youtube", "tiktok", "twitch":
		return -14, -1, true
	}
	return 0, 0, false
}

// loudChain evens the sound to the target (it works at 192 kHz inside, so
// the sound is brought back to 48 kHz after).
func loudChain(name string) string {
	lufs, peak, ok := LoudTarget(name)
	if !ok {
		return ""
	}
	return fmt.Sprintf(",loudnorm=I=%s:TP=%s:LRA=11,aresample=48000", f3(lufs), f3(peak))
}
