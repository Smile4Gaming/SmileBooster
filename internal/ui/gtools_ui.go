//go:build windows

package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"gamebooster/internal/booster"
	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/pctools"
	"gamebooster/internal/play"
	"gamebooster/internal/saves"
	"gamebooster/internal/winsys"
)

// The game tools page: what each game takes, and copies of its saves.

type gtSize struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	From  string `json:"from"`
	Icon  string `json:"icon"`
	Drive string `json:"drive"`
	Size  int64  `json:"size"` // -1 = being counted, 0 = not known
	Last  int64  `json:"last"`
	Sure  bool   `json:"sure"` // the store keeps play times: no time means never played
	Steam bool   `json:"steam"`
}

type gtDrive struct {
	Drive string `json:"drive"`
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
}

var gt struct {
	busy, saveBusy atomic.Bool
	mu             sync.Mutex
	sizes          map[string]int64 // counted folders, by path
}

func (a *App) gtSizes() {
	if !gt.busy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer gt.busy.Store(false)
		gt.mu.Lock()
		if gt.sizes == nil {
			gt.sizes = map[string]int64{}
		}
		gt.mu.Unlock()
		list, dirs := []gtSize{}, []string{}
		seen := map[string]bool{}
		for _, lg := range a.libList() {
			g, ok := a.libFind(lg.ID)
			if !ok {
				continue
			}
			dir := booster.GameDir(g)
			key := strings.ToLower(dir)
			if dir == "" || seen[key] {
				continue
			}
			seen[key] = true
			r := gtSize{ID: lg.ID, Name: lg.Name, From: lg.From, Icon: lg.Icon, Drive: strings.ToUpper(filepath.VolumeName(dir)), Last: lg.Last,
				Sure: lg.Steam, Steam: lg.Steam, Size: booster.SteamSize(g)}
			if r.Size == 0 {
				r.Size = -1
				gt.mu.Lock()
				if n, ok := gt.sizes[dir]; ok {
					r.Size = n
				}
				gt.mu.Unlock()
			}
			list, dirs = append(list, r), append(dirs, dir)
		}
		send := func() { a.emit("gt_sizes", map[string]any{"games": list, "drives": gtDrives(list)}) }
		send()
		for i := range list {
			if list[i].Size >= 0 {
				continue
			}
			end := time.Now().Add(time.Minute)
			list[i].Size = booster.DirSize(dirs[i], func() bool { return time.Now().After(end) })
			gt.mu.Lock()
			gt.sizes[dirs[i]] = list[i].Size
			gt.mu.Unlock()
			send()
		}
	}()
}

func gtDrives(list []gtSize) []gtDrive {
	out, seen := []gtDrive{}, map[string]bool{}
	for _, g := range list {
		if g.Drive == "" || seen[g.Drive] {
			continue
		}
		seen[g.Drive] = true
		p, err := windows.UTF16PtrFromString(g.Drive + `\`)
		var avail, all, free uint64
		if err == nil && windows.GetDiskFreeSpaceEx(p, &avail, &all, &free) == nil {
			out = append(out, gtDrive{g.Drive, avail, all})
		}
	}
	return out
}

// ---- saves

type gtSave struct {
	ID     string        `json:"id"`
	Name   string        `json:"name"`
	Icon   string        `json:"icon"`
	Places []saves.Place `json:"places"`
	Copies []saves.Copy  `json:"copies"`
}

func knownDir(id *windows.KNOWNFOLDERID) string {
	p, err := windows.KnownFolderPath(id, 0)
	if err != nil {
		return ""
	}
	return p
}

func savesFolder() string {
	return filepath.Join(knownDir(windows.FOLDERID_Documents), "Smile Booster Saves")
}

func (a *App) savePlaces(g booster.FoundGame) []saves.Place {
	r := saves.Roots{Docs: knownDir(windows.FOLDERID_Documents), Saved: knownDir(windows.FOLDERID_SavedGames), Local: knownDir(windows.FOLDERID_LocalAppData),
		LocalLow: knownDir(windows.FOLDERID_LocalAppDataLow), Roaming: knownDir(windows.FOLDERID_RoamingAppData), SteamUser: booster.SteamUserDir()}
	return saves.Find(saves.Game{Exe: filepath.Base(g.Path), Name: g.Name, Dir: booster.GameDir(g), SteamID: booster.SteamID(g.Launch)}, r)
}

func (a *App) savesList() {
	if !gt.saveBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer gt.saveBusy.Store(false)
		out := []gtSave{}
		for _, lg := range a.libList() {
			g, ok := a.libFind(lg.ID)
			if !ok || lg.Hidden {
				continue
			}
			s := gtSave{ID: lg.ID, Name: lg.Name, Icon: lg.Icon, Places: a.savePlaces(g), Copies: saves.List(savesFolder(), lg.ID)}
			if len(s.Places) > 0 || len(s.Copies) > 0 {
				out = append(out, s)
			}
		}
		a.emit("gt_saves", map[string]any{"games": out, "folder": savesFolder()})
	}()
}

func (a *App) saveDone(id, act string, err error) {
	d := map[string]any{"id": id, "act": act, "ok": err == nil}
	if errors.Is(err, saves.ErrNone) {
		d["none"] = true
	} else if err != nil {
		config.Logf("%s %v", i18n.T("نسخ التخزينات:"), err)
		d["error"] = err.Error()
	}
	a.emit("gt_save_done", d)
	a.savesList()
}

func (a *App) bindGameTools(b func(string, any)) {
	b("gbGtSizes", func() { a.gtSizes() })
	// gbGtUninstall opens the store's or Windows' own page: it asks, and it removes
	b("gbGtUninstall", func(id string) bool {
		g, ok := a.libFind(id)
		if !ok {
			return false
		}
		if n := booster.SteamID(g.Launch); n != "" {
			winsys.OpenURL("steam://uninstall/" + n)
		} else {
			winsys.OpenURL("ms-settings:appsfeatures")
		}
		return true
	})
	b("gbSaves", func() { a.savesList() })
	b("gbSavesOpen", func() {
		_ = os.MkdirAll(savesFolder(), 0o755)
		winsys.OpenURL(savesFolder())
	})
	b("gbSavesCopy", func(id string) {
		go func() {
			g, ok := a.libFind(id)
			if !ok {
				a.saveDone(id, "copy", saves.ErrNone)
				return
			}
			var dirs []string
			for _, p := range a.savePlaces(g) {
				dirs = append(dirs, p.Path)
			}
			_, err := saves.Backup(savesFolder(), id, g.Name, dirs, "user", time.Now())
			if err == nil {
				config.Logf(i18n.T("انحفظت نسخة من تخزينات %s"), g.Name)
			}
			a.saveDone(id, "copy", err)
		}()
	})
	b("gbSavesBack", func(id, file string) {
		go func() {
			g, ok := a.libFind(id)
			if ok {
				for _, n := range a.currentState().GameNames {
					if strings.EqualFold(n, filepath.Base(g.Path)) { // the game would write over them, or read half of them
						a.emit("gt_save_done", map[string]any{"id": id, "act": "back", "running": true})
						return
					}
				}
			}
			err := saves.Restore(savesFolder(), id, file, time.Now())
			if err == nil {
				config.Logf(i18n.T("رجعت نسخة تخزينات %s (%s)"), id, file)
			}
			a.saveDone(id, "back", err)
		}()
	})
	b("gbAdvice", func() {
		go func() {
			pc := play.PC{RAMGB: winsys.Memory().TotalMB / 1024, XMP: "unknown"}
			readyHealth.mu.Lock()
			h := readyHealth.r
			readyHealth.mu.Unlock()
			if h == nil {
				if r, err := pctools.Health(); err == nil {
					h = &r
				}
			}
			if h != nil {
				pc.XMP = h.RAM.Profile
			}
			if free, total := systemDriveSpace(); total > 0 {
				pc.FreePct = float64(free) / float64(total) * 100
			}
			var games []play.Game
			if a.play != nil {
				games = a.play.List(time.Now())
			}
			a.emit("advice", play.Advise(games, pc))
		}()
	})
}

// playLine is the one line shown when a game ends.
func playLine(name string, g play.Game, played time.Duration) string {
	m := int(played.Minutes())
	s := fmt.Sprintf(i18n.T("لعبت %s: %d دقيقة"), name, m)
	if m >= 60 {
		s = fmt.Sprintf(i18n.T("لعبت %s: %d ساعة و %d دقيقة"), name, m/60, m%60)
	}
	if c := g.Check; c != nil && time.Since(time.Unix(c.At, 0)) < time.Minute { // this session's own check, not an old one
		if c.FPS > 0 {
			s += fmt.Sprintf(i18n.T(" · متوسط %.0f فريم"), c.FPS)
		}
		if c.CPUMax > 0 && c.GPUMax > 0 {
			s += fmt.Sprintf(i18n.T(" · أعلى حرارة: المعالج %.0f° والكرت %.0f°"), c.CPUMax, c.GPUMax)
		}
	}
	return s
}
