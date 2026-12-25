//go:build windows

package ui

import (
	"path/filepath"
	"strings"
	"time"

	"gamebooster/internal/booster"
	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/play"
	"gamebooster/internal/sensors"
)

// initPlay starts keeping play time and the frame-limit check per game.
func (a *App) initPlay() {
	a.play = play.Open(filepath.Join(a.dataDir, "play.json"))
	a.play.OnEnd = func(g play.Game, played time.Duration) {
		name := strings.TrimSuffix(g.Exe, ".exe")
		a.lib.mu.Lock()
		for _, f := range a.lib.found {
			if f.Exe == g.Exe && f.Name != "" {
				name = f.Name
				break
			}
		}
		a.lib.mu.Unlock()
		line := playLine(name, g, played)
		r := play.Report{Exe: g.Exe, Name: name, At: time.Now().Unix(), Secs: int64(played.Seconds())}
		if ownCheck(g) {
			r.Check = g.Check
		}
		if err := play.AddReport(a.reportsFile(), r); err != nil {
			config.Logf("%v", err)
		}
		config.Logf("%s", line)
		a.emit("play_end", map[string]any{"game": g, "minutes": int(played.Minutes()), "line": line})
		if a.store.Get().Notify {
			a.wv.Dispatch(func() { a.tray.Notify(i18n.T("تقرير اللعب 🎮"), line) })
		}
	}
}

// playSample feeds a sensor reading to the tracker with the games running now.
func (a *App) playSample(r sensors.Reading) {
	if a.play == nil {
		return
	}
	st := a.currentState()
	var running []string
	if st.Active {
		running = st.GameNames
	}
	var s *play.Sample
	if len(running) > 0 {
		s = &play.Sample{CPU: r.CPULoad, Core: r.CPUCoreMax, GPU: r.GPULoad, FPS: r.FPS, RAM: r.RAMPercent, CPUTemp: r.CPUTemp, GPUTemp: r.GPUTemp}
	}
	a.play.Update(time.Now(), running, s)
}

func (a *App) reportsFile() string { return filepath.Join(a.dataDir, "play-reports.json") }

// ownCheck: the check is this session's own, not one kept from before.
func ownCheck(g play.Game) bool {
	return g.Check != nil && g.Check.Label != "" && time.Since(time.Unix(g.Check.At, 0)) < time.Minute
}

func (a *App) bindPlay(b func(string, any)) {
	b("gbReports", func() []play.Report { return play.Reports(a.reportsFile()) })
	b("gbPlayList", func() map[string]any {
		if a.play == nil {
			return map[string]any{"games": []play.Game{}}
		}
		now := time.Now()
		live := map[string]play.Verdict{}
		for exe, v := range a.play.Live(now) {
			live[strings.ToLower(exe)] = v
		}
		list, store := a.play.List(now), booster.StoreTimes()
		a.lib.mu.Lock()
		found := append([]booster.FoundGame(nil), a.lib.found...)
		a.lib.mu.Unlock()
		for i := range list { // the same total as in the library
			for _, g := range found {
				if g.Exe == list[i].Exe && g.Exe != "" {
					if t, ok := store(g); ok {
						list[i].Total = t.Seconds
					}
					break
				}
			}
		}
		return map[string]any{"games": list, "live": live}
	})
}
