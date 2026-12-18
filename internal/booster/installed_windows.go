//go:build windows

package booster

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// FindInstalledGames looks for installed games: Steam and Epic libraries,
// GOG, Xbox, and programs installed in the usual game folders (Riot,
// Battlestate, Ubisoft, EA, Rockstar...). It only reads.
func FindInstalledGames() []FoundGame {
	var out []FoundGame
	out = append(out, steamGames()...)
	out = append(out, epicGames()...)
	out = append(out, gogGames()...)
	out = append(out, xboxGames()...)
	out = append(out, ubisoftGames()...)
	out = append(out, uninstallGames()...)
	return tidyFound(out)
}

func regString(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(name)
	return v
}

func steamGames() []FoundGame {
	root := filepath.FromSlash(regString(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"))
	if root == "" {
		root = regString(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath")
	}
	if root == "" {
		return nil
	}
	libs := []string{root}
	if b, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf")); err == nil {
		libs = append(libs, steamLibraries(string(b))...)
	}
	var out []FoundGame
	done := map[string]bool{}
	for _, lib := range libs {
		key := strings.ToLower(filepath.Clean(lib))
		if done[key] {
			continue
		}
		done[key] = true
		acfs, _ := filepath.Glob(filepath.Join(lib, "steamapps", "appmanifest_*.acf"))
		for _, f := range acfs {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			name, dir, id := steamApp(string(b))
			if dir == "" || notAGame(name) {
				continue
			}
			if exe := pickGameExe(filepath.Join(lib, "steamapps", "common", dir)); exe != "" {
				g := FoundGame{Name: name, Path: exe, From: "Steam"}
				if id != "" {
					g.Launch = "steam://rungameid/" + id
					g.Cover, g.Hero, g.Logo = steamPictures(root, id)
				}
				out = append(out, g)
			}
		}
	}
	return out
}

func epicGames() []FoundGame {
	dir := filepath.Join(env("ProgramData", `C:\ProgramData`), "Epic", "EpicGamesLauncher", "Data", "Manifests")
	items, _ := filepath.Glob(filepath.Join(dir, "*.item"))
	var out []FoundGame
	for _, f := range items {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if name, exe, app, ok := epicItem(b); ok {
			if _, err := os.Stat(exe); err == nil {
				g := FoundGame{Name: name, Path: exe, From: "Epic"}
				if app != "" {
					g.Launch = "com.epicgames.launcher://apps/" + app + "?action=launch&silent=true"
				}
				out = append(out, g)
			}
		}
	}
	return out
}

func gogGames() []FoundGame {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\GOG.com\Games`, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
	if err != nil {
		return nil
	}
	defer k.Close()
	ids, _ := k.ReadSubKeyNames(-1)
	var out []FoundGame
	for _, id := range ids {
		p := `SOFTWARE\WOW6432Node\GOG.com\Games\` + id
		exe := regString(registry.LOCAL_MACHINE, p, "exe")
		if _, err := os.Stat(exe); exe != "" && err == nil {
			out = append(out, FoundGame{Name: regString(registry.LOCAL_MACHINE, p, "gameName"), Path: exe, From: "GOG"})
		}
	}
	return out
}

// xboxGames: the Xbox app puts PC games in <drive>:\XboxGames\<game>\Content.
func xboxGames() []FoundGame {
	var out []FoundGame
	for d := 'C'; d <= 'Z'; d++ {
		root := string(d) + `:\XboxGames`
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.EqualFold(e.Name(), "GameSave") {
				continue
			}
			content := filepath.Join(root, e.Name(), "Content")
			if exe := pickGameExe(content); exe != "" {
				g := FoundGame{Name: e.Name(), Path: exe, From: "Xbox"}
				if b, err := os.ReadFile(filepath.Join(content, "MicrosoftGame.config")); err == nil {
					name, logo, splash := msGameConfig(b)
					if name != "" {
						g.Name = name
					}
					if logo != "" {
						g.Logo = filepath.Join(content, logo)
					}
					if splash != "" {
						g.Hero = filepath.Join(content, splash)
					}
				}
				// Game Pass games start through their helper, not the game's own exe
				if h := filepath.Join(content, "gamelaunchhelper.exe"); fileExists(h) {
					g.Launch = `"` + h + `"`
				}
				out = append(out, g)
			}
		}
	}
	return out
}

// ubisoftGames: games installed with Ubisoft Connect (started through it).
func ubisoftGames() []FoundGame {
	const base = `SOFTWARE\WOW6432Node\Ubisoft\Launcher\Installs`
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, base, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
	if err != nil {
		return nil
	}
	defer k.Close()
	ids, _ := k.ReadSubKeyNames(-1)
	var out []FoundGame
	for _, id := range ids {
		dir := filepath.FromSlash(regString(registry.LOCAL_MACHINE, base+`\`+id, "InstallDir"))
		if dir == "" {
			continue
		}
		if exe := pickGameExe(dir); exe != "" {
			out = append(out, FoundGame{Name: filepath.Base(filepath.Clean(dir)), Path: exe, From: "Ubisoft", Launch: "uplay://launch/" + id + "/0"})
		}
	}
	return out
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// uninstallGames: installed programs whose folder is a known game library
// (Riot Games, Battlestate Games, Ubisoft, EA, Rockstar...).
func uninstallGames() []FoundGame {
	var out []FoundGame
	bsgLauncher := "" // Escape from Tarkov starts through its own launcher
	for _, base := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
	} {
		k, err := registry.OpenKey(base.root, base.path, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
		if err != nil {
			continue
		}
		ids, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, id := range ids {
			p := base.path + `\` + id
			loc := regString(base.root, p, "InstallLocation")
			if loc == "" || !InLibrary(loc+`\`) || strings.Contains(strings.ToLower(loc), `\steamapps\`) {
				continue // Steam games are found above
			}
			name := regString(base.root, p, "DisplayName")
			if l := filepath.Join(loc, "BsgLauncher.exe"); fileExists(l) {
				bsgLauncher = l
				continue
			}
			if notAGame(name) {
				continue
			}
			if exe := pickGameExe(loc); exe != "" {
				g := FoundGame{Name: name, Path: exe, From: regString(base.root, p, "Publisher")}
				g.Launch = riotLaunch(regString(base.root, p, "UninstallString"))
				out = append(out, g)
			}
		}
	}
	for i := range out {
		if bsgLauncher != "" && strings.HasPrefix(strings.ToLower(filepath.Base(out[i].Path)), "escapefromtarkov") {
			out[i].Launch = `"` + bsgLauncher + `"`
		}
	}
	return out
}
