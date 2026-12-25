//go:build windows

package ui

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gamebooster/internal/booster"
	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

// The game library ("My game library") gathers every game on this PC, from
// every store, in one place and starts them the way their store does. The
// last look-over is kept in a file, so the page opens at once.

type libGame struct {
	ID       string `json:"id"` // the game's exe file name, lowercase (~2... when games share one)
	Name     string `json:"name"`
	From     string `json:"from"`
	Path     string `json:"path"`
	Exe      string `json:"exe,omitempty"`
	Cover    string `json:"cover,omitempty"` // addresses of its pictures on the page's server
	Hero     string `json:"hero,omitempty"`
	Logo     string `json:"logo,omitempty"`
	Icon     string `json:"icon,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
	Mine     bool   `json:"mine,omitempty"` // added by hand
	Total    int64  `json:"total"`          // seconds played
	Last     int64  `json:"last"`           // last played (unix seconds)
	Sessions int    `json:"sessions"`
	SiteName string `json:"site_name"`         // what it is looked up by on other sites
	Today    int64  `json:"today"`             // seconds played today, counted by this program
	TimeBy   string `json:"time_by,omitempty"` // the store the total comes from ("" = counted here)
	Steam    bool   `json:"steam,omitempty"`   // it has a page on Steam
}

type launcher struct {
	mu    sync.Mutex
	found []booster.FoundGame
	at    time.Time
	busy  bool
	files map[string]string // "lib/cover/<id>" -> picture on this PC
}

const libFresh = 10 * time.Minute

func (a *App) libCache() string { return filepath.Join(a.dataDir, "game-library.json") }

// libLoad reads the last look-over kept on disk.
func (a *App) libLoad() {
	var c struct {
		At    time.Time           `json:"at"`
		Games []booster.FoundGame `json:"games"`
	}
	if b, err := os.ReadFile(a.libCache()); err == nil && json.Unmarshal(b, &c) == nil {
		a.lib.mu.Lock()
		a.lib.found, a.lib.at = c.Games, c.At
		a.lib.mu.Unlock()
	}
}

// libID is a game's name in the library (older look-overs kept no ID).
func libID(g booster.FoundGame) string {
	if g.ID != "" {
		return g.ID
	}
	return g.Exe
}

// libScan looks the PC over for games (and adds the ones added by hand).
func (a *App) libScan() []booster.FoundGame {
	s := a.store.Get()
	found := booster.FindInstalledGames(s.GameFolders)
	have := map[string]bool{}
	for _, g := range found {
		have[strings.ToLower(filepath.Clean(g.Path))] = true
	}
	for _, p := range s.LibExtra {
		key := strings.ToLower(filepath.Clean(p))
		if have[key] || !fileExists(p) {
			continue
		}
		have[key] = true
		exe := strings.ToLower(filepath.Base(p))
		found = append(found, booster.FoundGame{ID: exe, Name: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), Exe: exe, Path: p, From: "mine"})
	}
	found = booster.AssignIDs(found)
	now := time.Now()
	a.lib.mu.Lock()
	a.lib.found, a.lib.at = found, now
	a.lib.mu.Unlock()
	if b, err := json.Marshal(map[string]any{"at": now, "games": found}); err == nil {
		_ = os.WriteFile(a.libCache(), b, 0o644)
	}
	return found
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// libList is what the page shows: every game with its pictures and play time.
func (a *App) libList() []libGame {
	a.lib.mu.Lock()
	found := append([]booster.FoundGame(nil), a.lib.found...)
	a.lib.mu.Unlock()
	s := a.store.Get()
	hidden, mine := map[string]bool{}, map[string]bool{}
	for _, h := range s.LibHidden {
		hidden[h] = true
	}
	for _, p := range s.LibExtra {
		mine[strings.ToLower(filepath.Base(p))] = true
	}
	played := map[string]libGame{}
	if a.play != nil {
		for _, g := range a.play.List(time.Now()) {
			played[g.Exe] = libGame{Total: g.Total, Last: g.Last, Sessions: g.Sessions, Today: g.Today}
		}
	}
	store := booster.StoreTimes()
	base := ""
	if a.page != nil {
		base = a.page.Base()
	}
	files := map[string]string{}
	out := make([]libGame, 0, len(found))
	for _, g := range found {
		id := libID(g)
		lg := libGame{ID: id, SiteName: booster.SiteName(g, s.LibNames[id]), Exe: g.Exe, Name: g.Name, From: g.From, Path: g.Path, Hidden: hidden[id], Mine: g.From == "mine" && mine[g.Exe], Steam: booster.SteamID(g.Launch) != ""}
		if p, ok := played[g.Exe]; ok && g.Exe != "" {
			lg.Total, lg.Last, lg.Sessions, lg.Today = p.Total, p.Last, p.Sessions, p.Today
		}
		if t, ok := store(g); ok { // the store's count is the whole one: never added to ours
			lg.Total, lg.Last, lg.TimeBy = t.Seconds, max(lg.Last, t.Last), g.From
		}
		if base != "" {
			addr := func(kind, file string) string {
				if file == "" || !fileExists(file) {
					return ""
				}
				files["lib/"+kind+"/"+id] = file
				return base + "lib/" + kind + "/" + url.PathEscape(id)
			}
			lg.Cover, lg.Hero, lg.Logo = addr("cover", g.Cover), addr("hero", g.Hero), addr("logo", g.Logo)
			if g.Exe != "" {
				lg.Icon = base + "lib/icon/" + url.PathEscape(id)
				files["lib/icon/"+id] = g.Path // made into a picture when asked for
			}
		}
		out = append(out, lg)
	}
	a.lib.mu.Lock()
	a.lib.files = files
	a.lib.mu.Unlock()
	return out
}

// libFile finds the picture behind a page address; a game's icon is taken
// out of its exe the first time and kept as a PNG.
func (a *App) libFile(name string) string {
	a.lib.mu.Lock()
	p := a.lib.files[name]
	a.lib.mu.Unlock()
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(name, "lib/icon/") {
		return p
	}
	id := strings.TrimPrefix(name, "lib/icon/")
	dir := filepath.Join(a.dataDir, "icons")
	png := filepath.Join(dir, strings.NewReplacer(`\`, "_", "/", "_", ":", "_").Replace(id)+".png")
	if st, err := os.Stat(png); err == nil && st.Size() > 0 {
		return png
	}
	b, err := winsys.IconPNG(p, 256)
	if err != nil {
		return ""
	}
	_ = os.MkdirAll(dir, 0o755)
	if os.WriteFile(png, b, 0o644) != nil {
		return ""
	}
	return png
}

// libRefresh looks the PC over again in the background and sends the page
// the new list (only one look-over at a time).
func (a *App) libRefresh() {
	a.lib.mu.Lock()
	if a.lib.busy {
		a.lib.mu.Unlock()
		return
	}
	a.lib.busy = true
	a.lib.mu.Unlock()
	go func() {
		defer func() { a.lib.mu.Lock(); a.lib.busy = false; a.lib.mu.Unlock() }()
		a.addFound(a.libScan())
		a.emit("lib_games", a.libList())
	}()
}

func (a *App) libFind(id string) (booster.FoundGame, bool) {
	a.lib.mu.Lock()
	defer a.lib.mu.Unlock()
	for _, g := range a.lib.found {
		if libID(g) == id {
			return g, true
		}
	}
	return booster.FoundGame{}, false
}

func (a *App) bindLauncher(b func(string, any)) {
	b("gbLibGames", func() []libGame {
		a.lib.mu.Lock()
		stale := time.Since(a.lib.at) > libFresh
		a.lib.mu.Unlock()
		if stale {
			a.libRefresh()
		}
		return a.libList()
	})
	b("gbLibRescan", func() { a.libRefresh() })
	b("gbLibPlay", func(id string) bool {
		g, ok := a.libFind(id)
		if !ok {
			return false
		}
		cmd := g.Launch
		if cmd == "" {
			cmd = `"` + g.Path + `"`
		}
		prog, args := booster.SplitLaunch(cmd)
		var r uintptr
		// games start with the user's normal rights, not as administrator like
		// this program (one that needs more asks for it by itself)
		if winsys.IsAdmin() {
			if prog == "" {
				winsys.OpenURL(args)
				config.Logf(i18n.T("تشغيل من مكتبة الألعاب: %s"), g.Name)
				return true
			}
			if winsys.StartLineAsUser(prog, strings.TrimSpace(`"`+prog+`" `+args), filepath.Dir(prog)) == nil {
				config.Logf(i18n.T("تشغيل من مكتبة الألعاب: %s"), g.Name)
				return true
			}
		}
		if prog == "" {
			r, _, _ = w32.ShellExecuteW.Call(0, w32.StrPtr("open"), w32.StrPtr(args), 0, 0, w32.SW_SHOWNORMAL)
		} else {
			var ap uintptr
			if args != "" {
				ap = w32.StrPtr(args)
			}
			r, _, _ = w32.ShellExecuteW.Call(0, w32.StrPtr("open"), w32.StrPtr(prog), ap, w32.StrPtr(filepath.Dir(prog)), w32.SW_SHOWNORMAL)
		}
		if r <= 32 {
			config.Logf(i18n.T("ما قدرنا نشغّل اللعبة: %s"), g.Name)
			return false
		}
		config.Logf(i18n.T("تشغيل من مكتبة الألعاب: %s"), g.Name)
		return true
	})
	b("gbLibHide", func(id string, hide bool) []libGame {
		a.store.Update(func(s *config.Settings) {
			list := s.LibHidden[:0]
			for _, h := range s.LibHidden {
				if h != id {
					list = append(list, h)
				}
			}
			if hide {
				list = append(list, id)
			}
			s.LibHidden = list
		})
		return a.libList()
	})
	b("gbLibAdd", func() []libGame {
		p, ok := winsys.PickOpenFile(i18n.T("اختار ملف تشغيل اللعبة"), i18n.T("ملف تشغيل (exe)"), "*.exe")
		if !ok || !strings.EqualFold(filepath.Ext(p), ".exe") {
			return nil
		}
		exe := strings.ToLower(filepath.Base(p))
		a.store.Update(func(s *config.Settings) {
			for _, e := range s.LibExtra {
				if strings.EqualFold(e, p) {
					return
				}
			}
			s.LibExtra = append(s.LibExtra, p)
		})
		a.store.SetName("games", exe, true) // game mode comes on with it too
		a.markSeen([]booster.FoundGame{{Exe: exe}})
		a.lib.mu.Lock()
		if _, ok := func() (int, bool) {
			for i, g := range a.lib.found {
				if strings.EqualFold(filepath.Clean(g.Path), filepath.Clean(p)) {
					return i, true
				}
			}
			return 0, false
		}(); !ok {
			a.lib.found = booster.AssignIDs(append(a.lib.found, booster.FoundGame{ID: exe, Name: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), Exe: exe, Path: p, From: "mine"}))
		}
		a.lib.mu.Unlock()
		a.emit("settings", a.store.Get())
		return a.libList()
	})
	b("gbLibRemove", func(id string) []libGame { // a game added by hand
		a.store.Update(func(s *config.Settings) {
			list := s.LibExtra[:0]
			for _, e := range s.LibExtra {
				if strings.ToLower(filepath.Base(e)) != id {
					list = append(list, e)
				}
			}
			s.LibExtra = list
		})
		a.lib.mu.Lock()
		list := a.lib.found[:0]
		for _, g := range a.lib.found {
			if !(libID(g) == id && g.From == "mine") {
				list = append(list, g)
			}
		}
		a.lib.found = list
		a.lib.mu.Unlock()
		return a.libList()
	})
	// what other sites say about a game, in the user's own browser: "steam" (the
	// players' reviews), "metacritic" (the critics') or "hltb" (how long it takes)
	b("gbLibSite", func(id, site string) bool {
		g, ok := a.libFind(id)
		if !ok {
			return false
		}
		name := booster.SiteName(g, a.store.Get().LibNames[id])
		u := booster.SiteFor(g, site, name)
		if pages := booster.CriticsPages(name); site == "metacritic" && pages != nil {
			go func() { // its own page; the search only when the site says there is none
				for _, page := range pages {
					if !booster.PageMissing(&http.Client{Timeout: 4 * time.Second}, page) {
						u = page
						break
					}
				}
				winsys.OpenURL(u)
			}()
			return true
		}
		if u == "" {
			return false
		}
		winsys.OpenURL(u)
		return true
	})
	b("gbLogLine", func(line string) { // an error the page showed, for the Log page
		if r := []rune(line); len(r) > 400 {
			line = string(r[:400])
		}
		config.Logf("%s", strings.ReplaceAll(line, "\n", " "))
	})
	b("gbPageUse", func(use map[string]int) {
		if len(use) > 60 {
			return
		}
		a.store.Update(func(s *config.Settings) { s.PageUse = use })
	})
	// the game's right name, for looking it up on other sites ("" = as its store has it)
	b("gbLibName", func(id, name string) []libGame {
		if _, ok := a.libFind(id); !ok {
			return nil
		}
		name = strings.Join(strings.Fields(name), " ")
		if r := []rune(name); len(r) > 120 {
			name = string(r[:120])
		}
		a.store.Update(func(s *config.Settings) {
			m := map[string]string{}
			for k, v := range s.LibNames {
				m[k] = v
			}
			if delete(m, id); name != "" {
				m[id] = name
			}
			s.LibNames = m
		})
		return a.libList()
	})
	// the hours of a game whose store keeps no count here, as the user knows them
	b("gbLibHours", func(id string, hours float64) []libGame {
		g, ok := a.libFind(id)
		if !ok || a.play == nil || g.Exe == "" || !(hours >= 0 && hours <= 100000) {
			return nil
		}
		a.play.SetTotal(g.Exe, int64(hours*3600))
		return a.libList()
	})
	b("gbLibFolder", func(id string) {
		if g, ok := a.libFind(id); ok {
			w32.ShellExecuteW.Call(0, w32.StrPtr("open"), w32.StrPtr("explorer.exe"), w32.StrPtr(`/select,"`+g.Path+`"`), 0, w32.SW_SHOWNORMAL)
		}
	})
	// the folders the user keeps games in ("My game folders")
	b("gbLibFolders", func() []string { return a.store.Get().GameFolders })
	b("gbLibFolderAdd", func() []string {
		p, ok := winsys.PickFolder(i18n.T("اختار المجلد اللي فيه ألعابك"), "")
		if !ok || p == "" {
			return nil
		}
		p = filepath.Clean(p)
		a.store.Update(func(s *config.Settings) {
			for _, d := range s.GameFolders {
				if strings.EqualFold(d, p) {
					return
				}
			}
			s.GameFolders = append(s.GameFolders, p)
		})
		config.Logf(i18n.T("انضاف مجلد ألعاب: %s"), p)
		a.libRefresh()
		return a.store.Get().GameFolders
	})
	b("gbLibFolderRemove", func(p string) []string {
		a.store.Update(func(s *config.Settings) {
			list := s.GameFolders[:0]
			for _, d := range s.GameFolders {
				if !strings.EqualFold(d, p) {
					list = append(list, d)
				}
			}
			s.GameFolders = list
		})
		a.libRefresh()
		return a.store.Get().GameFolders
	})
}
