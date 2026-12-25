//go:build windows

package ui

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/hotkey"
	"gamebooster/internal/i18n"
	"gamebooster/internal/moments"
	"gamebooster/internal/recorder"
	"gamebooster/internal/winsys"
)

const (
	momentHold = 90 // seconds the buffer keeps for strong moments
	momentLead = 14 // seconds kept from before one: how it came to it
	momentMost = 12 // clips kept from one game; after that only stronger ones
)

// momentsState finds strong moments by the sound while a game runs.
type momentsState struct {
	mu      sync.Mutex
	replay  *moments.Detector // of the buffer: they become clips
	rec     *moments.Detector // of a normal recording: they become markers
	saved   []recorder.Clip   // this game's
	saving  atomic.Int32
	noSpace atomic.Bool
}

var moment momentsState

// gameTitle is a game's real name, from the library ("" = not known).
func (a *App) gameTitle(exe string) string {
	a.lib.mu.Lock()
	defer a.lib.mu.Unlock()
	for _, g := range a.lib.found {
		if g.Exe != "" && g.Exe == exe {
			return g.Name
		}
	}
	return ""
}

func (a *App) initMoments() {
	recorder.GameFolder = a.gameTitle
	hear := func(which **moments.Detector, on func(config.Settings) bool, hasMic func() bool, found func(moments.Moment, float64)) func(string, []float32) {
		times := map[string]float64{}
		var s config.Settings // read once a second: this runs for every bit of sound
		var read time.Time
		return func(kind string, frames []float32) {
			role := moments.Other
			switch kind {
			case "input":
				role = moments.Mic
			case "allbut", "output":
				role = moments.Game
			default:
				return
			}
			moment.mu.Lock()
			if time.Since(read) > time.Second {
				s, read = a.store.Get(), time.Now()
			}
			if !on(s) {
				*which = nil
				moment.mu.Unlock()
				return
			}
			if *which == nil {
				*which = &moments.Detector{HasMic: hasMic()}
				clear(times)
			}
			(*which).Level = s.Clips.Level
			const rate = 48000 * 2 // both sides, one after the other
			t := times[kind]
			m, ok := (*which).Add(role, t, frames, rate)
			t += float64(len(frames)) / rate
			times[kind] = t
			moment.mu.Unlock()
			if ok {
				go found(m, t)
			}
		}
	}
	mic := func() bool { return hasInput(a.store.Get().Rec) }
	a.replay.rec.Listen = hear(&moment.replay, func(s config.Settings) bool { return s.Clips.Auto }, mic, func(m moments.Moment, now float64) { a.momentSave(m, now) })
	a.rec.Listen = hear(&moment.rec, func(s config.Settings) bool { return s.Clips.Marks }, mic, func(m moments.Moment, now float64) {
		if a.rec.MarkerAgo(now - m.Start + 2) {
			a.markAt.Store(time.Now().UnixNano())
		}
	})
}

func hasInput(rc config.RecSettings) bool {
	for _, t := range rc.Tracks {
		if t.Kind == "input" {
			return true
		}
	}
	return false
}

// momentsNew: another game starts, with its own best moments.
func (a *App) momentsNew() {
	moment.mu.Lock()
	moment.saved, moment.replay = nil, nil
	moment.mu.Unlock()
	moment.noSpace.Store(false)
}

// momentSave saves a strong moment that has just ended.
func (a *App) momentSave(m moments.Moment, now float64) {
	s := a.store.Get()
	moment.mu.Lock()
	weakest := -1
	for i, c := range moment.saved {
		if weakest < 0 || c.Score < moment.saved[weakest].Score {
			weakest = i
		}
	}
	full := len(moment.saved) >= momentMost
	if full && m.Score <= moment.saved[weakest].Score {
		moment.mu.Unlock()
		return
	}
	moment.mu.Unlock()
	if free, _ := diskFree(s.Rec.Folder); free > 0 && free < 5<<30 {
		if !moment.noSpace.Swap(true) {
			msg := i18n.T("ما بقى مساحة كافية بمكان الحفظ، فوقفنا حفظ اللقطات لين تفضي مساحة.")
			config.Logf("%s", msg)
			a.addNote(msg, "warn")
		}
		return
	}
	moment.saving.Add(1)
	defer moment.saving.Add(-1)
	secs := int(now-m.Start) + momentLead
	clip, err := a.replay.rec.SaveReplay(secs, func(c *recorder.Clip) { c.Auto, c.Score, c.Replay = true, m.Score, false })
	if err != nil {
		config.Logf(i18n.T("ما انحفظت لقطة قوية: %v"), err)
		return
	}
	a.flashOverlay(i18n.T("★ انحفظت لقطة"))
	moment.mu.Lock()
	moment.saved = append(moment.saved, clip)
	var drop recorder.Clip
	if len(moment.saved) > momentMost {
		drop = moment.saved[weakest]
		moment.saved = append(moment.saved[:weakest], moment.saved[weakest+1:]...)
	}
	moment.mu.Unlock()
	if drop.File != "" { // only one this program saved in this very game, and nobody asked to keep
		if c, ok := a.rec.Library().Get(drop.File); ok && c.Auto && !c.Kept {
			_ = a.rec.Library().Delete(c.File)
		}
	}
	a.emit("rec_clips", a.rec.Library().List())
}

// screenshot saves a picture of the recorded screen (shortcut, page).
func (a *App) screenshot() {
	s := a.store.Get()
	c, err := recorder.Screenshot(a.rec.Library(), s.Rec, a.currentGame())
	if err != nil {
		code, msg := recMessage(err)
		if code == "no_folder" {
			a.wv.Dispatch(func() { a.show() })
			a.emit("rec_need_folder", nil)
			return
		}
		config.Logf("%s %v", i18n.T("ما انحفظت صورة الشاشة:"), err)
		if code == "error" {
			msg = i18n.T("ما انحفظت صورة الشاشة. التفاصيل بالسجل.")
		}
		a.emit("toast", map[string]string{"text": msg, "kind": "err"})
		a.flashOverlay(i18n.T("ما انحفظت الصورة"))
		return
	}
	config.Logf(i18n.T("انحفظت صورة الشاشة: %s"), c.File)
	a.flashOverlay(i18n.T("✓ انحفظت الصورة"))
	a.emit("rec_clips", a.rec.Library().List())
	a.emit("toast", map[string]string{"text": i18n.T("انحفظت صورة الشاشة ✓ تلقاها بالمكتبة."), "kind": "ok"})
}

// shotsAr counts moments in words.
func shotsAr(n int) string {
	switch {
	case n == 1:
		return i18n.T("لقطة وحدة")
	case n == 2:
		return i18n.T("لقطتين")
	case n > 10:
		return fmt.Sprintf(i18n.T("%d لقطة"), n)
	}
	return fmt.Sprintf(i18n.T("%d لقطات"), n)
}

func (a *App) bindMoments(b func(string, any)) {
	b("gbClipsSet", func(v config.ClipSettings) map[string]any {
		cur := a.store.Get()
		v.ShotHotkey = hotkey.Normalize(v.ShotHotkey)
		if v.ShotHotkey == "" {
			v.ShotHotkey = cur.Clips.ShotHotkey
		}
		if a.hotkeys != nil && v.ShotKey != cur.Clips.ShotKey {
			if !v.ShotKey {
				a.hotkeys.Unbind(hkShot)
			} else if m, vk, ok := hotkey.Parse(v.ShotHotkey); !ok || !a.hotkeys.Rebind(winsys.Hotkey{ID: hkShot, Mods: m, Key: vk}) {
				return map[string]any{"ok": false, "reason": "taken", "settings": cur}
			}
		}
		a.store.Update(func(s *config.Settings) { s.Clips = v })
		if v.Auto && !cur.Clips.Auto {
			config.Logf("%s", i18n.T("شغّلت حفظ أقوى اللحظات تلقائياً"))
		}
		go a.replaySync()
		return map[string]any{"ok": true, "settings": a.store.Get()}
	})
	b("gbShot", func() { go a.screenshot() })
	b("gbLibKeep", func(file string, keep bool) bool {
		ok := a.rec.Library().Keep(file, keep)
		a.emit("rec_clips", a.rec.Library().List())
		return ok
	})
	// several clips at once, to the Recycle Bin (the page asked first)
	b("gbLibTidy", func(files []string) map[string]any {
		n, size := 0, int64(0)
		for _, f := range files {
			c, ok := a.rec.Library().Get(f)
			if !ok {
				continue
			}
			if winsys.ToRecycleBin(c.File) != nil {
				continue
			}
			if _, err := os.Stat(c.File); err == nil {
				continue
			}
			n, size = n+1, size+c.Size
		}
		list := a.rec.Library().List() // forgets the ones that are gone
		a.emit("rec_clips", list)
		if n > 0 {
			config.Logf(i18n.T("انتقل %d مقطع قديم لسلة المحذوفات"), n)
		}
		return map[string]any{"count": n, "size": size}
	})
}
