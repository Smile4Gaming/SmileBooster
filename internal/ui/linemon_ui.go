//go:build windows

package ui

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/pctools"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

// the line watch: pings the router and the internet side by side, once a
// second, to show where drops and lag come from.
var lineMon struct {
	on   atomic.Bool
	stop chan struct{}
	mu   sync.Mutex
}

func (a *App) lineWatch(minutes int) {
	defer lineMon.on.Store(false)
	gw := pctools.Gateway()
	p := pctools.NewPinger()
	if p == nil {
		a.emit("line_done", map[string]any{"error": "icmp"})
		return
	}
	defer p.Close()
	inet := net.IPv4(1, 1, 1, 1)
	var rr, ii []float64
	end := time.Now().Add(time.Duration(minutes) * time.Minute)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for time.Now().Before(end) {
		var r, i float64 = -2, -1
		var wg sync.WaitGroup
		wg.Add(1)
		go func() { defer wg.Done(); i = p.Ping(inet, 900) }()
		if gw != nil {
			r = p.Ping(gw, 900)
		}
		wg.Wait()
		if r != -2 {
			rr = append(rr, r)
		}
		ii = append(ii, i)
		a.emit("line_tick", map[string]any{"router": r, "internet": i, "left": int(time.Until(end).Seconds())})
		select {
		case <-lineMon.stop:
			end = time.Now()
		case <-tick.C:
		}
	}
	rs, is := pctools.Stats(rr), pctools.Stats(ii)
	v := pctools.LineVerdict(rs, is)
	if gw == nil {
		v = "nogw"
	}
	config.Logf(i18n.T("مراقبة الخط: الراوتر فقد %.1f%%، الإنترنت فقد %.1f%% (%s)"), rs.Loss, is.Loss, v)
	gws := ""
	if gw != nil {
		gws = gw.String()
	}
	a.emit("line_done", map[string]any{"router": rs, "internet": is, "verdict": v, "gateway": gws})
}

var healthBusy atomic.Bool

func (a *App) bindLineMon(b func(string, any)) {
	b("gbLogExport", func(text string) bool {
		path := filepath.Join(winsys.DesktopDir(), fmt.Sprintf("SmileBooster log %s.txt", time.Now().Format("2006-01-02 15-04")))
		if os.WriteFile(path, append([]byte("\xef\xbb\xbf"), []byte(text)...), 0o644) != nil {
			return false
		}
		w32.ShellExecuteW.Call(0, w32.StrPtr("open"), w32.StrPtr("explorer.exe"), w32.StrPtr(`/select,"`+path+`"`), 0, w32.SW_SHOWNORMAL)
		return true
	})
	b("gbHealth", func() {
		if !healthBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer healthBusy.Store(false)
			r, err := pctools.Health()
			out := map[string]any{"report": r, "temps": a.temps.Snapshot(), "warn": map[string]float64{
				"cpu": a.store.Get().TempWarnCPU, "gpu": a.store.Get().TempWarnGPU}}
			if err != nil {
				out["error"] = err.Error()
			}
			a.emit("health", out)
		}()
	})
	b("gbLineWatch", func(on bool, minutes int) {
		if !on {
			a.lineWatchStop()
			return
		}
		if !lineMon.on.CompareAndSwap(false, true) {
			return
		}
		lineMon.mu.Lock()
		lineMon.stop = make(chan struct{})
		lineMon.mu.Unlock()
		go a.lineWatch(min(max(minutes, 1), 30))
	})
}

// lineWatchStop ends a running line watch (its result is still shown).
func (a *App) lineWatchStop() {
	lineMon.mu.Lock()
	if lineMon.stop != nil && lineMon.on.Load() {
		close(lineMon.stop)
		lineMon.stop = nil
	}
	lineMon.mu.Unlock()
}
