//go:build windows

package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/hotkey"
	"gamebooster/internal/i18n"
	"gamebooster/internal/recorder"
	"gamebooster/internal/voice"
	"gamebooster/internal/winsys"
)

const hkReplay = 6 // save the instant replay

// replayState is instant replay: a second recorder that keeps the last
// seconds in a temporary folder, and what saves them (word, shortcut, Stream Deck).
type replayState struct {
	rec    *recorder.Recorder
	mu     sync.Mutex
	sig    string // the settings the buffer runs with (restart when they change)
	fails  int
	failAt time.Time
	errMsg string
	saving atomic.Bool

	// listening for the word (the mic callbacks only touch the atomics: stopping
	// the mic waits for its thread, so they must never wait for mu)
	model    *voice.Model
	mic      *recorder.Source
	testing  atomic.Bool  // the test button is listening
	teaching atomic.Bool  // a take is being recorded: don't listen
	heard    atomic.Int64 // last time the word saved a replay (no double saves)

	// teaching the word: three recordings, 16 kHz mono
	takes [3][]float32
	recMu sync.Mutex
}

func voicePath() string { return filepath.Join(config.Dir(), "voice.json") }

func loadVoice() *voice.Model {
	b, err := os.ReadFile(voicePath())
	if err != nil {
		return nil
	}
	var m voice.Model
	if json.Unmarshal(b, &m) != nil || !m.Ready() {
		return nil
	}
	return &m
}

func (a *App) initReplay() {
	dir := filepath.Join(localAppData(), config.AppName, "Replay")
	a.replay = &replayState{rec: recorder.NewReplay(a.rec.Library(), dir), model: loadVoice()}
	a.initMoments()
	a.replay.rec.OnStatus = func(recorder.Status) { a.emit("replay_state", a.replayInfo()) }
	go func() {
		time.Sleep(5 * time.Second) // let the program settle first
		for !a.quitting.Load() {
			a.replaySync()
			time.Sleep(3 * time.Second)
		}
	}()
}

// micTarget is the microphone the recording uses (the first input track).
func micTarget(rc config.RecSettings) string {
	for _, t := range rc.Tracks {
		if t.Kind == "input" {
			return t.Target
		}
	}
	return ""
}

// replaySig is what the buffer depends on; volumes change live, so they don't count.
func replaySig(s config.Settings) string {
	rc := s.Rec
	rc.Tracks = append([]config.RecTrack(nil), rc.Tracks...)
	for i := range rc.Tracks {
		rc.Tracks[i].Volume = nil
	}
	b, _ := json.Marshal(rc)
	return fmt.Sprintf("%d|%s", replayHolds(s), b)
}

// replayHolds is how many seconds the buffer keeps: what instant replay is set
// to, and enough for a strong moment when those are saved by themselves.
func replayHolds(s config.Settings) int {
	n := 0
	if s.Replay.On {
		n = s.Replay.Seconds
	}
	if s.Clips.Auto {
		n = max(n, momentHold)
	}
	return max(n, 10)
}

// replaySync starts or stops the buffer and the word listener to match the
// settings and whether a game is running. Runs every few seconds.
func (a *App) replaySync() {
	r := a.replay
	s := a.store.Get()
	game := a.currentGame()
	want := recorder.EngineReady() && s.Rec.Folder != "" && ((s.Replay.On && (s.Replay.OutsideGame || game != "")) || (s.Clips.Auto && game != ""))
	active := r.rec.Active()
	sig := replaySig(s)

	r.mu.Lock()
	changed := active && r.sig != sig
	wait := time.Duration(min(r.fails, 15)) * 20 * time.Second // after a failure: wait longer each time
	retryOK := r.fails == 0 || time.Since(r.failAt) > wait
	r.mu.Unlock()

	switch {
	case active && (!want || changed):
		r.rec.Stop()
		for i := 0; i < 100 && r.rec.Active(); i++ {
			time.Sleep(100 * time.Millisecond)
		}
		if !want {
			r.mu.Lock()
			r.fails, r.errMsg = 0, ""
			r.mu.Unlock()
		}
	case want && !active && retryOK:
		err := r.rec.StartReplay(s.Rec, replayHolds(s), game)
		r.mu.Lock()
		if err != nil {
			r.fails++
			r.failAt = time.Now()
			_, r.errMsg = recMessage(err)
			if r.fails == 1 {
				config.Logf("%s %s", i18n.T("الإعادة الفورية ما اشتغلت:"), r.errMsg)
			}
		} else {
			r.fails, r.errMsg, r.sig = 0, "", sig
		}
		r.mu.Unlock()
		a.emit("replay_state", a.replayInfo())
	}
	a.voiceSync()
}

// dropMic stops listening (outside the lock: Stop waits for the mic thread).
func (r *replayState) dropMic() {
	r.mu.Lock()
	m := r.mic
	r.mic = nil
	r.mu.Unlock()
	if m != nil {
		m.Stop()
	}
}

// voiceSync listens to the mic only while the buffer runs and the word is on
// (or while the test button is on).
func (a *App) voiceSync() {
	r := a.replay
	s := a.store.Get()
	r.mu.Lock()
	want := r.model != nil && !r.teaching.Load() && (r.testing.Load() || (s.Replay.On && s.Replay.Voice && r.rec.Active()))
	if !want || r.mic != nil {
		r.mu.Unlock()
		if !want {
			r.dropMic()
		}
		return
	}
	m := *r.model
	m.SetSensitivity(s.Replay.Sensitivity)
	d := voice.NewDetector(m)
	d.OnHeard = func(dist float64, ok bool) {
		if r.testing.Load() {
			if math.IsInf(dist, 0) || math.IsNaN(dist) {
				dist = -1
			}
			a.emit("voice_heard", map[string]any{"ok": ok, "dist": dist, "thr": m.Threshold})
		}
	}
	d.OnWord = func(float64) {
		now := time.Now().UnixNano()
		if r.testing.Load() || now-r.heard.Load() < int64(4*time.Second) {
			return
		}
		r.heard.Store(now)
		go a.replaySave("voice")
	}
	var feedMu sync.Mutex
	r.mic = recorder.StartSource("input", micTarget(s.Rec), func(_ float64, f []float32) {
		feedMu.Lock()
		d.Feed(f)
		feedMu.Unlock()
	})
	r.mu.Unlock()
}

// replaySave saves the last seconds (word, shortcut, Stream Deck, page).
func (a *App) replaySave(from string) {
	r := a.replay
	s := a.store.Get()
	note := func(title, text string) {
		a.emit("toast", map[string]string{"text": title + " " + text})
		if s.Notify {
			a.wv.Dispatch(func() { a.tray.Notify(title, text) })
		}
	}
	if !s.Replay.On {
		note(i18n.T("الإعادة الفورية طافية"), i18n.T("شغّلها من صفحة التصوير."))
		return
	}
	if !r.rec.Active() {
		why := i18n.T("تشتغل بس وقت اللعب.")
		r.mu.Lock()
		if r.errMsg != "" {
			why = r.errMsg
		}
		r.mu.Unlock()
		note(i18n.T("الإعادة الفورية مب شغّالة الحين"), why)
		return
	}
	if !r.saving.CompareAndSwap(false, true) {
		return
	}
	defer r.saving.Store(false)
	a.flashOverlay(i18n.T("⏺ جاري حفظ الإعادة..."))
	clip, err := r.rec.SaveReplay(s.Replay.Seconds, nil)
	if err != nil {
		msg := i18n.T("ما انحفظت الإعادة: ") + err.Error()
		if errors.Is(err, recorder.ErrReplayEmpty) {
			msg = i18n.T("الإعادة توها بادية، انتظر ثواني وجرّب.")
		}
		config.Logf("%s", msg)
		a.flashOverlay("")
		note(i18n.T("ما انحفظت الإعادة"), msg)
		return
	}
	a.flashOverlay(i18n.T("✓ انحفظت الإعادة"))
	a.emit("rec_clips", a.rec.Library().List())
	a.emit("replay_saved", map[string]any{"clip": clip, "from": from})
	if s.Notify {
		a.wv.Dispatch(func() {
			a.tray.Notify(i18n.T("انحفظت الإعادة ✓"), fmt.Sprintf(i18n.T("آخر %s: %s"), replayLen(s.Replay.Seconds), filepath.Base(clip.File)))
		})
	}
}

// replayLen says a buffer length in words ("دقيقة", "30 ثانية").
func replayLen(sec int) string {
	switch {
	case sec == 60:
		return i18n.T("دقيقة")
	case sec == 120:
		return i18n.T("دقيقتين")
	case sec%60 == 0 && sec/60 > 10: // Arabic: 11 and up take the singular
		return fmt.Sprintf(i18n.T("%d دقيقة"), sec/60)
	case sec%60 == 0:
		return fmt.Sprintf(i18n.T("%d دقايق"), sec/60)
	case sec > 60:
		return fmt.Sprintf(i18n.T("%s دقايق"), strconv.FormatFloat(float64(sec)/60, 'f', 1, 64))
	}
	return fmt.Sprintf(i18n.T("%d ثانية"), sec)
}

// flashOverlay shows a short line on the overlay when the normal recording
// isn't using it (the overlay may be the only thing visible in a game).
func (a *App) flashOverlay(text string) {
	if a.rec.Active() {
		return
	}
	a.overlay.SetRec(text)
	if text != "" && !strings.HasPrefix(text, "⏺") {
		time.AfterFunc(2500*time.Millisecond, func() {
			if !a.rec.Active() {
				a.overlay.SetRec("")
			}
		})
	}
}

func (a *App) replayInfo() map[string]any {
	r := a.replay
	s := a.store.Get()
	r.mu.Lock()
	defer r.mu.Unlock()
	state := "off"
	switch {
	case r.rec.Active() && s.Replay.On:
		state = "on"
	case s.Replay.On && r.errMsg != "":
		state = "error"
	case s.Replay.On && s.Rec.Folder == "":
		state = "no_folder"
	case s.Replay.On:
		state = "waiting" // waits for a game
	}
	return map[string]any{
		"settings": s.Replay, "state": state, "error": r.errMsg,
		"voice": r.model != nil, "listening": r.mic != nil && !r.testing.Load(),
		"folder": filepath.Join(config.Dir(), "Stream Deck"),
	}
}

// setReplayHotkey registers, moves or removes the save shortcut.
func (a *App) setReplayHotkey(use bool, combo string) (ok bool, reason string) {
	if a.hotkeys == nil {
		return true, ""
	}
	if !use {
		a.hotkeys.Unbind(hkReplay)
		return true, ""
	}
	m, vk, valid := hotkey.Parse(combo)
	if !valid {
		return false, "invalid"
	}
	if !a.hotkeys.Rebind(winsys.Hotkey{ID: hkReplay, Mods: m, Key: vk}) {
		return false, "taken"
	}
	return true, ""
}

// recordTake records 2.5 seconds from the mic for teaching the word.
func recordTake(target string) []float32 {
	var mu sync.Mutex
	var down voice.Down
	var out []float32
	src := recorder.StartSource("input", target, func(_ float64, f []float32) {
		mu.Lock()
		out = append(out, down.Push(f)...)
		mu.Unlock()
	})
	time.Sleep(2500 * time.Millisecond)
	src.Stop()
	mu.Lock()
	defer mu.Unlock()
	return append([]float32(nil), out...)
}

func peakOf(x []float32) float64 {
	p := 0.0
	for _, v := range x {
		p = math.Max(p, math.Abs(float64(v)))
	}
	return p
}

func (a *App) bindReplay(b func(string, any)) {
	r := a.replay
	b("gbReplayInfo", func() map[string]any { return a.replayInfo() })
	b("gbReplaySave", func() { go a.replaySave("page") })
	b("gbReplaySet", func(v config.ReplaySettings) map[string]any {
		prev := a.store.Get().Replay
		v.Hotkey = hotkey.Normalize(v.Hotkey)
		if v.Hotkey == "" {
			v.Hotkey = prev.Hotkey
		}
		cur := a.store.Get()
		if v.UseHotkey && (strings.EqualFold(v.Hotkey, cur.RecHotkey) || strings.EqualFold(v.Hotkey, cur.MarkerHotkey) || (cur.Clips.ShotKey && strings.EqualFold(v.Hotkey, cur.Clips.ShotHotkey))) {
			return map[string]any{"ok": false, "reason": "same", "info": a.replayInfo()}
		}
		if v.UseHotkey != prev.UseHotkey || v.Hotkey != prev.Hotkey {
			if ok, why := a.setReplayHotkey(v.UseHotkey, v.Hotkey); !ok {
				return map[string]any{"ok": false, "reason": why, "info": a.replayInfo()}
			}
		}
		if v.Voice && r.model == nil {
			v.Voice = false // teach the word first
		}
		a.store.Update(func(s *config.Settings) { s.Replay = v })
		if v.On && !prev.On {
			config.Logf(i18n.T("شغّلت الإعادة الفورية: آخر %s"), replayLen(a.store.Get().Replay.Seconds))
		}
		if v.Sensitivity != prev.Sensitivity { // listen again with the new setting
			r.dropMic()
		}
		go a.replaySync()
		return map[string]any{"ok": true, "info": a.replayInfo()}
	})
	// teaching the word: step 0..2 records one take
	b("gbVoiceTake", func(step int) {
		if step < 0 || step > 2 {
			return
		}
		go func() {
			r.recMu.Lock()
			defer r.recMu.Unlock()
			r.teaching.Store(true) // the listener would hear the word too
			r.dropMic()
			defer func() { r.teaching.Store(false); go a.voiceSync() }()
			take := recordTake(micTarget(a.store.Get().Rec))
			res := map[string]any{"step": step, "ok": false}
			switch {
			case peakOf(take) < 0.02:
				res["reason"] = "quiet"
			case voice.Utterance(take) == nil:
				res["reason"] = "unclear"
			default:
				r.takes[step] = take
				res["ok"] = true
			}
			a.emit("voice_take", res)
		}()
	})
	b("gbVoiceTrain", func() map[string]any {
		r.recMu.Lock()
		takes := r.takes
		r.recMu.Unlock()
		recs := [][]float32{}
		for _, t := range takes {
			if t != nil {
				recs = append(recs, t)
			}
		}
		m, err := voice.Train(recs, a.store.Get().Replay.Sensitivity)
		if err != nil {
			return map[string]any{"ok": false}
		}
		data, _ := json.Marshal(m)
		if err := os.WriteFile(voicePath(), data, 0o644); err != nil {
			return map[string]any{"ok": false}
		}
		r.mu.Lock()
		r.model = &m
		r.mu.Unlock()
		r.dropMic()
		a.store.Update(func(s *config.Settings) { s.Replay.Voice = true })
		config.Logf("%s", i18n.T("انحفظت كلمة الإعادة الفورية"))
		go a.voiceSync()
		return map[string]any{"ok": true, "info": a.replayInfo()}
	})
	// test: listen for a while and say how close each word was
	b("gbVoiceTest", func(on bool) {
		go func() {
			r.testing.Store(on)
			r.dropMic()
			a.voiceSync()
		}()
	})
	b("gbVoiceForget", func() map[string]any {
		_ = os.Remove(voicePath())
		r.mu.Lock()
		r.model = nil
		r.mu.Unlock()
		r.recMu.Lock()
		r.takes = [3][]float32{}
		r.recMu.Unlock()
		a.store.Update(func(s *config.Settings) { s.Replay.Voice = false })
		go a.voiceSync()
		return a.replayInfo()
	})
	b("gbReplayDeck", func() {
		go func() {
			dir := a.syncColorShortcuts()
			winsys.OpenURL(dir)
		}()
	})
}
