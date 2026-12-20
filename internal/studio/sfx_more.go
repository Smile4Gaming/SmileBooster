package studio

import (
	"math"
	"math/rand"
)

// More built-in sound effects (part 3 of 3.0): small building blocks put
// together, still made by the program itself.

func saw(ph float64) float64 { return 2 * (ph/(2*math.Pi) - math.Floor(ph/(2*math.Pi)+0.5)) * 0.7 }
func tri(ph float64) float64 { return (2 / math.Pi) * math.Asin(math.Sin(ph)) * 0.9 }

// sweep is a tone gliding from f0 to f1 (Hz) with a quick attack and a decay.
func sweep(dur, f0, f1 float64, wave func(float64) float64, attack, decay float64) []float64 {
	return tone(secsN(dur), func(t float64) (float64, float64) {
		return f0 * math.Pow(f1/f0, t/dur), env(t, attack, decay) * fadeEnd(t, dur)
	}, wave)
}

// fadeEnd makes the last 15 ms go to silence (no click at the end).
func fadeEnd(t, dur float64) float64 { return math.Min(1, math.Max(0, (dur-t)/0.015)) }

func blip(f, dur float64) []float64 { return sweep(dur, f, f, math.Sin, 0.002, dur/4) }

// burst is noise through a low-pass, fading out.
func burst(r *rand.Rand, dur, cut, decay float64) []float64 {
	out := make([]float64, secsN(dur))
	var f lp
	for i := range out {
		t := float64(i) / sfxRate
		out[i] = f.do(r.Float64()*2-1, cut) * env(t, 0.001, decay) * fadeEnd(t, dur) * 2
	}
	return out
}

// band is noise between two cut-offs, shaped by e(t).
func band(r *rand.Rand, dur, lo, hi float64, e func(t float64) float64) []float64 {
	out := make([]float64, secsN(dur))
	var a, b lp
	for i := range out {
		t := float64(i) / sfxRate
		x := r.Float64()*2 - 1
		out[i] = (a.do(x, hi) - b.do(x, lo)) * e(t) * fadeEnd(t, dur) * 2.5
	}
	return out
}

// kick is a drum: a low tone falling fast.
func kick(f0, f1, dur float64) []float64 { return sweep(dur, f0, f1, math.Sin, 0.001, dur/3) }

func snare(r *rand.Rand, dur float64) []float64 {
	return mix(burst(r, dur, 6000, dur/3), gain(sweep(dur, 220, 160, math.Sin, 0.001, dur/5), 0.6))
}

func hat(r *rand.Rand, dur float64) []float64 {
	return band(r, dur, 7000, 16000, func(t float64) float64 { return env(t, 0.001, dur/4) })
}

// bell is a metallic ring (two tones not in tune with each other).
func bell(f, dur float64) []float64 {
	return tone(secsN(dur), func(t float64) (float64, float64) { return f, env(t, 0.002, dur/3) * fadeEnd(t, dur) }, func(ph float64) float64 {
		return 0.6*math.Sin(ph) + 0.3*math.Sin(ph*2.76) + 0.15*math.Sin(ph*5.4)
	})
}

func gain(x []float64, g float64) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = v * g
	}
	return out
}

func cat(parts ...[]float64) []float64 {
	var out []float64
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func gap(s float64) []float64 { return make([]float64, secsN(s)) }

// at puts x after s seconds of silence (to mix things that start later).
func at(s float64, x []float64) []float64 { return cat(gap(s), x) }

// echo adds repeats every ms milliseconds, each fb as loud as the last.
func echo(x []float64, ms, fb float64, n int) []float64 {
	d := secsN(ms / 1000)
	out := make([]float64, len(x)+d*n)
	copy(out, x)
	g := 1.0
	for k := 1; k <= n; k++ {
		g *= fb
		for i, v := range x {
			out[i+d*k] += v * g
		}
	}
	return out
}

// wob changes the loudness up and down (rate Hz, depth 0..1).
func wob(x []float64, rate, depth float64) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		t := float64(i) / sfxRate
		out[i] = v * (1 - depth*(0.5+0.5*math.Sin(2*math.Pi*rate*t)))
	}
	return out
}

// crush makes a sound rough and old (fewer steps, held samples).
func crush(x []float64, steps float64, hold int) []float64 {
	out := make([]float64, len(x))
	v := 0.0
	for i, s := range x {
		if i%hold == 0 {
			v = math.Round(s*steps) / steps
		}
		out[i] = v
	}
	return out
}

func soft(x []float64, drive float64) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = math.Tanh(v * drive)
	}
	return out
}

// lowpass runs a whole sound through a low-pass at cut Hz.
func lowpass(x []float64, cut float64) []float64 {
	var f lp
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = f.do(v, cut)
	}
	return out
}

func reverse(x []float64) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		out[len(x)-1-i] = v
	}
	return out
}

// chord plays notes together, ringing for dur.
func chord(freqs []float64, dur float64, wave func(float64) float64) []float64 {
	var parts [][]float64
	for _, f := range freqs {
		parts = append(parts, sweep(dur, f, f, wave, 0.01, dur/2.5))
	}
	return mix(parts...)
}

// hz is the frequency of a note: semitones above A4 (440 Hz).
func hz(semi float64) float64 { return 440 * math.Pow(2, semi/12) }

// steps plays notes one after the other.
func steps(semis []float64, each float64, wave func(float64) float64, decay float64) []float64 {
	f := make([]float64, len(semis))
	for i, s := range semis {
		f[i] = hz(s)
	}
	return notes(f, each, wave, decay)
}

// sx is a short way to write one effect.
func sx(id, ar, en, mood string, make func(r *rand.Rand) []float64) SFX {
	return SFX{ID: id, AR: ar, EN: en, Mood: mood, make: make}
}

func init() {
	SFXList = append(SFXList, moreSFX()...)
}

func moreSFX() []SFX {
	return []SFX{
		// ---- interface and notifications
		sx("click-soft", "كليك ناعم", "Soft click", "ui", func(r *rand.Rand) []float64 { return mix(burst(r, 0.04, 3000, 0.006), blip(1800, 0.03)) }),
		sx("click-double", "دبل كليك", "Double click", "ui", func(r *rand.Rand) []float64 {
			c := mix(burst(r, 0.035, 5000, 0.004), blip(2400, 0.025))
			return cat(c, gap(0.07), c)
		}),
		sx("toggle-on", "تشغيل زر", "Switch on", "ui", func(r *rand.Rand) []float64 { return cat(blip(900, 0.05), blip(1400, 0.07)) }),
		sx("toggle-off", "إطفاء زر", "Switch off", "ui", func(r *rand.Rand) []float64 { return cat(blip(1400, 0.05), blip(900, 0.07)) }),
		sx("tap", "نقرة", "Tap", "ui", func(r *rand.Rand) []float64 { return mix(kick(600, 200, 0.06), burst(r, 0.02, 4000, 0.003)) }),
		sx("key", "زر كيبورد", "Keyboard key", "ui", func(r *rand.Rand) []float64 { return mix(burst(r, 0.05, 7000, 0.008), gain(blip(3000, 0.02), 0.4)) }),
		sx("typing", "كتابة على الكيبورد", "Typing", "ui", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 14; i++ {
				out = cat(out, mix(burst(r, 0.04, 5000+r.Float64()*3000, 0.006)), gap(0.03+r.Float64()*0.08))
			}
			return out
		}),
		sx("chime-up", "نغمة صاعدة", "Chime up", "ui", func(r *rand.Rand) []float64 { return steps([]float64{7, 11, 14}, 0.11, math.Sin, 0.2) }),
		sx("chime-down", "نغمة نازلة", "Chime down", "ui", func(r *rand.Rand) []float64 { return steps([]float64{14, 11, 7}, 0.11, math.Sin, 0.2) }),
		sx("message", "رسالة جديدة", "New message", "ui", func(r *rand.Rand) []float64 { return cat(bell(1320, 0.15), bell(1760, 0.45)) }),
		sx("bubble", "فقاعة", "Bubble", "ui", func(r *rand.Rand) []float64 { return sweep(0.12, 400, 1400, math.Sin, 0.002, 0.05) }),
		sx("error", "خطأ", "Error", "ui", func(r *rand.Rand) []float64 {
			return cat(sweep(0.12, 220, 220, square, 0.002, 0.2), gap(0.05), sweep(0.18, 180, 180, square, 0.002, 0.2))
		}),
		sx("warning", "تحذير", "Warning", "ui", func(r *rand.Rand) []float64 {
			b := sweep(0.15, 880, 880, tri, 0.005, 0.3)
			return cat(b, gap(0.08), b, gap(0.08), b)
		}),
		sx("confirm", "تأكيد", "Confirm", "ui", func(r *rand.Rand) []float64 { return steps([]float64{12, 19}, 0.09, tri, 0.12) }),
		sx("cancel", "إلغاء", "Cancel", "ui", func(r *rand.Rand) []float64 { return steps([]float64{7, 0}, 0.1, tri, 0.12) }),
		sx("open", "فتح قائمة", "Open menu", "ui", func(r *rand.Rand) []float64 {
			return mix(sweep(0.12, 500, 1500, math.Sin, 0.002, 0.08), gain(band(r, 0.12, 2000, 8000, func(t float64) float64 { return env(t, 0.03, 0.05) }), 0.3))
		}),
		sx("close", "سكّر قائمة", "Close menu", "ui", func(r *rand.Rand) []float64 {
			return mix(sweep(0.12, 1500, 500, math.Sin, 0.002, 0.08), gain(band(r, 0.12, 2000, 8000, func(t float64) float64 { return env(t, 0.03, 0.05) }), 0.3))
		}),
		sx("ping", "بنق", "Ping", "ui", func(r *rand.Rand) []float64 { return bell(2093, 0.7) }),
		sx("doorbell", "جرس الباب", "Doorbell", "ui", func(r *rand.Rand) []float64 { return cat(bell(659, 0.5), bell(523, 0.9)) }),
		sx("follow", "متابع جديد", "New follower", "ui", func(r *rand.Rand) []float64 {
			return echo(steps([]float64{12, 16, 19, 24}, 0.08, math.Sin, 0.15), 120, 0.35, 3)
		}),
		sx("donation", "دونيشن", "Donation", "ui", func(r *rand.Rand) []float64 {
			return mix(steps([]float64{19, 24, 28, 31}, 0.07, square, 0.1), at(0.28, bell(2637, 0.6)))
		}),

		// ---- games
		sx("coins", "عملات كثيرة", "Coins", "game", func(r *rand.Rand) []float64 {
			var parts [][]float64
			for i := 0; i < 7; i++ {
				parts = append(parts, at(float64(i)*0.07+r.Float64()*0.03, cat(blip(1975, 0.05), blip(2637, 0.15))))
			}
			return mix(parts...)
		}),
		sx("jump", "قفزة", "Jump", "game", func(r *rand.Rand) []float64 { return sweep(0.22, 300, 900, square, 0.003, 0.15) }),
		sx("jump-double", "قفزة دبل", "Double jump", "game", func(r *rand.Rand) []float64 {
			return cat(sweep(0.14, 300, 800, square, 0.003, 0.1), sweep(0.18, 500, 1300, square, 0.003, 0.12))
		}),
		sx("powerup", "باور أب", "Power up", "game", func(r *rand.Rand) []float64 {
			return tone(secsN(0.7), func(t float64) (float64, float64) {
				return 300 * math.Pow(4, t/0.7) * (1 + 0.15*math.Sin(2*math.Pi*25*t)), fadeEnd(t, 0.7)
			}, square)
		}),
		sx("powerdown", "باور داون", "Power down", "game", func(r *rand.Rand) []float64 {
			return tone(secsN(0.7), func(t float64) (float64, float64) {
				return 1200 * math.Pow(0.25, t/0.7) * (1 + 0.15*math.Sin(2*math.Pi*25*t)), fadeEnd(t, 0.7)
			}, square)
		}),
		sx("hurt", "ضربة على اللاعب", "Hurt", "game", func(r *rand.Rand) []float64 { return crush(sweep(0.25, 400, 120, square, 0.002, 0.12), 6, 6) }),
		sx("heal", "علاج", "Heal", "game", func(r *rand.Rand) []float64 {
			return echo(steps([]float64{12, 16, 19, 24, 28}, 0.06, math.Sin, 0.2), 90, 0.4, 3)
		}),
		sx("pew", "طلقة بيو", "Pew", "game", func(r *rand.Rand) []float64 { return sweep(0.18, 1800, 200, square, 0.001, 0.08) }),
		sx("shot", "طلقة", "Gunshot", "game", func(r *rand.Rand) []float64 { return mix(burst(r, 0.5, 5000, 0.07), kick(160, 40, 0.3)) }),
		sx("shotgun", "شوزن", "Shotgun", "game", func(r *rand.Rand) []float64 {
			return mix(burst(r, 0.8, 3500, 0.12), kick(120, 30, 0.45), at(0.35, gain(burst(r, 0.4, 1500, 0.1), 0.3)))
		}),
		sx("reload", "تعمير", "Reload", "game", func(r *rand.Rand) []float64 {
			c := func(cut float64) []float64 { return mix(burst(r, 0.05, cut, 0.008), gain(blip(cut/3, 0.03), 0.5)) }
			return cat(c(3000), gap(0.18), c(5000), gap(0.12), c(4000))
		}),
		sx("explosion-small", "انفجار صغير", "Small explosion", "game", func(r *rand.Rand) []float64 { return mix(burst(r, 0.9, 1200, 0.2), kick(90, 30, 0.5)) }),
		sx("pickup", "التقاط", "Pick up", "game", func(r *rand.Rand) []float64 { return steps([]float64{19, 26}, 0.06, square, 0.08) }),
		sx("oneup", "حياة زيادة", "Extra life", "game", func(r *rand.Rand) []float64 { return steps([]float64{16, 19, 28, 24, 26, 31}, 0.08, square, 0.12) }),
		sx("gameover", "جيم أوفر", "Game over", "game", func(r *rand.Rand) []float64 { return steps([]float64{7, 3, 0, -5, -8, -12}, 0.18, square, 0.25) }),
		sx("victory", "فوز", "Victory", "game", func(r *rand.Rand) []float64 {
			return cat(steps([]float64{3, 3, 3}, 0.12, square, 0.1), steps([]float64{3}, 0.35, square, 0.3), steps([]float64{-1, 1}, 0.18, square, 0.15), steps([]float64{3}, 0.7, square, 0.5))
		}),
		sx("select", "اختيار", "Select", "game", func(r *rand.Rand) []float64 { return cat(blip(1046, 0.04), blip(1568, 0.08)) }),
		sx("countdown-go", "عد تنازلي 3 2 1 يلا", "Countdown 3-2-1 go", "game", func(r *rand.Rand) []float64 {
			b := sweep(0.2, 660, 660, tri, 0.003, 0.15)
			return cat(b, gap(0.8), b, gap(0.8), b, gap(0.8), sweep(0.7, 1320, 1320, tri, 0.003, 0.4))
		}),
		sx("lockon", "تحديد هدف", "Lock on", "game", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 6; i++ {
				out = cat(out, blip(1500+float64(i)*150, 0.04), gap(0.08-float64(i)*0.01))
			}
			return cat(out, sweep(0.4, 2400, 2400, math.Sin, 0.002, 0.3))
		}),
		sx("level-done", "خلصت المرحلة", "Level complete", "game", func(r *rand.Rand) []float64 {
			return cat(steps([]float64{0, 4, 7, 12}, 0.1, square, 0.12), chord([]float64{hz(12), hz(16), hz(19)}, 0.8, square))
		}),
		sx("drop-item", "رمي غرض", "Drop item", "game", func(r *rand.Rand) []float64 {
			return cat(kick(400, 150, 0.08), gap(0.05), gain(kick(350, 150, 0.06), 0.5))
		}),
		sx("bonus", "بونص", "Bonus", "game", func(r *rand.Rand) []float64 {
			return echo(steps([]float64{24, 28, 31, 36}, 0.05, square, 0.08), 70, 0.4, 3)
		}),
		sx("hit-marker", "هيت ماركر", "Hit marker", "game", func(r *rand.Rand) []float64 { return mix(burst(r, 0.06, 9000, 0.01), blip(3200, 0.05)) }),
		sx("headshot", "هيدشوت", "Headshot", "game", func(r *rand.Rand) []float64 {
			return mix(burst(r, 0.12, 8000, 0.02), bell(2800, 0.5), kick(300, 80, 0.15))
		}),
		sx("respawn", "رجعة للعب", "Respawn", "game", func(r *rand.Rand) []float64 {
			return mix(reverse(noiseSweep(r, 0.8, 300, 5000, 0.4)), at(0.6, bell(1046, 0.6)))
		}),

		// ---- transitions
		sx("whoosh-long", "ووش طويل", "Long whoosh", "whoosh", func(r *rand.Rand) []float64 { return noiseSweep(r, 1.2, 200, 5000, 0.6) }),
		sx("whoosh-short", "ووش قصير", "Short whoosh", "whoosh", func(r *rand.Rand) []float64 { return noiseSweep(r, 0.25, 600, 8000, 0.5) }),
		sx("whoosh-low", "ووش ثقيل", "Deep whoosh", "whoosh", func(r *rand.Rand) []float64 {
			return mix(noiseSweep(r, 0.8, 120, 1500, 0.55), gain(sweep(0.8, 60, 120, math.Sin, 0.3, 0.3), 0.5))
		}),
		sx("whoosh-reverse", "ووش بالعكس", "Reverse whoosh", "whoosh", func(r *rand.Rand) []float64 { return reverse(noiseSweep(r, 0.9, 300, 6000, 0.3)) }),
		sx("swoosh-up", "سحبة لفوق", "Swoosh up", "whoosh", func(r *rand.Rand) []float64 {
			return mix(noiseSweep(r, 0.5, 400, 9000, 0.7), gain(sweep(0.5, 300, 1200, math.Sin, 0.2, 0.3), 0.25))
		}),
		sx("swoosh-down", "سحبة لتحت", "Swoosh down", "whoosh", func(r *rand.Rand) []float64 {
			return mix(noiseSweep(r, 0.5, 9000, 400, 0.3), gain(sweep(0.5, 1200, 300, math.Sin, 0.05, 0.3), 0.25))
		}),
		sx("pass-by", "شي يمر بسرعة", "Pass by", "whoosh", func(r *rand.Rand) []float64 {
			return mix(noiseSweep(r, 0.7, 500, 3000, 0.5), gain(sweep(0.7, 500, 250, saw, 0.3, 0.2), 0.15))
		}),
		sx("swipe", "سوايب", "Swipe", "whoosh", func(r *rand.Rand) []float64 { return noiseSweep(r, 0.18, 2000, 12000, 0.35) }),
		sx("zoom-in", "زووم دخول", "Zoom in", "whoosh", func(r *rand.Rand) []float64 {
			return mix(noiseSweep(r, 0.6, 300, 6000, 0.85), gain(sweep(0.6, 200, 800, saw, 0.4, 0.3), 0.2))
		}),
		sx("zoom-out", "زووم طلعة", "Zoom out", "whoosh", func(r *rand.Rand) []float64 {
			return mix(noiseSweep(r, 0.6, 6000, 300, 0.15), gain(sweep(0.6, 800, 200, saw, 0.05, 0.3), 0.2))
		}),
		sx("flip", "قلب صفحة", "Page flip", "whoosh", func(r *rand.Rand) []float64 {
			return cat(band(r, 0.15, 1500, 7000, func(t float64) float64 { return env(t, 0.04, 0.05) }), gain(burst(r, 0.05, 4000, 0.01), 0.6))
		}),
		sx("transition-hit", "انتقال بضربة", "Transition hit", "whoosh", func(r *rand.Rand) []float64 {
			return cat(reverse(noiseSweep(r, 0.5, 400, 7000, 0.3)), mix(kick(120, 40, 0.5), burst(r, 0.4, 3000, 0.08)))
		}),

		// ---- hits
		sx("punch", "بوكس", "Punch", "hit", func(r *rand.Rand) []float64 { return mix(kick(180, 60, 0.2), burst(r, 0.12, 2500, 0.03)) }),
		sx("kick-hit", "ركلة", "Kick", "hit", func(r *rand.Rand) []float64 { return mix(kick(220, 50, 0.25), burst(r, 0.08, 1800, 0.02)) }),
		sx("slam", "ضربة قوية", "Slam", "hit", func(r *rand.Rand) []float64 {
			return mix(kick(140, 35, 0.6), burst(r, 0.5, 1500, 0.12), gain(burst(r, 0.2, 8000, 0.03), 0.5))
		}),
		sx("metal", "حديد", "Metal clang", "hit", func(r *rand.Rand) []float64 { return mix(bell(523, 1.2), bell(1311, 0.8), burst(r, 0.05, 9000, 0.01)) }),
		sx("wood", "خشب", "Wood knock", "hit", func(r *rand.Rand) []float64 {
			return mix(sweep(0.15, 620, 560, math.Sin, 0.001, 0.03), gain(burst(r, 0.03, 3000, 0.005), 0.4))
		}),
		sx("knock", "طق طق على الباب", "Door knock", "hit", func(r *rand.Rand) []float64 {
			k := mix(kick(160, 90, 0.12), burst(r, 0.04, 1500, 0.01))
			return cat(k, gap(0.15), k, gap(0.15), k)
		}),
		sx("glass", "زجاج", "Glass", "hit", func(r *rand.Rand) []float64 { return mix(bell(3520, 0.9), bell(4699, 0.6), burst(r, 0.3, 12000, 0.06)) }),
		sx("thud", "طاحة", "Thud", "hit", func(r *rand.Rand) []float64 { return mix(kick(110, 40, 0.35), burst(r, 0.15, 600, 0.05)) }),
		sx("boom-deep", "بوم عميق", "Deep boom", "hit", func(r *rand.Rand) []float64 { return mix(kick(70, 25, 2), burst(r, 1.5, 400, 0.5)) }),
		sx("sub-drop", "سب دروب", "Sub drop", "hit", func(r *rand.Rand) []float64 { return sweep(2, 110, 30, math.Sin, 0.01, 1.2) }),
		sx("cinematic", "ضربة سينمائية", "Cinematic hit", "hit", func(r *rand.Rand) []float64 {
			return echo(mix(kick(90, 30, 1.4), burst(r, 1, 1800, 0.25), gain(bell(196, 1.4), 0.4)), 180, 0.3, 3)
		}),
		sx("braam", "برام", "Braam", "hit", func(r *rand.Rand) []float64 { return lowpass(soft(chord([]float64{55, 82.4, 110}, 2.2, saw), 2), 900) }),
		sx("slap", "كف", "Slap", "hit", func(r *rand.Rand) []float64 { return mix(burst(r, 0.1, 6000, 0.015), gain(kick(300, 150, 0.06), 0.5)) }),

		// ---- tension
		sx("riser-long", "تشويق طويل", "Long riser", "tension", func(r *rand.Rand) []float64 {
			return mix(noiseSweep(r, 4, 200, 9000, 0.97), gain(sweep(4, 110, 880, saw, 3.5, 0.3), 0.25))
		}),
		sx("riser-short", "تشويق قصير", "Short riser", "tension", func(r *rand.Rand) []float64 {
			return mix(noiseSweep(r, 1.2, 300, 8000, 0.95), gain(sweep(1.2, 220, 880, saw, 1, 0.2), 0.25))
		}),
		sx("drone", "تشويق ثابت", "Suspense drone", "tension", func(r *rand.Rand) []float64 {
			return wob(lowpass(chord([]float64{55, 58.3, 110}, 4, saw), 700), 0.3, 0.4)
		}),
		sx("heartbeat-fast", "نبض سريع", "Fast heartbeat", "tension", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 6; i++ {
				out = cat(out, kick(70, 45, 0.12), gap(0.08), gain(kick(65, 45, 0.12), 0.7), gap(0.18))
			}
			return out
		}),
		sx("tick-fast", "تكتكة سريعة", "Fast ticking", "tension", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 12; i++ {
				out = cat(out, mix(burst(r, 0.02, 9000, 0.003), blip(3000+float64(i%2)*600, 0.02)), gap(0.23))
			}
			return out
		}),
		sx("siren", "سيارة شرطة", "Siren", "tension", func(r *rand.Rand) []float64 {
			return tone(secsN(3), func(t float64) (float64, float64) { return 700 + 400*math.Sin(2*math.Pi*0.5*t), fadeEnd(t, 3) }, tri)
		}),
		sx("stinger", "دن دن دن", "Dun dun dun", "tension", func(r *rand.Rand) []float64 {
			n := func(f, d float64) []float64 {
				return lowpass(soft(chord([]float64{f, f * 1.5, f * 2}, d, saw), 1.5), 1600)
			}
			return cat(n(110, 0.35), gap(0.1), n(104, 0.35), gap(0.1), n(98, 1.6))
		}),
		sx("glitch-2", "قلتش قوي", "Heavy glitch", "tension", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 10; i++ {
				if r.Float64() < 0.5 {
					out = cat(out, crush(sweep(0.05+r.Float64()*0.06, 200+r.Float64()*2000, 100+r.Float64()*3000, square, 0.001, 0.05), 4, 8))
				} else {
					out = cat(out, burst(r, 0.04+r.Float64()*0.05, 8000, 0.03))
				}
			}
			return out
		}),
		sx("static", "تشويش راديو", "Static", "tension", func(r *rand.Rand) []float64 {
			return band(r, 1.5, 500, 9000, func(t float64) float64 { return 0.5 + 0.5*math.Sin(2*math.Pi*7*t)*math.Sin(2*math.Pi*1.3*t) })
		}),
		sx("alarm-2", "إنذار خطر", "Danger alarm", "tension", func(r *rand.Rand) []float64 {
			b := sweep(0.4, 600, 1200, square, 0.01, 0.4)
			return cat(b, b, b, b)
		}),
		sx("bomb-tick", "قنبلة موقوتة", "Bomb ticking", "tension", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 8; i++ {
				out = cat(out, blip(2000, 0.05), gap(0.5-float64(i)*0.05))
			}
			return cat(out, mix(kick(80, 25, 1.2), burst(r, 1, 1500, 0.3)))
		}),

		// ---- funny and cartoon
		sx("boing", "بوينق", "Boing", "fun", func(r *rand.Rand) []float64 {
			return tone(secsN(0.6), func(t float64) (float64, float64) {
				return 200 + 150*math.Exp(-t*4)*math.Sin(2*math.Pi*12*t), env(t, 0.002, 0.3) * fadeEnd(t, 0.6)
			}, math.Sin)
		}),
		sx("slide-up", "صفارة صاعدة", "Slide whistle up", "fun", func(r *rand.Rand) []float64 { return sweep(0.7, 500, 1800, math.Sin, 0.05, 1) }),
		sx("slide-down", "صفارة نازلة", "Slide whistle down", "fun", func(r *rand.Rand) []float64 { return sweep(0.7, 1800, 500, math.Sin, 0.05, 1) }),
		sx("honk", "بوري", "Honk", "fun", func(r *rand.Rand) []float64 { return lowpass(soft(chord([]float64{350, 440}, 0.4, saw), 2), 2500) }),
		sx("rimshot", "با دم تس", "Ba-dum-tss", "fun", func(r *rand.Rand) []float64 {
			return cat(snare(r, 0.15), gap(0.05), kick(150, 50, 0.2), gap(0.1), mix(hat(r, 0.6), gain(bell(4000, 0.6), 0.3)))
		}),
		sx("cuckoo", "كوكو", "Cuckoo", "fun", func(r *rand.Rand) []float64 {
			c := cat(sweep(0.18, 784, 784, math.Sin, 0.01, 0.2), sweep(0.3, 622, 622, math.Sin, 0.01, 0.3))
			return cat(c, gap(0.2), c)
		}),
		sx("cork", "فتح قنينة", "Cork pop", "fun", func(r *rand.Rand) []float64 {
			return mix(sweep(0.08, 300, 1200, math.Sin, 0.001, 0.02), burst(r, 0.05, 4000, 0.01))
		}),
		sx("zip", "سحاب", "Zip", "fun", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 25; i++ {
				out = cat(out, burst(r, 0.012, 6000, 0.003), gap(0.004))
			}
			return out
		}),
		sx("squeak", "صوت لعبة مطاط", "Squeak", "fun", func(r *rand.Rand) []float64 {
			return cat(sweep(0.12, 1800, 2600, tri, 0.01, 0.2), sweep(0.15, 2600, 2000, tri, 0.01, 0.2))
		}),
		sx("bonk", "بونك", "Bonk", "fun", func(r *rand.Rand) []float64 {
			return mix(sweep(0.25, 500, 380, tri, 0.001, 0.08), gain(burst(r, 0.03, 3000, 0.005), 0.5))
		}),
		sx("scratch", "سكراتش أسطوانة", "Record scratch", "fun", func(r *rand.Rand) []float64 {
			return band(r, 0.4, 300, 4000, func(t float64) float64 { return math.Abs(math.Sin(2 * math.Pi * 5 * t)) })
		}),
		sx("tada", "تادا", "Ta-da", "fun", func(r *rand.Rand) []float64 {
			return cat(chord([]float64{hz(3), hz(7), hz(10)}, 0.15, square), chord([]float64{hz(3), hz(7), hz(10), hz(15)}, 0.9, square))
		}),
		sx("run", "ركض كرتون", "Cartoon run", "fun", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 16; i++ {
				out = cat(out, blip(400+float64(i%2)*120, 0.04), gap(0.02))
			}
			return out
		}),
		sx("spring", "زمبرك", "Spring", "fun", func(r *rand.Rand) []float64 {
			return tone(secsN(0.8), func(t float64) (float64, float64) {
				return 300 + 250*math.Sin(2*math.Pi*18*t)*math.Exp(-t*3), env(t, 0.002, 0.4) * fadeEnd(t, 0.8)
			}, tri)
		}),
		sx("tiptoe", "مشي على أطراف الأصابع", "Tiptoe", "fun", func(r *rand.Rand) []float64 { return steps([]float64{7, 11, 7, 11, 9, 12, 9, 12}, 0.22, tri, 0.05) }),
		sx("magic", "سحر", "Magic", "fun", func(r *rand.Rand) []float64 {
			var parts [][]float64
			for i := 0; i < 14; i++ {
				parts = append(parts, at(float64(i)*0.05, gain(bell(1500+r.Float64()*3000, 0.5), 0.5)))
			}
			return mix(parts...)
		}),
		sx("fart", "صوت مضحك", "Raspberry", "fun", func(r *rand.Rand) []float64 {
			return lowpass(tone(secsN(0.6), func(t float64) (float64, float64) {
				return 90 + 20*math.Sin(2*math.Pi*9*t) + r.Float64()*15, env(t, 0.01, 0.4) * fadeEnd(t, 0.6)
			}, saw), 900)
		}),

		// ---- sci-fi
		sx("laser-2", "ليزر قوي", "Big laser", "scifi", func(r *rand.Rand) []float64 {
			return mix(sweep(0.4, 2500, 150, saw, 0.001, 0.2), gain(sweep(0.4, 2400, 140, square, 0.001, 0.2), 0.5))
		}),
		sx("laser-3", "ليزر سريع", "Rapid laser", "scifi", func(r *rand.Rand) []float64 {
			s := sweep(0.08, 2200, 600, square, 0.001, 0.05)
			return cat(s, gap(0.04), s, gap(0.04), s)
		}),
		sx("beam", "شعاع", "Beam", "scifi", func(r *rand.Rand) []float64 { return wob(sweep(1.2, 900, 1000, saw, 0.05, 2), 30, 0.6) }),
		sx("teleport", "انتقال آني", "Teleport", "scifi", func(r *rand.Rand) []float64 {
			return mix(tone(secsN(0.8), func(t float64) (float64, float64) {
				return 400 * math.Pow(8, t/0.8) * (1 + 0.3*math.Sin(2*math.Pi*40*t)), fadeEnd(t, 0.8) * env(t, 0.02, 0.5)
			}, math.Sin), gain(noiseSweep(r, 0.8, 1000, 10000, 0.8), 0.4))
		}),
		sx("robot-beeps", "روبوت يتكلم", "Robot beeps", "scifi", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 9; i++ {
				out = cat(out, blip(600+r.Float64()*1600, 0.05+r.Float64()*0.06), gap(0.03))
			}
			return out
		}),
		sx("computer", "كمبيوتر يحسب", "Computer data", "scifi", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 30; i++ {
				out = cat(out, sweep(0.03, 1000+float64(r.Intn(8))*250, 1000+float64(r.Intn(8))*250, square, 0.001, 0.05))
			}
			return out
		}),
		sx("ufo", "صحن طائر", "UFO", "scifi", func(r *rand.Rand) []float64 {
			return tone(secsN(2.5), func(t float64) (float64, float64) {
				return 600 + 200*math.Sin(2*math.Pi*6*t) + 300*math.Sin(2*math.Pi*0.4*t), fadeEnd(t, 2.5) * env(t, 0.2, 5)
			}, math.Sin)
		}),
		sx("warp", "سرعة الضوء", "Warp", "scifi", func(r *rand.Rand) []float64 {
			return mix(reverse(noiseSweep(r, 1.2, 200, 9000, 0.2)), gain(sweep(1.2, 80, 1600, saw, 1, 0.1), 0.3))
		}),
		sx("shield", "درع", "Shield", "scifi", func(r *rand.Rand) []float64 { return wob(chord([]float64{440, 660, 880}, 1, tri), 14, 0.5) }),
		sx("charge", "شحن طاقة", "Energy charge", "scifi", func(r *rand.Rand) []float64 {
			return tone(secsN(1.5), func(t float64) (float64, float64) {
				return 150 * math.Pow(10, t/1.5), math.Min(1, t/1.2) * fadeEnd(t, 1.5)
			}, saw)
		}),
		sx("shutdown", "طفي النظام", "Power off", "scifi", func(r *rand.Rand) []float64 {
			return tone(secsN(1.3), func(t float64) (float64, float64) { return 900 * math.Pow(0.05, t/1.3), fadeEnd(t, 1.3) * (1 - t/1.4) }, saw)
		}),
		sx("scanner", "سكانر", "Scanner", "scifi", func(r *rand.Rand) []float64 {
			return tone(secsN(2), func(t float64) (float64, float64) { return 1200 + 500*math.Sin(2*math.Pi*1.5*t), 0.6 * fadeEnd(t, 2) }, tri)
		}),
		sx("radar", "رادار", "Radar ping", "scifi", func(r *rand.Rand) []float64 { return echo(bell(1760, 0.5), 300, 0.45, 4) }),
		sx("door-scifi", "باب خيالي", "Sci-fi door", "scifi", func(r *rand.Rand) []float64 {
			return cat(mix(noiseSweep(r, 0.5, 300, 4000, 0.5), gain(sweep(0.5, 200, 400, saw, 0.05, 0.3), 0.3)), gain(kick(150, 60, 0.15), 0.6))
		}),

		// ---- sports
		sx("whistle", "صفارة حكم", "Referee whistle", "sport", func(r *rand.Rand) []float64 {
			w := tone(secsN(0.35), func(t float64) (float64, float64) { return 2900 + 120*math.Sin(2*math.Pi*45*t), fadeEnd(t, 0.35) }, math.Sin)
			return mix(w, gain(band(r, 0.35, 2500, 4000, func(float64) float64 { return 1 }), 0.15))
		}),
		sx("whistle-long", "صفارة النهاية", "Final whistle", "sport", func(r *rand.Rand) []float64 {
			w := func(d float64) []float64 {
				return tone(secsN(d), func(t float64) (float64, float64) { return 2900 + 120*math.Sin(2*math.Pi*45*t), fadeEnd(t, d) }, math.Sin)
			}
			return cat(w(0.3), gap(0.12), w(0.3), gap(0.12), w(1.1))
		}),
		sx("airhorn", "بوق الجماهير", "Air horn", "sport", func(r *rand.Rand) []float64 {
			h := func(d float64) []float64 { return lowpass(soft(chord([]float64{466, 554, 698}, d, saw), 2.5), 3500) }
			return cat(h(0.25), gap(0.08), h(0.25), gap(0.08), h(0.9))
		}),
		sx("buzzer-end", "صفارة نهاية الوقت", "Time's up buzzer", "sport", func(r *rand.Rand) []float64 { return soft(chord([]float64{120, 240, 360}, 1.4, square), 1.5) }),
		sx("boxing-bell", "جرس ملاكمة", "Boxing bell", "sport", func(r *rand.Rand) []float64 {
			b := mix(bell(880, 1.2), bell(1310, 0.9))
			return mix(b, at(0.25, b), at(0.5, b))
		}),
		sx("cheer", "تشجيع", "Cheer", "sport", func(r *rand.Rand) []float64 {
			return band(r, 3, 300, 3500, func(t float64) float64 {
				return math.Min(1, t/0.5) * (0.8 + 0.2*math.Sin(2*math.Pi*1.7*t)) * math.Min(1, (3-t)/1)
			})
		}),
		sx("crowd-ooh", "جمهور أووه", "Crowd ooh", "sport", func(r *rand.Rand) []float64 {
			return lowpass(mix(band(r, 1.8, 200, 1200, func(t float64) float64 { return math.Sin(math.Pi * t / 1.8) }), gain(chord([]float64{196, 247, 294}, 1.8, tri), 0.3)), 1500)
		}),
		sx("goal", "قول!", "Goal!", "sport", func(r *rand.Rand) []float64 {
			return mix(band(r, 3, 300, 4000, func(t float64) float64 { return math.Min(1, t/0.2) * math.Min(1, (3-t)/1.5) }), at(0.1, lowpass(soft(chord([]float64{466, 554, 698}, 1.2, saw), 2.5), 3500)))
		}),

		// ---- nature and places
		sx("wind", "رياح", "Wind", "nature", func(r *rand.Rand) []float64 {
			return band(r, 4, 200, 1200, func(t float64) float64 { return 0.5 + 0.4*math.Sin(2*math.Pi*0.35*t) + 0.1*math.Sin(2*math.Pi*1.3*t) })
		}),
		sx("rain", "مطر", "Rain", "nature", func(r *rand.Rand) []float64 {
			base := band(r, 4, 1500, 9000, func(t float64) float64 { return 0.5 * math.Min(1, t/0.5) * math.Min(1, (4-t)/0.5) })
			for i := 0; i < 120; i++ {
				d := burst(r, 0.02, 6000, 0.004)
				p := r.Intn(len(base) - len(d))
				for j, v := range d {
					base[p+j] += v * 0.4
				}
			}
			return base
		}),
		sx("thunder", "رعد", "Thunder", "nature", func(r *rand.Rand) []float64 {
			return mix(burst(r, 3, 500, 0.9), gain(burst(r, 0.5, 3000, 0.1), 0.5), kick(60, 25, 2))
		}),
		sx("waves", "أمواج", "Ocean waves", "nature", func(r *rand.Rand) []float64 {
			return band(r, 5, 300, 3000, func(t float64) float64 { return math.Pow(0.5+0.5*math.Sin(2*math.Pi*0.25*t-1.5), 2) })
		}),
		sx("fire", "نار", "Fire", "nature", func(r *rand.Rand) []float64 {
			base := band(r, 4, 100, 900, func(t float64) float64 { return 0.4 * math.Min(1, t/0.3) * math.Min(1, (4-t)/0.3) })
			for i := 0; i < 60; i++ {
				d := burst(r, 0.015, 5000, 0.003)
				p := r.Intn(len(base) - len(d))
				for j, v := range d {
					base[p+j] += v * (0.5 + r.Float64())
				}
			}
			return base
		}),
		sx("birds", "عصافير", "Birds", "nature", func(r *rand.Rand) []float64 {
			var parts [][]float64
			for i := 0; i < 10; i++ {
				f := 2500 + r.Float64()*2000
				parts = append(parts, at(r.Float64()*3, cat(sweep(0.06, f, f*1.3, math.Sin, 0.005, 0.05), sweep(0.05, f*1.2, f*0.9, math.Sin, 0.005, 0.04))))
			}
			return mix(parts...)
		}),
		sx("crickets", "صراصير الليل", "Crickets", "nature", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 8; i++ {
				out = cat(out, wob(sweep(0.25, 4500, 4500, math.Sin, 0.01, 1), 40, 0.9), gap(0.25))
			}
			return out
		}),
		sx("water-drop", "قطرة ماء", "Water drop", "nature", func(r *rand.Rand) []float64 { return sweep(0.15, 600, 1600, math.Sin, 0.002, 0.04) }),

		// ---- short music
		sx("drum-fill", "طبول قصيرة", "Drum fill", "music", func(r *rand.Rand) []float64 {
			return cat(snare(r, 0.1), snare(r, 0.1), snare(r, 0.1), snare(r, 0.1), mix(kick(150, 45, 0.4), hat(r, 0.4)))
		}),
		sx("hihat-roll", "هاي هات سريع", "Hi-hat roll", "music", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 16; i++ {
				out = cat(out, hat(r, 0.06+0.02*float64(i%2)))
			}
			return out
		}),
		sx("bass-808", "باص 808", "808 bass", "music", func(r *rand.Rand) []float64 { return soft(sweep(1.5, 110, 45, math.Sin, 0.002, 0.9), 1.8) }),
		sx("beat", "بيت قصير", "Short beat", "music", func(r *rand.Rand) []float64 {
			k, s, h := kick(150, 45, 0.25), snare(r, 0.2), hat(r, 0.1)
			bar := mix(k, at(0.25, h), at(0.5, s), at(0.75, h), at(0.875, gain(k, 0.7)))
			return cat(bar[:secsN(1)], bar)
		}),
		sx("stinger-major", "نغمة فرح", "Happy stinger", "music", func(r *rand.Rand) []float64 { return chord([]float64{hz(3), hz(7), hz(10), hz(15)}, 1.6, tri) }),
		sx("stinger-minor", "نغمة حزن", "Sad stinger", "music", func(r *rand.Rand) []float64 { return chord([]float64{hz(0), hz(3), hz(7), hz(12)}, 1.8, tri) }),
		sx("arp-up", "نغمات صاعدة", "Arpeggio up", "music", func(r *rand.Rand) []float64 { return steps([]float64{0, 4, 7, 12, 16, 19, 24}, 0.08, tri, 0.15) }),
		sx("arp-down", "نغمات نازلة", "Arpeggio down", "music", func(r *rand.Rand) []float64 { return steps([]float64{24, 19, 16, 12, 7, 4, 0}, 0.08, tri, 0.15) }),
		sx("church-bell", "جرس كبير", "Big bell", "music", func(r *rand.Rand) []float64 { return mix(bell(196, 3), gain(bell(392, 2), 0.5)) }),
		sx("piano-note", "نغمة بيانو", "Piano note", "music", func(r *rand.Rand) []float64 {
			return tone(secsN(1.5), func(t float64) (float64, float64) { return 523, env(t, 0.003, 0.5) * fadeEnd(t, 1.5) }, func(ph float64) float64 {
				return 0.6*math.Sin(ph) + 0.25*math.Sin(2*ph) + 0.1*math.Sin(3*ph)
			})
		}),
		sx("jingle", "جنقل قصير", "Short jingle", "music", func(r *rand.Rand) []float64 {
			return cat(steps([]float64{12, 16, 19}, 0.12, tri, 0.15), chord([]float64{hz(12), hz(16), hz(19), hz(24)}, 0.9, tri))
		}),
		sx("bass-drop", "دروب", "Bass drop", "music", func(r *rand.Rand) []float64 {
			return cat(reverse(noiseSweep(r, 1, 300, 8000, 0.2)), soft(mix(kick(120, 35, 1.2), sweep(1.2, 55, 40, saw, 0.01, 0.8)), 1.5))
		}),

		// ---- horror
		sx("creepy", "جو مرعب", "Creepy drone", "horror", func(r *rand.Rand) []float64 {
			return wob(lowpass(chord([]float64{65, 69, 98.5}, 5, saw), 500), 0.15, 0.5)
		}),
		sx("door-creak", "باب يصرصر", "Door creak", "horror", func(r *rand.Rand) []float64 {
			return lowpass(tone(secsN(1.6), func(t float64) (float64, float64) {
				return 180 + 120*math.Sin(2*math.Pi*0.8*t) + r.Float64()*40, env(t, 0.2, 2) * fadeEnd(t, 1.6) * (0.6 + 0.4*math.Sin(2*math.Pi*23*t))
			}, saw), 2500)
		}),
		sx("heartbeat-slow", "نبض بطيء", "Slow heartbeat", "horror", func(r *rand.Rand) []float64 {
			var out []float64
			for i := 0; i < 4; i++ {
				out = cat(out, kick(60, 40, 0.15), gap(0.12), gain(kick(55, 40, 0.15), 0.7), gap(0.6))
			}
			return out
		}),
		sx("whisper", "همس", "Whisper", "horror", func(r *rand.Rand) []float64 {
			return band(r, 2, 2000, 7000, func(t float64) float64 { return math.Abs(math.Sin(2*math.Pi*2.3*t)) * math.Sin(math.Pi*t/2) * 0.6 })
		}),
		sx("jumpscare", "خرعة", "Jump scare", "horror", func(r *rand.Rand) []float64 {
			return mix(soft(chord([]float64{233, 247, 466, 494}, 1.2, saw), 3), burst(r, 0.8, 6000, 0.2), kick(90, 30, 0.8))
		}),
		sx("ghost-moan", "صوت شبح", "Ghost moan", "horror", func(r *rand.Rand) []float64 {
			return echo(tone(secsN(2), func(t float64) (float64, float64) {
				return 300 + 80*math.Sin(2*math.Pi*0.7*t) + 10*math.Sin(2*math.Pi*6*t), math.Sin(math.Pi*t/2) * 0.7
			}, math.Sin), 250, 0.4, 4)
		}),
		sx("music-box", "صندوق موسيقى", "Music box", "horror", func(r *rand.Rand) []float64 {
			var parts [][]float64
			for i, s := range []float64{15, 19, 22, 27, 22, 19, 15, 10} {
				parts = append(parts, at(float64(i)*0.3, bell(hz(s), 0.8)))
			}
			return mix(parts...)
		}),
	}
}
