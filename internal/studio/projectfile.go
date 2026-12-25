package studio

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gamebooster/internal/projlist"
)

// ProjectExt is the extension of a saved project file.
const ProjectExt = projlist.Ext

// ProjectFile is a project saved where the owner chose: the clip it edits
// (by its path) and every change. Opening it brings the editing back.
type ProjectFile struct {
	App     string   `json:"app"`  // "Smile Booster"
	Kind    string   `json:"kind"` // "project"
	Version int      `json:"version"`
	Saved   string   `json:"saved"` // RFC 3339
	Title   string   `json:"title"`
	Project *Project `json:"project"`
}

// ErrNotProject means the file isn't a Smile Booster project.
var ErrNotProject = errors.New("not a Smile Booster project")

// WriteProjectFile saves a project file (through a temporary file, so a
// failed save never leaves half a file).
func WriteProjectFile(path, title string, p *Project, now time.Time) error {
	f := ProjectFile{App: "Smile Booster", Kind: "project", Version: 1, Saved: now.Format(time.RFC3339), Title: title, Project: p}
	b, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ReadProjectFile opens a project file.
func ReadProjectFile(path string) (*ProjectFile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f ProjectFile
	if json.Unmarshal(b, &f) != nil || f.Kind != "project" || f.Project == nil || f.Project.Source == "" {
		return nil, ErrNotProject
	}
	if f.Version > 1 {
		return nil, fmt.Errorf("the project was saved by a newer Smile Booster")
	}
	if badPath(f.Project.Source) {
		return nil, ErrNotProject
	}
	for _, p := range f.Project.paths() {
		if badPath(*p) {
			*p = ""
		}
	}
	return &f, nil
}

// paths are all the files a project uses, its clip first.
func (p *Project) paths() []*string {
	out := []*string{&p.Source}
	for i := range p.Media {
		out = append(out, &p.Media[i].File)
	}
	for i := range p.Audio {
		out = append(out, &p.Audio[i].File)
	}
	for i := range p.Overlays {
		out = append(out, &p.Overlays[i].Src)
	}
	for i := range p.Segments {
		out = append(out, &p.Segments[i].Src)
	}
	return out
}

var protoRx = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.,-]+:`)

// badPath is an address FFmpeg would open that isn't a file (http://, concat:,
// pipe:...), or a device. A drive letter has one letter, so it isn't matched.
func badPath(p string) bool {
	s := strings.ReplaceAll(p, "/", `\`)
	return protoRx.MatchString(p) || strings.HasPrefix(s, `\\.\`) || strings.ContainsAny(p, "\x00\r\n")
}

// NetHosts are the other computers a project's files are on. Only opening
// such a file already tells that computer who the user is.
func (p *Project) NetHosts() []string {
	var out []string
	for _, f := range p.paths() {
		if h := projlist.NetHost(*f); h != "" && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}

// ForClip checks that a saved project fits the clip being opened and gets it
// ready (the clip's own path, values in range).
func (f *ProjectFile) ForClip(in Info) (*Project, error) {
	p := *f.Project
	if math.Abs(p.Duration-in.Duration) > 0.5 {
		return nil, fmt.Errorf("the project is for another version of the clip")
	}
	p.Version, p.Source = 1, in.File
	p.Normalize()
	return &p, nil
}

// ---- old versions of a clip's editing

// VersionInfo describes one kept version.
type VersionInfo struct {
	ID     string  `json:"id"`
	At     int64   `json:"at"`     // unix seconds
	Why    string  `json:"why"`    // save | auto | restore | reset
	Pieces int     `json:"pieces"` // kept pieces of the clip
	Length float64 `json:"length"` // seconds in the final video
	Items  int     `json:"items"`  // text, stickers and sounds placed
}

type versionFile struct {
	At      int64    `json:"at"`
	Why     string   `json:"why"`
	Project *Project `json:"project"`
}

// MaxVersions is how many versions a clip keeps (the oldest go first).
const MaxVersions = 30

func versionsDir(dataDir, source string) string {
	h := sha1.Sum([]byte(strings.ToLower(source)))
	return filepath.Join(dataDir, "studio", "versions", hex.EncodeToString(h[:8]))
}

// AddVersion keeps a copy of the editing as it is now.
func AddVersion(dataDir string, p *Project, why string, now time.Time) error {
	dir := versionsDir(dataDir, p.Source)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(versionFile{At: now.Unix(), Why: why, Project: p})
	if err != nil {
		return err
	}
	name := strconv.FormatInt(now.UnixNano(), 10) + ".json"
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
		return err
	}
	ids := versionIDs(dir)
	for len(ids) > MaxVersions {
		_ = os.Remove(filepath.Join(dir, ids[len(ids)-1]+".json"))
		ids = ids[:len(ids)-1]
	}
	return nil
}

// versionIDs lists a clip's versions, newest first.
func versionIDs(dir string) []string {
	names, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	var ids []string
	for _, n := range names {
		id := strings.TrimSuffix(filepath.Base(n), ".json")
		if _, err := strconv.ParseInt(id, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, _ := strconv.ParseInt(ids[i], 10, 64)
		b, _ := strconv.ParseInt(ids[j], 10, 64)
		return a > b
	})
	return ids
}

// Versions lists a clip's kept versions, newest first.
func Versions(dataDir, source string) []VersionInfo {
	dir := versionsDir(dataDir, source)
	var out []VersionInfo
	for _, id := range versionIDs(dir) {
		b, err := os.ReadFile(filepath.Join(dir, id+".json"))
		if err != nil {
			continue
		}
		var v versionFile
		if json.Unmarshal(b, &v) != nil || v.Project == nil {
			continue
		}
		out = append(out, VersionInfo{ID: id, At: v.At, Why: v.Why, Pieces: len(v.Project.Segments),
			Length: math.Round(v.Project.OutDuration()*10) / 10, Items: len(v.Project.Overlays) + len(v.Project.Audio)})
	}
	return out
}

// LoadVersion brings back one kept version.
func LoadVersion(dataDir string, in Info, id string) (*Project, error) {
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return nil, errors.New("bad version")
	}
	b, err := os.ReadFile(filepath.Join(versionsDir(dataDir, in.File), id+".json"))
	if err != nil {
		return nil, err
	}
	var v versionFile
	if json.Unmarshal(b, &v) != nil || v.Project == nil {
		return nil, errors.New("broken version")
	}
	p := *v.Project
	p.Source, p.Duration = in.File, in.Duration
	p.Normalize()
	return &p, nil
}
