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
	AI       int     `json:"ai,omitempty"`       // AI noise removal (RNNoise): fan, AC, hiss, keyboard
	Comp     int     `json:"comp,omitempty"`     // compressor: loud and quiet brought closer
	Limit    bool    `json:"limit,omitempty"`    // limiter: never clips
	Bass     float64 `json:"bass,omitempty"`     // dB, -12..12 (low shelf, 100 Hz)
	Mid      float64 `json:"mid,omitempty"`      // dB, -12..12 (1 kHz)
	Treble   float64 `json:"treble,omitempty"`   // dB, -12..12 (high shelf, 8 kHz)
	DeEss    int     `json:"deess,omitempty"`    // sharp "s" sounds softened
	Echo     int     `json:"echo,omitempty"`     // room / echo
	Pitch    int     `json:"pitch,omitempty"`    // semitones, -12..12
	Voice    string  `json:"voice,omitempty"`    // a sound effect on the voice (see VoiceFx)
}

// pitched plays a sound higher (r > 1) or lower at the same speed.
func pitched(r float64) string {
	return fmt.Sprintf("asetrate=%d,aresample=48000,atempo=%s", int(math.Round(48000*r)), f3(1/r))
}

// VoiceFx are the ready-made sound effects for a voice (or any sound),
// all made with FFmpeg's own filters.
var VoiceFx = map[string]string{
	// devices
	"robot":     "afftfilt=real='hypot(re,im)*sin(0)':imag='hypot(re,im)*cos(0)':win_size=512:overlap=0.75,volume=4dB",
	"phone":     "highpass=f=300,lowpass=f=3400,acompressor=threshold=0.1:ratio=4,volume=3dB",
	"oldphone":  "highpass=f=500,lowpass=f=2500,acrusher=bits=10:mode=log:aa=1,volume=8dB,asoftclip=type=atan,volume=-2dB",
	"walkie":    "highpass=f=600,lowpass=f=2800,acrusher=bits=8:samples=2:mix=0.6,volume=10dB,asoftclip=type=hard,volume=-6dB",
	"megaphone": "highpass=f=700,lowpass=f=4000,volume=12dB,asoftclip=type=tanh,volume=-4dB",
	"pa":        "highpass=f=400,lowpass=f=3500,aecho=0.8:0.6:180|360:0.35|0.2",
	"helmet":    "lowpass=f=2200,aecho=0.9:0.8:12|24:0.5|0.3,volume=6dB,asoftclip=type=tanh,volume=-2dB",
	// places
	"underwater": "lowpass=f=600,chorus=0.6:0.9:50|60:0.4|0.3:0.25|0.4:2|2.3,vibrato=f=2:d=0.3,volume=4dB",
	"cave":       "aecho=0.8:0.85:400|700|1000:0.5|0.35|0.2",
	"stadium":    "aecho=0.85:0.8:90|180|260|400:0.45|0.35|0.25|0.18",
	"hall":       "aecho=0.85:0.85:60|110|170:0.4|0.3|0.2",
	"canyon":     "aecho=0.9:0.9:600|1200:0.45|0.25",
	"distant":    "highpass=f=200,lowpass=f=1500,aecho=0.8:0.7:120:0.3,volume=-6dB",
	// characters
	"monster":  pitched(0.7) + ",bass=g=6:f=120,volume=4dB,asoftclip=type=tanh",
	"demon":    pitched(0.6) + ",chorus=0.7:0.9:40|60:0.5|0.4:0.3|0.5:1|1.5,volume=6dB,asoftclip=type=tanh",
	"giant":    pitched(0.78) + ",bass=g=4:f=100,aecho=0.8:0.6:40:0.3",
	"chipmunk": pitched(1.6),
	"alien":    pitched(1.25) + ",flanger=delay=2:depth=5:speed=1.5,vibrato=f=7:d=0.3",
	"ghost":    "chorus=0.6:0.9:50|70|90:0.4|0.35|0.3:0.25|0.35|0.4:2|2.5|3,aecho=0.8:0.9:280|560:0.45|0.3,lowpass=f=3500",
	// style
	"8bit":    "acrusher=bits=4:samples=10:mode=lin:aa=0,highpass=f=150",
	"space":   "flanger=delay=5:depth=8:speed=0.3:regen=40,aecho=0.8:0.85:250|500:0.4|0.25",
	"wobble":  "vibrato=f=6:d=0.6",
	"choppy":  "tremolo=f=9:d=0.9",
	"dizzy":   "vibrato=f=1.2:d=0.9,aphaser=type=t:speed=0.5",
	"distort": "volume=14dB,asoftclip=type=hard,volume=-9dB",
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
	fx.AI = clampI(fx.AI, 0, 100)
	fx.DeEss, fx.Echo = clampI(fx.DeEss, 0, 100), clampI(fx.Echo, 0, 100)
	fx.Bass, fx.Mid, fx.Treble = clampF(fx.Bass, -12, 12), clampF(fx.Mid, -12, 12), clampF(fx.Treble, -12, 12)
	fx.Pitch = clampI(fx.Pitch, -12, 12)
	if _, ok := VoiceFx[fx.Voice]; !ok {
		fx.Voice = ""
	}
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
	if s := float64(fx.AI); s > 0 && RNNModel != "" {
		// a small neural network trained on voice with fans, AC and computers
		// behind it; the strength mixes the cleaned sound with the original
		c = append(c, fmt.Sprintf("aresample=48000,arnndn=m=%s:mix=%s", FilterPath(RNNModel), f3(s/100)))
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
	if v := VoiceFx[fx.Voice]; v != "" { // the sound effect, after the clean-up
		c = append(c, v)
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
