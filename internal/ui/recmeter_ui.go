//go:build windows

package ui

import (
	"sync"
	"sync/atomic"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/recorder"
)

// recMeters feeds the level bars on the Recording page: from the recording when
// one is running, otherwise from a light listen-only monitor. It runs only while
// the page is open.
type recMeters struct {
	on    atomic.Bool
	loop  atomic.Bool
	dirty atomic.Bool // tracks changed: reopen the monitor
	mu    sync.Mutex
	mon   *recorder.LevelMonitor
}

func (a *App) metersStop() {
	a.meters.mu.Lock()
	if a.meters.mon != nil {
		a.meters.mon.Stop()
		a.meters.mon = nil
	}
	a.meters.mu.Unlock()
}

func (a *App) metersLoop() {
	if !a.meters.loop.CompareAndSwap(false, true) {
		return
	}
	defer a.meters.loop.Store(false)
	defer a.metersStop()
	tk := time.NewTicker(100 * time.Millisecond)
	defer tk.Stop()
	for range tk.C {
		if !a.meters.on.Load() || a.quitting.Load() {
			return
		}
		var lv []float32
		if a.rec.Active() {
			a.metersStop() // the recording has its own meters
			lv = a.rec.Levels()
		} else {
			if a.meters.dirty.Swap(false) {
				a.metersStop()
			}
			a.meters.mu.Lock()
			if a.meters.mon == nil {
				rc := a.store.Get().Rec
				a.meters.mon = recorder.StartMonitor(rc.Tracks, rc.Duck)
			}
			lv = a.meters.mon.Levels()
			a.meters.mu.Unlock()
		}
		a.emit("rec_levels", lv)
	}
}

func (a *App) bindMeters(b func(string, any)) {
	b("gbRecMeters", func(on bool) {
		a.meters.on.Store(on)
		if on {
			go a.metersLoop()
		}
	})
	// one track's volume, 0..200 %: saved, and applied at once while recording
	b("gbRecVolume", func(idx, pct int) {
		pct = min(max(pct, 0), 200)
		a.store.Update(func(s *config.Settings) {
			if idx >= 0 && idx < len(s.Rec.Tracks) {
				v := pct
				s.Rec.Tracks[idx].Volume = &v
			}
		})
		g := float32(pct) / 100
		a.rec.SetGain(idx, g)
		if a.replay != nil {
			a.replay.rec.SetGain(idx, g)
		}
		a.meters.mu.Lock()
		if a.meters.mon != nil {
			a.meters.mon.SetGain(idx, g)
		}
		a.meters.mu.Unlock()
	})
}
