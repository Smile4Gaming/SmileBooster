//go:build windows

package ui

import (
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gamebooster/internal/proc"
)

// Keeping Smile Booster light while it sits next to the clock:
//   - a few seconds after the window is hidden, the page (WebView2) is put to
//     sleep: it stops running and gives back most of its memory;
//   - while hidden, events for the page are held back (only the newest of
//     each kind is kept) and handed over when the window opens again;
//   - the program trims its own memory after starting and after hiding.

const sleepAfter = 3 * time.Second

// Events that only matter while someone is looking: dropped when hidden.
var dropWhileHidden = map[string]bool{
	"reading": true, "rec_levels": true, "rec_preview": true,
	"line_tick": true, "net_speed_progress": true,
}

// Events where every one counts (lists): kept in order, up to a limit.
var keepAllWhileHidden = map[string]bool{
	"log": true, "toast": true, "lib_thumb": true, "upd_item": true,
	"file_check": true, "voice_take": true,
}

const heldMax = 400

type heldEvent struct {
	name string
	js   string
}

type lightState struct {
	mu       sync.Mutex
	held     []heldEvent
	hideGen  atomic.Uint64
	sleeping atomic.Bool
}

// hold keeps an event for later while the window is hidden.
func (l *lightState) hold(name, js string) {
	if dropWhileHidden[name] {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !keepAllWhileHidden[name] {
		for i, e := range l.held {
			if e.name == name {
				l.held = append(l.held[:i], l.held[i+1:]...)
				break
			}
		}
	}
	l.held = append(l.held, heldEvent{name, js})
	if len(l.held) > heldMax {
		l.held = l.held[len(l.held)-heldMax:]
	}
}

// take returns the held events, oldest first, and forgets them.
func (l *lightState) take() []heldEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.held
	l.held = nil
	return h
}

// scheduleSleep puts the page to sleep after a delay, unless the window was
// shown again in the meantime.
func (a *App) scheduleSleep(after time.Duration) {
	gen := a.light.hideGen.Add(1)
	go func() {
		time.Sleep(after)
		if a.visible.Load() || a.light.hideGen.Load() != gen || a.quitting.Load() {
			return
		}
		a.wv.Dispatch(func() {
			if a.visible.Load() || a.light.sleeping.Load() {
				return
			}
			a.wv.Sleep()
			a.light.sleeping.Store(true)
		})
		time.Sleep(2 * time.Second)
		if !a.visible.Load() {
			trimMemory()
		}
	}()
}

// wakeAndShow wakes the page, hands it what happened while it slept, then
// shows the window. Runs on the UI thread.
func (a *App) wakeAndFlush() {
	if a.light.sleeping.Swap(false) {
		a.wv.Wake()
	}
	for _, e := range a.light.take() {
		a.wv.Eval(e.js)
	}
}

// trimMemory gives memory the program no longer needs back to Windows.
func trimMemory() {
	debug.FreeOSMemory()
	proc.EmptyWorkingSet(proc.Self())
}

// ---------------------------------------------------------------- usage

// Usage is how much Smile Booster itself uses: the program and its page.
type Usage struct {
	AppMB  float64 `json:"app_mb"`
	PageMB float64 `json:"page_mb"`
	CPU    float64 `json:"cpu"` // percent of the whole processor
}

type usageSample struct {
	at  time.Time
	cpu int64
}

var lastUsage struct {
	sync.Mutex
	s usageSample
}

// measureUsage adds up the program and the WebView2 processes it started.
func measureUsage() Usage {
	snap := proc.List()
	self := proc.Self()
	var u Usage
	var cpu int64
	if s, ok := proc.GetUsage(self); ok {
		u.AppMB = float64(s.PrivateBytes) / (1 << 20)
		cpu += s.CPUTime
	}
	byPID := snap.ByPID()
	for _, pid := range snap.Descendants(self) {
		if p, ok := byPID[pid]; !ok || !strings.HasPrefix(p.Name, "msedgewebview2") {
			continue
		}
		if s, ok := proc.GetUsage(pid); ok {
			u.PageMB += float64(s.PrivateBytes) / (1 << 20)
			cpu += s.CPUTime
		}
	}
	now := time.Now()
	lastUsage.Lock()
	prev := lastUsage.s
	lastUsage.s = usageSample{now, cpu}
	lastUsage.Unlock()
	if !prev.at.IsZero() && cpu >= prev.cpu {
		wall := now.Sub(prev.at).Seconds()
		if wall > 0 {
			// CPU time is in 100 ns units, spread over every logical processor
			u.CPU = float64(cpu-prev.cpu) / 1e7 / wall / float64(numCPU()) * 100
		}
	}
	return u
}

func numCPU() int {
	if n := runtime.NumCPU(); n > 0 {
		return n
	}
	return 1
}
