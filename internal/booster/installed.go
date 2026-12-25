package booster

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// FoundGame is a game installed on this PC (for the first-run guide and the
// game library).
type FoundGame struct {
	ID   string `json:"id,omitempty"` // the game's name in the library (its exe name, unless two games share one)
	Name string `json:"name"`         // shown name, e.g. "Escape from Tarkov"
	Exe  string `json:"exe"`          // lowercase file name, e.g. escapefromtarkov.exe ("" = not known)
	Path string `json:"path"`         // full path of the exe (or the game's folder when the exe isn't known)
	From string `json:"from"`         // Steam | Epic | GOG | Xbox | Battle.net | folder | ... (where it was found)

	// NoAuto: the exe starts the game but isn't the game itself (a launcher),
	// so it isn't put on the game-mode list.
	NoAuto bool `json:"noauto,omitempty"`

	// Launch starts the game the way its store does: a link such as
	// steam://rungameid/730, or a program with its arguments ("" = Path).
	Launch string `json:"launch,omitempty"`
	Store  string `json:"store,omitempty"` // the store's own number for it (GOG)
	// pictures the store keeps on this PC ("" when there are none)
	Cover string `json:"cover,omitempty"` // tall box art (2:3)
	Hero  string `json:"hero,omitempty"`  // wide picture for a banner
	Logo  string `json:"logo,omitempty"`  // square logo
}

var (
	vdfPath   = regexp.MustCompile(`"path"\s+"((?:[^"\\]|\\.)*)"`)
	acfString = func(key string) *regexp.Regexp {
		return regexp.MustCompile(`(?i)"` + key + `"\s+"((?:[^"\\]|\\.)*)"`)
	}
	acfName    = acfString("name")
	acfDir     = acfString("installdir")
	acfID      = acfString("appid")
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

// steamApp reads one appmanifest_*.acf: the game's name, its folder name and
// its Steam id.
func steamApp(acf string) (name, dir, id string) {
	if m := acfName.FindStringSubmatch(acf); m != nil {
		name = vdfUnquote.Replace(m[1])
	}
	if m := acfDir.FindStringSubmatch(acf); m != nil {
		dir = vdfUnquote.Replace(m[1])
	}
	if m := acfID.FindStringSubmatch(acf); m != nil {
		id = m[1]
	}
	return name, dir, id
}

// steamPictures finds the pictures Steam keeps for a game in
// appcache\librarycache: older Steam names them <id>_library_600x900.jpg,
// newer Steam puts them in a folder per game (sometimes one level deeper).
func steamPictures(root, id string) (cover, hero, logo string) {
	if id == "" {
		return
	}
	lc := filepath.Join(root, "appcache", "librarycache")
	find := func(names ...string) string {
		for _, n := range names {
			for _, pat := range []string{
				filepath.Join(lc, id+"_"+n),
				filepath.Join(lc, id, n),
				filepath.Join(lc, id, "*", n),
			} {
				if m, _ := filepath.Glob(pat); len(m) > 0 {
					return m[0]
				}
			}
		}
		return ""
	}
	return find("library_600x900_2x.jpg", "library_600x900.jpg", "library_capsule.jpg"),
		find("library_hero.jpg", "header.jpg"),
		find("logo.png")
}

// msGameConfig reads an Xbox PC game's MicrosoftGame.config: its name and
// the pictures it ships with (file names inside the game's Content folder).
func msGameConfig(data []byte) (name, logo, splash string) {
	attr := func(key string) string {
		m := regexp.MustCompile(`(?i)\b` + key + `="([^"]*)"`).FindSubmatch(data)
		if m == nil {
			return ""
		}
		return string(m[1])
	}
	name = attr("DefaultDisplayName")
	if strings.HasPrefix(name, "ms-resource:") {
		name = ""
	}
	logo = attr("Square480x480Logo")
	if logo == "" {
		logo = attr("Square150x150Logo")
	}
	if logo == "" {
		logo = attr("StoreLogo")
	}
	return name, logo, attr("SplashScreenImage")
}

// riotLaunch turns a Riot game's uninstall command into its start command:
// "...RiotClientServices.exe" --uninstall-product=valorant --uninstall-patchline=live
// becomes the same program with --launch-product and --launch-patchline.
func riotLaunch(uninstall string) string {
	low := strings.ToLower(uninstall)
	if !strings.Contains(low, "riotclientservices.exe") || !strings.Contains(low, "--uninstall-product=") {
		return ""
	}
	return strings.NewReplacer("--uninstall-product=", "--launch-product=", "--uninstall-patchline=", "--launch-patchline=").Replace(uninstall)
}

// battleNetCodes: the uid in a Blizzard game's uninstall command, and the
// code Battle.net uses to start it.
var battleNetCodes = map[string]string{
	"prometheus": "Pro", "hs_beta": "WTCG", "zeus": "ZEUS", "odin": "ODIN", "fore": "Fore", "viper": "VIPR",
	"lazarus": "LAZR", "wow": "WoW", "wow_classic": "WoWC", "diablo3": "D3", "fenris": "Fen", "osi": "OSI",
	"s2": "S2", "s1": "S1", "heroes": "Hero", "w3": "W3", "rtro": "RTRO", "wlby": "WLBY", "auks": "AUKS",
	"anbs": "ANBS", "gryphon": "GRY",
}

var bnetUID = regexp.MustCompile(`(?i)--uid=("?)([^"\s]+)`)

// battleNetGame reads a Blizzard uninstall command: whether it is one, the
// game's uid, and the code to start it with ("" when it isn't known).
func battleNetGame(uninstall string) (blizzard bool, uid, code string) {
	low := strings.ToLower(uninstall)
	if !strings.Contains(low, "blizzard uninstaller") && !strings.Contains(low, `battle.net\agent`) {
		return false, "", ""
	}
	if m := bnetUID.FindStringSubmatch(uninstall); m != nil {
		uid = strings.ToLower(m[2])
	}
	return true, uid, battleNetCodes[uid]
}

// SplitLaunch splits a start command into the program and its arguments
// ("" program means it is a link to open, such as steam://...).
func SplitLaunch(cmd string) (prog, args string) {
	cmd = strings.TrimSpace(cmd)
	if strings.Contains(cmd, "://") && !strings.HasPrefix(cmd, `"`) {
		return "", cmd
	}
	if strings.HasPrefix(cmd, `"`) {
		if i := strings.Index(cmd[1:], `"`); i >= 0 {
			return cmd[1 : i+1], strings.TrimSpace(cmd[i+2:])
		}
	}
	if i := strings.Index(strings.ToLower(cmd), ".exe "); i >= 0 {
		return cmd[:i+4], strings.TrimSpace(cmd[i+5:])
	}
	return cmd, ""
}

// notGameApps are Steam/launcher entries that are tools, not games.
var notGameApps = []string{"redistributable", "steamworks", "dedicated server", "sdk", "proton", "steam linux runtime",
	"soundtrack", "wallpaper engine", "benchmark", "editor", "launcher", "lossless scaling", "borderless gaming",
	"driver booster", "3dmark", "pcmark", "blender", "krita", "godot engine", "rpg maker", "gamemaker", "displayfusion", "voicemod", "crosshair x",
	"aseprite", "vtube studio", "steam link", "touch portal", "cpu-z", "process lasso", "steamvr", "soundpad", "obs studio", "fpsvr", "spacewar", "battle.net"}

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
func epicItem(data []byte) (name, exe, app string, ok bool) {
	var m struct {
		DisplayName      string
		InstallLocation  string
		LaunchExecutable string
		AppName          string
		AppCategories    []string
	}
	if json.Unmarshal(data, &m) != nil || m.InstallLocation == "" || m.LaunchExecutable == "" {
		return "", "", "", false
	}
	game := len(m.AppCategories) == 0
	for _, c := range m.AppCategories {
		if c == "games" {
			game = true
		}
	}
	if !game {
		return "", "", "", false
	}
	return m.DisplayName, filepath.Join(m.InstallLocation, m.LaunchExecutable), m.AppName, true
}

// skipDirs are folders inside a game that hold installers, helpers or only
// data (a name that starts with one of these, or a Unity "<game>_Data").
var skipDirs = []string{"redist", "_commonredist", "commonredist", "directx", "vcredist", "dotnet", "support",
	"installer", "__installer", "easyanticheat", "battleye", "crashreport", "tools", "engine", "prereq", "launcher",
	"uninstall", "streamingassets", "node_modules", "nodedist", "monobleedingedge", "il2cpp_data", "paks", "movies",
	"shadercache", "localization", "__overlay"}

func skipDir(name string) bool {
	low := strings.ToLower(name)
	if strings.HasSuffix(low, "_data") {
		return true
	}
	for _, s := range skipDirs {
		if strings.HasPrefix(low, s) {
			return true
		}
	}
	return false
}

// worse words in an exe name: test and tool builds next to the game
var worseExe = []string{"diag", "test", "editor", "server", "benchmark", "config", "setting", "tool", "debug",
	"dedicated", "sdk"}

// letters and digits only, small: "HITMAN 3" -> "hitman3"
func plainName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// pickGameExe finds the game's own exe in its folder, a few levels deep,
// nearer folders first, skipping installers, helpers and data. Each exe that
// looks like a game gets points: a Unity or Godot game's exe (it sits next to
// "<name>_Data" or "<name>.pck", and is small), an Unreal game's
// *-Win64-Shipping.exe, an exe named like the game, a big exe; test, server and
// 32-bit builds lose points. names are the game's name and folder name.
func pickGameExe(dir string, names ...string) string {
	want := []string{}
	if b := filepath.Base(filepath.Clean(dir)); !strings.EqualFold(b, "content") {
		names = append(names, b)
	}
	for _, n := range names {
		if p := plainName(n); len(p) >= 3 {
			want = append(want, p)
		}
	}
	type item struct {
		dir   string
		depth int
	}
	var (
		best      string
		bestScore int
		bestSize  int64
		seen      int
	)
	queue := []item{{dir, 0}}
	for len(queue) > 0 && seen < 20000 {
		it := queue[0]
		queue = queue[1:]
		entries, err := os.ReadDir(it.dir)
		if err != nil {
			continue
		}
		seen += len(entries)
		have := make(map[string]bool, len(entries))
		for _, e := range entries {
			have[strings.ToLower(e.Name())] = true
		}
		for _, e := range entries {
			name := e.Name()
			p := filepath.Join(it.dir, name)
			if e.IsDir() {
				if it.depth < 5 && !skipDir(name) {
					queue = append(queue, item{p, it.depth + 1})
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
			stem := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
			engine := have[stem+"_data"] || have[stem+".pck"]
			size := info.Size()
			if !engine && size < 1<<20 { // a tiny exe is a stub, not the game
				continue
			}
			score := 0
			if engine {
				score += 100
			}
			if strings.HasSuffix(stem, "-win64-shipping") {
				score += 80
			}
			plain := plainName(stem)
			for _, w := range want {
				if plain == w {
					score += 25
					break
				}
				if len(plain) >= 4 && (strings.Contains(plain, w) || strings.Contains(w, plain)) {
					score += 15
					break
				}
			}
			for _, w := range worseExe {
				if strings.Contains(stem, w) {
					score -= 60
					break
				}
			}
			if low := strings.ToLower(p); strings.Contains(low, `\x86\`) || strings.Contains(low, "/x86/") ||
				strings.Contains(low, "win32") || strings.HasSuffix(stem, "x86") {
				score -= 15
			}
			score -= 6 * it.depth
			mb := int(size >> 22) // a point for each 4 MB, up to 30
			if mb > 30 {
				mb = 30
			}
			score += mb
			if best == "" || score > bestScore || (score == bestScore && size > bestSize) {
				best, bestScore, bestSize = p, score, size
			}
		}
	}
	return best
}

// FolderGames finds the games in the folders the user keeps games in: each
// folder inside is one game (or the folder itself is, when nothing inside is).
func FolderGames(dirs []string) []FoundGame {
	var out []FoundGame
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		n, tried := 0, 0
		for _, e := range entries {
			name := e.Name()
			if !e.IsDir() || strings.HasPrefix(name, "$") || strings.HasPrefix(name, ".") || strings.EqualFold(name, "System Volume Information") {
				continue
			}
			if tried++; tried > 400 {
				break
			}
			if exe := pickGameExe(filepath.Join(d, name), name); exe != "" {
				out = append(out, FoundGame{Name: name, Path: exe, From: "folder"})
				n++
			}
		}
		if n == 0 {
			if exe := pickGameExe(d); exe != "" {
				out = append(out, FoundGame{Name: filepath.Base(filepath.Clean(d)), Path: exe, From: "folder"})
			}
		}
	}
	return out
}

// tidyFound removes doubles (the same file found twice) and non-games, and
// sorts by name. A game whose exe isn't known (NoAuto, or a folder as its
// Path) is kept as long as it can be started.
func tidyFound(list []FoundGame) []FoundGame {
	seen := map[string]bool{}
	out := make([]FoundGame, 0, len(list))
	for _, g := range list {
		if g.Path == "" || notAGame(g.Name) {
			continue
		}
		g.Exe = ""
		if strings.EqualFold(filepath.Ext(g.Path), ".exe") {
			g.Exe = strings.ToLower(filepath.Base(g.Path))
		}
		if g.Exe == "" && g.Launch == "" {
			continue
		}
		if !g.NoAuto && g.Exe != "" && !LooksLikeGameExe(g.Exe) {
			continue
		}
		key := strings.ToLower(filepath.Clean(g.Path))
		if seen[key] {
			continue
		}
		if g.Name == "" {
			g.Name = strings.TrimSuffix(filepath.Base(g.Path), filepath.Ext(g.Path))
		}
		seen[key] = true
		out = append(out, g)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return AssignIDs(out)
}

// AssignIDs gives every game a name of its own in the library: its exe name,
// with ~2, ~3... when games share one (one that already has a free name keeps it).
func AssignIDs(list []FoundGame) []FoundGame {
	used := map[string]bool{}
	for i := range list {
		if id := list[i].ID; id != "" && !used[id] {
			used[id] = true
			continue
		}
		list[i].ID = ""
	}
	for i := range list {
		if list[i].ID != "" {
			continue
		}
		id := list[i].Exe
		if id == "" {
			h := fnv.New32a()
			h.Write([]byte(strings.ToLower(list[i].Path)))
			id = fmt.Sprintf("game-%08x", h.Sum32())
		}
		base := id
		for n := 2; used[id]; n++ {
			id = fmt.Sprintf("%s~%d", base, n)
		}
		used[id] = true
		list[i].ID = id
	}
	return list
}
