package booster

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// FoundGame is a game installed on this PC (for the first-run guide: the
// user ticks the ones to add).
type FoundGame struct {
	Name string `json:"name"` // shown name, e.g. "Escape from Tarkov"
	Exe  string `json:"exe"`  // lowercase file name, e.g. escapefromtarkov.exe
	Path string `json:"path"` // full path of the exe
	From string `json:"from"` // Steam | Epic | GOG | Xbox | ... (where it was found)
}

var (
	vdfPath   = regexp.MustCompile(`"path"\s+"((?:[^"\\]|\\.)*)"`)
	acfString = func(key string) *regexp.Regexp {
		return regexp.MustCompile(`(?i)"` + key + `"\s+"((?:[^"\\]|\\.)*)"`)
	}
	acfName    = acfString("name")
	acfDir     = acfString("installdir")
	vdfUnquote = strings.NewReplacer(`\\`, `\`, `\"`, `"`)
)

// steamLibraries reads Steam's libraryfolders.vdf: every folder with games.
func steamLibraries(vdf string) []string {
	var out []string
	for _, m := range vdfPath.FindAllStringSubmatch(vdf, -1) {
		out = append(out, vdfUnquote.Replace(m[1]))
	}
	return out
}

// steamApp reads one appmanifest_*.acf: the game's name and its folder name.
func steamApp(acf string) (name, dir string) {
	if m := acfName.FindStringSubmatch(acf); m != nil {
		name = vdfUnquote.Replace(m[1])
	}
	if m := acfDir.FindStringSubmatch(acf); m != nil {
		dir = vdfUnquote.Replace(m[1])
	}
	return name, dir
}

// notGameApps are Steam/launcher entries that are tools, not games.
var notGameApps = []string{"redistributable", "steamworks", "dedicated server", "sdk", "proton", "steam linux runtime",
	"soundtrack", "wallpaper engine", "benchmark", "editor"}

func notAGame(name string) bool {
	n := strings.ToLower(name)
	for _, w := range notGameApps {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

// epicItem reads one Epic Games Launcher manifest (*.item).
func epicItem(data []byte) (name, exe string, ok bool) {
	var m struct {
		DisplayName      string
		InstallLocation  string
		LaunchExecutable string
		AppCategories    []string
	}
	if json.Unmarshal(data, &m) != nil || m.InstallLocation == "" || m.LaunchExecutable == "" {
		return "", "", false
	}
	game := len(m.AppCategories) == 0
	for _, c := range m.AppCategories {
		if c == "games" {
			game = true
		}
	}
	if !game {
		return "", "", false
	}
	return m.DisplayName, filepath.Join(m.InstallLocation, m.LaunchExecutable), true
}

// skipDirs are folders inside a game that hold installers and helpers.
var skipDirs = []string{"redist", "_commonredist", "directx", "vcredist", "dotnet", "support", "installer", "__installer",
	"easyanticheat", "battleye", "crashreport", "tools", "engine", "prereq", "launcher", "uninstall"}

// pickGameExe finds the game's own exe in its folder: an Unreal game's
// *-Win64-Shipping.exe if there is one, otherwise the biggest exe that looks
// like a game, a few levels deep, skipping installers and helpers.
func pickGameExe(dir string) string {
	type cand struct {
		path string
		size int64
		ship bool
	}
	var best *cand
	seen := 0
	var walk func(d string, depth int)
	walk = func(d string, depth int) {
		entries, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range entries {
			if seen++; seen > 4000 {
				return
			}
			name := e.Name()
			p := filepath.Join(d, name)
			if e.IsDir() {
				low := strings.ToLower(name)
				skip := false
				for _, s := range skipDirs {
					if low == s || strings.HasPrefix(low, s) {
						skip = true
						break
					}
				}
				if !skip && depth < 5 {
					walk(p, depth+1)
				}
				continue
			}
			if !LooksLikeGameExe(name) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			c := cand{p, info.Size(), strings.HasSuffix(strings.ToLower(name), "-win64-shipping.exe")}
			if best == nil || (c.ship && !best.ship) || (c.ship == best.ship && c.size > best.size) {
				cc := c
				best = &cc
			}
		}
	}
	walk(dir, 0)
	if best == nil || best.size < 1<<20 { // a tiny exe is a stub, not the game
		return ""
	}
	return best.path
}

// tidyFound removes doubles (same exe) and non-games, and sorts by name.
func tidyFound(list []FoundGame) []FoundGame {
	seen := map[string]bool{}
	out := make([]FoundGame, 0, len(list))
	for _, g := range list {
		g.Exe = strings.ToLower(filepath.Base(g.Path))
		if g.Path == "" || seen[g.Exe] || !LooksLikeGameExe(g.Exe) || notAGame(g.Name) {
			continue
		}
		if g.Name == "" {
			g.Name = strings.TrimSuffix(filepath.Base(g.Path), filepath.Ext(g.Path))
		}
		seen[g.Exe] = true
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}
