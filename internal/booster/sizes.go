package booster

import (
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// slashes works on Windows paths anywhere (the tests run on Linux too).
func splitPath(p string) []string {
	return strings.FieldsFunc(p, func(r rune) bool { return r == '\\' || r == '/' })
}

// folders inside a game that hold its exe, never the game itself
var innerDirs = map[string]bool{"win64": true, "win32": true, "win_x64": true, "win_x86": true, "x64": true, "x86": true, "x86_64": true,
	"binaries": true, "bin": true, "bin64": true, "release": true, "retail": true, "shipping": true, "content": true, "wingdk": true}

// folders that hold many programs: never taken for one game
var sharedDirs = map[string]bool{"program files": true, "program files (x86)": true, "games": true, "common": true, "steamapps": true,
	"xboxgames": true, "users": true, "windows": true, "desktop": true, "downloads": true, "documents": true, "appdata": true, "local": true, "roaming": true, "programs": true,
	"epic games": true, "riot games": true, "gog games": true, "ubisoft game launcher": true, "ea games": true, "my games": true}

// GameDir is the folder a game is installed in, from its exe ("" = not sure).
func GameDir(g FoundGame) string {
	parts := splitPath(g.Path)
	if len(parts) < 3 {
		return ""
	}
	join := func(n int) string { return strings.Join(parts[:n], `\`) }
	for i, p := range parts {
		low := strings.ToLower(p)
		if i+2 < len(parts) && (low == "xboxgames" || (low == "common" && i > 0 && strings.EqualFold(parts[i-1], "steamapps"))) {
			return join(i + 2)
		}
	}
	n := len(parts)
	if strings.HasSuffix(strings.ToLower(parts[n-1]), ".exe") {
		n--
	}
	for n > 2 && innerDirs[strings.ToLower(parts[n-1])] {
		if strings.EqualFold(parts[n-1], "binaries") && n > 3 && !sharedDirs[strings.ToLower(parts[n-3])] {
			n-- // Game\ShooterGame\Binaries\Win64: the game is two up
		}
		n--
	}
	if n < 2 || sharedDirs[strings.ToLower(parts[n-1])] {
		return ""
	}
	return join(n)
}

var acfSize = regexp.MustCompile(`"SizeOnDisk"\s+"(\d+)"`)

// SteamSize is what Steam says a game takes, from its manifest beside the
// game's library (0 = not known).
func SteamSize(g FoundGame) int64 {
	id, low := SteamID(g.Launch), strings.ToLower(g.Path)
	i := strings.LastIndex(low, `\steamapps\common\`)
	if id == "" || i < 0 {
		return 0
	}
	b, err := os.ReadFile(g.Path[:i] + `\steamapps\appmanifest_` + id + `.acf`)
	if err != nil {
		return 0
	}
	return acfSizeOf(string(b))
}

func acfSizeOf(s string) int64 {
	if m := acfSize.FindStringSubmatch(s); m != nil {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		return n
	}
	return 0
}

// DirSize adds up a folder's files. stop (may be nil) ends it early.
func DirSize(dir string, stop func() bool) (n int64) {
	_ = fs.WalkDir(os.DirFS(dir), ".", func(_ string, d fs.DirEntry, err error) error {
		if stop != nil && stop() {
			return fs.SkipAll
		}
		if err == nil && d.Type().IsRegular() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}
