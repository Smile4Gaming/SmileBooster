// Package projlist keeps the list of studio projects saved or opened lately,
// shared by the studio and the main window.
package projlist

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Ext is the extension of a saved project file.
const Ext = ".sbproj"

// Recent is a project saved or opened lately.
type Recent struct {
	Path    string `json:"path"`
	Title   string `json:"title"`
	Source  string `json:"source"`
	At      int64  `json:"at"`                // when it was saved or opened (unix seconds)
	Missing bool   `json:"missing,omitempty"` // the file is gone
}

const maxRecent = 15

func listPath(dataDir string) string { return filepath.Join(dataDir, "studio", "recent.json") }

// List is the recent projects, newest first.
func List(dataDir string) []Recent {
	var list []Recent
	if b, err := os.ReadFile(listPath(dataDir)); err == nil {
		_ = json.Unmarshal(b, &list)
	}
	for i := range list {
		if _, err := os.Stat(list[i].Path); err != nil {
			list[i].Missing = true
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].At > list[j].At })
	return list
}

// Add puts a project at the top of the list.
func Add(dataDir string, r Recent) {
	list := []Recent{r}
	for _, x := range List(dataDir) {
		if !strings.EqualFold(filepath.Clean(x.Path), filepath.Clean(r.Path)) {
			x.Missing = false
			list = append(list, x)
		}
	}
	if len(list) > maxRecent {
		list = list[:maxRecent]
	}
	b, _ := json.MarshalIndent(list, "", " ")
	_ = os.MkdirAll(filepath.Dir(listPath(dataDir)), 0o755)
	_ = os.WriteFile(listPath(dataDir), b, 0o644)
}

// ErrNotProject means the file isn't a Smile Booster project.
var ErrNotProject = errors.New("not a Smile Booster project")

// Header reads a project file's name and the clip it edits, without the rest.
func Header(path string) (title, source string, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	var h struct {
		Kind    string `json:"kind"`
		Title   string `json:"title"`
		Project struct {
			Source string `json:"source"`
		} `json:"project"`
	}
	if json.Unmarshal(b, &h) != nil || h.Kind != "project" || h.Project.Source == "" {
		return "", "", ErrNotProject
	}
	return h.Title, h.Project.Source, nil
}
