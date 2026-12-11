package booster

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// EmptyDir is a folder with nothing inside (left behind by removed programs).
type EmptyDir struct {
	Path string `json:"path"`
	Age  int    `json:"age"` // days since it last changed
}

// emptyKeep are folder names that stay even when empty: Windows and some
// programs expect them to exist.
var emptyKeep = []string{`\microsoft\`, `\packages\`, `\windowsapps\`, `\temp\`, `\nvidia corporation\`, `\steam\`, `\battlestate games\`,
	`\battleye\`, `\easyanticheat\`, `\riot`, `\vanguard\`, `\obs-studio\`, `\discord\`, `\elgato\`, `\smilebooster\`, `\microsoft `, `\windows\`}

// keepEmpty checks only the part of path below root, so a root that itself
// sits under such a name (a user folder called "Steam", say) still works.
func keepEmpty(root, path string) bool {
	if rel, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(rel, "..") {
		path = string(os.PathSeparator) + rel
	}
	p := strings.ToLower(filepath.ToSlash(path))
	p = strings.ReplaceAll(p, "/", `\`) + `\`
	for _, k := range emptyKeep {
		if strings.Contains(p, k) {
			return true
		}
	}
	return false
}

// isEmptyTree says a folder holds no files at any depth.
func isEmptyTree(dir string) bool {
	empty := true
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			empty = false
			return filepath.SkipAll
		}
		if !d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			empty = false
			return filepath.SkipAll
		}
		return nil
	})
	return empty
}

// FindEmptyDirs lists empty folders under the roots (a few levels deep) that
// have not changed for minAge. Only the top of an empty branch is listed.
func FindEmptyDirs(roots []string, minAge time.Duration, maxDepth int) []EmptyDir {
	var out []EmptyDir
	now := time.Now()
	var root string
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() || e.Type()&os.ModeSymlink != 0 {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if fi, err := os.Lstat(p); err != nil || isReparse(fi) {
				continue
			}
			if keepEmpty(root, p) {
				continue
			}
			if isEmptyTree(p) {
				fi, err := os.Stat(p)
				if err == nil && now.Sub(fi.ModTime()) >= minAge {
					out = append(out, EmptyDir{Path: p, Age: int(now.Sub(fi.ModTime()).Hours() / 24)})
				}
				continue
			}
			if depth < maxDepth {
				walk(p, depth+1)
			}
		}
	}
	for _, r := range roots {
		if r != "" {
			root = r
			walk(r, 1)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Path) < strings.ToLower(out[j].Path) })
	return out
}

// ErrNotEmpty means something was put in the folder since the scan.
var ErrNotEmpty = errors.New("the folder is no longer empty")

// RemoveEmptyDir deletes a folder only if it (still) holds no files.
func RemoveEmptyDir(path string, roots []string) error {
	inside := ""
	for _, r := range roots {
		if r != "" && strings.HasPrefix(strings.ToLower(filepath.Clean(path)), strings.ToLower(filepath.Clean(r))+string(os.PathSeparator)) {
			inside = r
		}
	}
	if inside == "" || keepEmpty(inside, path) {
		return errors.New("not allowed")
	}
	if !isEmptyTree(path) {
		return ErrNotEmpty
	}
	return os.RemoveAll(path)
}

// EmptyDirRoots are the folders searched for empty leftovers.
func EmptyDirRoots() []string {
	home, _ := os.UserHomeDir()
	local := env("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	roaming := env("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	return []string{local, roaming, env("ProgramData", `C:\ProgramData`), filepath.Join(home, "Documents")}
}
