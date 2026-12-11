//go:build windows

package ui

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"gamebooster/internal/config"
	"gamebooster/internal/gameset"
	"gamebooster/internal/i18n"
	"gamebooster/internal/pctools"
)

// readyItem is one check on the game-readiness page.
type readyItem struct {
	ID      string         `json:"id"`
	State   string         `json:"state"` // ok | fix | na (not on this PC) | wait (still being checked)
	Weight  int            `json:"weight"`
	Admin   bool           `json:"admin,omitempty"`
	Restart bool           `json:"restart,omitempty"`
	Changed bool           `json:"changed,omitempty"` // this program changed it: it can be put back
	Info    map[string]any `json:"info,omitempty"`
}

// readyWeights: how much each check counts towards the score (100 in all).
var readyWeights = map[string]int{
	"gamemode": 8, "hags": 6, "dvr": 10, "mouse": 5, "windowed": 5,
	"power": 10, "auto": 8, "games": 6, "pause": 6,
	"driver": 12, "xmp": 14, "disk": 6, "temp": 4,
}

// readyHealth keeps the last PC health report (RAM speed profile), which
// takes a few seconds to read.
var readyHealth struct {
	mu   sync.Mutex
	r    *pctools.HealthReport
	at   time.Time
	busy atomic.Bool
}

func (a *App) initReady() {
	gameset.SetBackup(filepath.Join(a.dataDir, "gameset-backup.json"))
}

// readyItems makes the list; slow checks start in the background and the page
// is sent the list again when they are done.
func (a *App) readyItems() []readyItem {
	s := a.store.Get()
	var out []readyItem
	add := func(id, state string, info map[string]any) {
		out = append(out, readyItem{ID: id, State: state, Weight: readyWeights[id], Info: info})
	}
	for _, it := range gameset.Check() {
		out = append(out, readyItem{ID: it.ID, State: it.State, Weight: readyWeights[it.ID], Admin: it.Admin, Restart: it.Restart, Changed: it.Changed})
	}
	okIf := func(b bool) string {
		if b {
			return "ok"
		}
		return "fix"
	}
	add("power", okIf(s.PowerPlanSwitch), nil)
	add("auto", okIf(s.AutoBoost), nil)
	add("games", okIf(len(s.Games) > 0), map[string]any{"n": len(s.Games)})
	add("pause", okIf(len(s.SuspendList) > 0), map[string]any{"n": len(s.SuspendList)})

	// the graphics driver (NVIDIA, AMD or Intel)
	nv := a.nvInfo()
	switch {
	case nv["checking"] == true:
		add("driver", "wait", nil)
	case nv["installed"] == "" || nv["installed"] == nil:
		a.nv.mu.Lock()
		never := a.nv.checked.IsZero()
		a.nv.mu.Unlock()
		if never && !s.NvCheckOff {
			go a.checkNvDriver(false)
			add("driver", "wait", nil)
		} else {
			add("driver", "na", nil)
		}
	default:
		bad := nv["newer"] == true || nv["old"] == true
		add("driver", okIf(!bad), map[string]any{"vendor": nv["vendor"], "installed": nv["installed"], "latest": nv["latest"], "age_days": nv["age_days"]})
	}

	// RAM at its full speed (XMP / EXPO)
	readyHealth.mu.Lock()
	h, at := readyHealth.r, readyHealth.at
	readyHealth.mu.Unlock()
	switch {
	case h == nil || time.Since(at) > 30*time.Minute:
		if readyHealth.busy.CompareAndSwap(false, true) {
			go func() {
				defer readyHealth.busy.Store(false)
				r, err := pctools.Health()
				readyHealth.mu.Lock()
				if err == nil {
					readyHealth.r = &r
				}
				readyHealth.at = time.Now()
				readyHealth.mu.Unlock()
				a.emit("ready", a.readyInfo())
			}()
		}
		if h == nil {
			add("xmp", "wait", nil)
			break
		}
		fallthrough
	default:
		switch h.RAM.Profile {
		case "on":
			add("xmp", "ok", map[string]any{"speed": h.RAM.Speed, "kind": h.RAM.Kind})
		case "off":
			add("xmp", "fix", map[string]any{"speed": h.RAM.Speed, "kind": h.RAM.Kind})
		default:
			add("xmp", "na", nil)
		}
	}

	// room on the Windows drive
	free, total := systemDriveSpace()
	if total == 0 {
		add("disk", "na", nil)
	} else {
		gb := func(b uint64) float64 { return math.Round(float64(b)/(1<<30)*10) / 10 }
		add("disk", okIf(float64(free) >= 0.15*float64(total) || free >= 50<<30), map[string]any{"free": gb(free), "total": gb(total)})
	}

	// the processor's temperature at rest (seen since the program started)
	t := a.temps.Snapshot()
	if idle := t["cpuIdle"]; idle > 0 {
		add("temp", okIf(idle < 70), map[string]any{"c": math.Round(idle)})
	} else {
		add("temp", "na", nil)
	}
	return out
}

func systemDriveSpace() (free, total uint64) {
	root := os.Getenv("SystemDrive")
	if root == "" {
		root = "C:"
	}
	p, err := windows.UTF16PtrFromString(root + `\`)
	if err != nil {
		return 0, 0
	}
	var avail, all, allFree uint64
	if windows.GetDiskFreeSpaceEx(p, &avail, &all, &allFree) != nil {
		return 0, 0
	}
	return avail, all
}

// readyScore: the share of the known checks that are fine, out of 100.
func readyScore(items []readyItem) int {
	got, of := 0, 0
	for _, it := range items {
		switch it.State {
		case "ok":
			got += it.Weight
			of += it.Weight
		case "fix":
			of += it.Weight
		}
	}
	if of == 0 {
		return 0
	}
	return int(math.Round(float64(got) * 100 / float64(of)))
}

func (a *App) readyInfo() map[string]any {
	items := a.readyItems()
	return map[string]any{"items": items, "score": readyScore(items), "admin": a.admin}
}

func (a *App) bindReady(b func(string, any)) {
	b("gbReady", func() {
		go func() { a.emit("ready", a.readyInfo()) }()
	})
	// gbReadyFix changes one Windows setting; the answer says what happened.
	b("gbReadyFix", func(id string) {
		go func() {
			err := gameset.Fix(id)
			res := map[string]any{"id": id, "ok": err == nil}
			if errors.Is(err, gameset.ErrAdmin) {
				res["admin"] = true
			} else if err != nil {
				res["error"] = err.Error()
			}
			if err == nil {
				config.Logf(i18n.T("جاهزية اللعب: صلّحنا «%s» (تقدر ترجعه)"), id)
			}
			a.emit("ready_done", res)
			a.emit("ready", a.readyInfo())
		}()
	})
	b("gbReadyUndo", func(id string) {
		go func() {
			err := gameset.Undo(id)
			res := map[string]any{"id": id, "ok": err == nil, "undo": true}
			if errors.Is(err, gameset.ErrAdmin) {
				res["admin"] = true
			} else if err != nil {
				res["error"] = err.Error()
			}
			if err == nil {
				config.Logf(i18n.T("جاهزية اللعب: رجّعنا «%s» مثل ما كان"), id)
			}
			a.emit("ready_done", res)
			a.emit("ready", a.readyInfo())
		}()
	})
}
