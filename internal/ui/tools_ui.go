//go:build windows

package ui

import (
	"gamebooster/internal/pctools"
	"gamebooster/internal/winsys"
)

// bindTools connects the PCGuard (protection) and PC Optimizer pages.
// Long jobs run in the background and report through events.
func (a *App) bindTools(b func(name string, fn any)) {
	busy := func() bool { return !a.toolBusy.CompareAndSwap(false, true) }
	done := func() { a.toolBusy.Store(false) }

	// ---- protection (PCGuard)
	b("gbGuardLoad", func() map[string]any {
		return map[string]any{"info": pctools.GuardLoad(), "busy": a.toolBusy.Load()}
	})
	b("gbGuardReport", func(name string) any {
		if r, ok := pctools.GuardReportByName(name); ok {
			return r
		}
		return nil
	})
	b("gbGuardCompare", func(older, newer string) any {
		if d, ok := pctools.GuardCompare(older, newer); ok {
			return d
		}
		return nil
	})
	b("gbGuardIgnore", func(scan, key, title, item string, on bool) map[string]any {
		list, err := pctools.GuardIgnore(key, title, item, on)
		out := map[string]any{"ignore": list, "ok": err == nil}
		if r, ok := pctools.GuardReportByName(scan); ok {
			out["report"] = r
		}
		return out
	})
	b("gbGuardScan", func(withDefender bool) {
		if busy() {
			return
		}
		go func() {
			defer done()
			r := pctools.GuardScan(withDefender, func(pct int, text string) {
				a.emit("guard_progress", map[string]any{"pct": pct, "text": text})
			})
			a.emit("guard_done", r)
		}()
	})
	b("gbGuardFix", func(scan string, ids []string, closeBrowsers bool) {
		if busy() {
			return
		}
		go func() {
			defer done()
			a.emit("guard_fixed", pctools.GuardFix(scan, ids, closeBrowsers))
		}()
	})
	b("gbGuardRestore", func(run string) {
		if busy() {
			return
		}
		go func() {
			defer done()
			r := pctools.GuardRestore(run)
			a.emit("guard_restored", map[string]any{"result": r, "info": pctools.GuardLoad()})
		}()
	})

	// ---- PC optimizer
	b("gbOptLoad", func() map[string]any {
		return map[string]any{"info": pctools.OptLoad(), "busy": a.toolBusy.Load()}
	})
	b("gbOptScan", func() {
		if busy() {
			return
		}
		go func() {
			defer done()
			a.emit("opt_scan", pctools.OptScanRun())
		}()
	})
	b("gbOptApply", func(keys []string) {
		if busy() {
			return
		}
		go func() {
			defer done()
			a.emit("opt_applied", pctools.OptApply(keys))
		}()
	})
	b("gbOptUndo", func() {
		if busy() {
			return
		}
		go func() {
			defer done()
			a.emit("opt_undone", pctools.OptUndo())
		}()
	})
	b("gbOptPerf", func() {
		if busy() {
			return
		}
		go func() {
			defer done()
			checks, at := pctools.OptPerf()
			a.emit("opt_perf", map[string]any{"checks": checks, "at": at})
		}()
	})
	b("gbOptBios", func() bool { return pctools.RestartToBIOS() == nil })
	b("gbOpenSettings", func(page string) {
		switch page { // only known Settings pages
		case "display-advanced", "gaming-gamemode", "display":
			winsys.OpenURL("ms-settings:" + page)
		}
	})
}
