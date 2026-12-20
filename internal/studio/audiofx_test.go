package studio

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFxNormalize(t *testing.T) {
	if (&AudioFx{Preset: "x"}).normalize() != nil {
		t.Fatal("nothing set should be nil")
	}
	fx := (&AudioFx{Gain: 50, HighPass: 10, Gate: 300, Bass: -40, Pitch: 30}).normalize()
	if fx == nil || fx.Gain != 20 || fx.HighPass != 40 || fx.Gate != 100 || fx.Bass != -12 || fx.Pitch != 12 {
		t.Fatalf("clamp: %+v", fx)
	}
	if FxChain(&AudioFx{Off: true, Gain: 3}) != "" || FxChain(nil) != "" {
		t.Fatal("off / nil")
	}
	c := FxChain(&AudioFx{HighPass: 80, Denoise: 50, Gate: 30, Bass: 2, Mid: -1, Treble: 3, DeEss: 40, Comp: 60, Pitch: -3, Echo: 30, Gain: 2, Limit: true})
	order := []string{"highpass", "afftdn", "agate", "bass", "equalizer", "treble", "deesser", "acompressor", "asetrate", "aecho", "volume", "alimiter"}
	last := -1
	for _, f := range order {
		i := strings.Index(c, f+"=")
		if i < 0 || i < last {
			t.Fatalf("order of %s in %s", f, c)
		}
		last = i
	}
}

// every filter, alone and all together, at both ends, runs in the real
// FFmpeg and keeps the length of the sound
func TestFxChainRuns(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	cases := []AudioFx{
		{Gain: -20}, {Gain: 20}, {HighPass: 40}, {HighPass: 400}, {Gate: 1}, {Gate: 100}, {Denoise: 1}, {Denoise: 100},
		{Comp: 1}, {Comp: 100}, {Limit: true}, {Bass: -12, Mid: 12, Treble: -12}, {Bass: 12, Mid: -12, Treble: 12},
		{DeEss: 1}, {DeEss: 100}, {Echo: 1}, {Echo: 100}, {Pitch: -12}, {Pitch: 12}, {Pitch: 1},
		{HighPass: 400, Denoise: 100, Gate: 100, Bass: 12, Mid: 12, Treble: 12, DeEss: 100, Comp: 100, Pitch: -12, Echo: 100, Gain: 20, Limit: true},
		{Voice: "demon", Pitch: 3, Comp: 50, Limit: true},
	}
	for v := range VoiceFx { // every sound effect
		cases = append(cases, AudioFx{Voice: v})
	}
	if len(VoiceFx) < 25 {
		t.Fatalf("%d sound effects", len(VoiceFx))
	}
	if (&AudioFx{Voice: "nope"}).normalize() != nil || (&AudioFx{Voice: "robot"}).normalize() == nil {
		t.Fatal("voice name")
	}
	for i, fx := range cases {
		out := filepath.Join(dir, "o.wav")
		run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "aevalsrc='0.4*sin(2*PI*300*t)+0.05*random(0)':d=3:s=48000",
			"-af", "aformat=sample_rates=48000:channel_layouts=stereo,"+FxChain(&fx), "-t", "3", out)
		if d, _ := probe(t, out); math.Abs(d-3) > 0.1 {
			t.Fatalf("case %d (%+v): length %.3f\n%s", i, fx, d, FxChain(&fx))
		}
	}
}

// filters on the mic, the music and the effects, in a whole export
func TestExportWithFx(t *testing.T) {
	ffmpegOK(t)
	dir := t.TempDir()
	clip := makeClip(t, dir)
	p := New(Info{File: clip, Duration: 8, Width: 640, Height: 360, FPS: 30,
		Tracks: []string{"Mix", "Game", "Mic", "Discord"}, Kinds: []string{"mix", "allbut", "input", "app"}})
	p.Segments = []Segment{{ID: "a", In: 0, Out: 3, Speed: 1}, {ID: "b", In: 4, Out: 8, Speed: 1.5}}
	p.Tracks[2].Fx = &AudioFx{Preset: "clear", HighPass: 80, Denoise: 40, Gate: 30, Comp: 50, DeEss: 30, Limit: true}
	p.Tracks[1].Fx = &AudioFx{Pitch: 4, Echo: 40}
	music := filepath.Join(dir, "music.wav")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "sine=f=200:d=20", music)
	sfx := filepath.Join(dir, "sfx.wav")
	run(t, "-v", "error", "-y", "-f", "lavfi", "-i", "anoisesrc=d=0.4", sfx)
	p.Audio = []AudioClip{
		{ID: "m", Kind: "music", File: music, Start: 0, Len: 5, Volume: 60},
		{ID: "s1", Kind: "sfx", File: sfx, Start: 1, Len: 0.4, Volume: 100},
		{ID: "s2", Kind: "sfx", File: sfx, Start: 3, Len: 0.4, Volume: 100},
	}
	p.Duck = 50
	// three audio tracks: music on the first, effects on the second (filters on both), a muted third
	p.Audio[2].Track = 1
	p.Audio = append(p.Audio, AudioClip{ID: "m2", Kind: "music", File: music, Start: 4, Len: 2, Volume: 50, Track: 2})
	p.AudioTracks = 3
	p.Rows = []Bus{{Volume: 100, Fx: &AudioFx{Bass: -4, Treble: 2}}, {Volume: 80, Fx: &AudioFx{Echo: 50, Gain: -3}}, {Volume: 100, Mute: true}}
	o := testOpts(dir, 640, 360)
	args, err := BuildExport(p, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, args...)
	if d, _ := probe(t, o.Out); math.Abs(d-p.OutDuration()) > 0.15 {
		t.Fatalf("length %.3f want %.3f", d, p.OutDuration())
	}
	// evened to YouTube's loudness (-14 LUFS)
	p.Loud = "youtube"
	o.Out = filepath.Join(dir, "loud.mp4")
	args, _ = BuildExport(p, o, nil)
	run(t, args...)
	if d, _ := probe(t, o.Out); math.Abs(d-p.OutDuration()) > 0.15 {
		t.Fatalf("loud length %.3f", d)
	}
	out := run(t, "-hide_banner", "-nostats", "-i", o.Out, "-af", "ebur128", "-f", "null", "-")
	i := strings.LastIndex(out, "I:")
	var lufs float64
	if i < 0 {
		t.Fatalf("no loudness: %s", out)
	}
	fmt.Sscanf(strings.TrimSpace(out[i+2:]), "%f", &lufs)
	if math.Abs(lufs+14) > 2.5 {
		t.Fatalf("loudness %.1f LUFS, want about -14", lufs)
	}
	p.Loud = ""
	if g, _ := os.ReadFile(o.GraphFile); !strings.Contains(string(g), "[micsc0]") || strings.Contains(string(g), "[micsc2]") || !strings.Contains(string(g), "[au3]volume=0.000[row2]") {
		t.Fatalf("music goes down under the mic (not on the muted track):\n%s", g)
	}
	// one sound effect alone, and filters that are off
	p.Audio = p.Audio[:2]
	p.Tracks[2].Fx.Off = true
	o.Out = filepath.Join(dir, "b.mp4")
	args, _ = BuildExport(p, o, nil)
	run(t, args...)
}
