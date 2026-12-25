package recorder

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Clip is one finished recording.
type Clip struct {
	File     string    `json:"file"`
	Title    string    `json:"title"`
	Game     string    `json:"game"`
	Date     string    `json:"date"` // 2006-01-02 15:04
	Duration float64   `json:"duration"`
	Size     int64     `json:"size"`
	Markers  []float64 `json:"markers"`
	Tracks   []string  `json:"tracks"`
	Codec    string    `json:"codec"` // hevc | h264 | av1
	Width    int       `json:"width"`
	Height   int       `json:"height"`
	Cursor   string    `json:"cursor,omitempty"` // where the mouse was (CursorFile), for zoom in the studio
	Replay   bool      `json:"replay,omitempty"` // saved by instant replay
	Edited   bool      `json:"edited,omitempty"` // made in the studio
	Cam      *Rect     `json:"cam,omitempty"`    // where the webcam is in the picture (for 9:16)
	Kinds    []string  `json:"kinds,omitempty"`  // what each audio track records: mix | app | allbut | output | input
	FPS      int       `json:"fps,omitempty"`
	Auto     bool      `json:"auto,omitempty"`  // a strong moment saved by itself
	Score    float64   `json:"score,omitempty"` // how strong it was
	Kept     bool      `json:"kept,omitempty"`  // the user said to keep it
	Shot     bool      `json:"shot,omitempty"`  // a picture of the screen, not a video
}

// GameFolder names a game's own folder (set by the program: it knows the
// games' real names). nil or "" = the exe's name.
var GameFolder func(exe string) string

// SaveDir is where a recording of this game goes.
func SaveDir(folder, game string, byGame bool) string {
	if folder == "" || !byGame {
		return folder
	}
	tidy := func(s string) string { return strings.Trim(strings.Join(strings.Fields(s), " "), ". ") }
	name := ""
	if GameFolder != nil {
		name = tidy(GameLabel(GameFolder(game) + ".x")) // made safe for a folder's name
	}
	if name == "" {
		name = tidy(GameLabel(game))
	}
	if name == "" {
		return folder
	}
	return filepath.Join(folder, name)
}

// Rect is an area of the picture in pixels.
type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// crossLock keeps the studio (a second process) and the program from writing
// the list at the same time. Set on Windows to a named mutex.
var crossLock = func() func() { return func() {} }

// Status is what the UI and the overlay show while recording.
type Status struct {
	State    string   `json:"state"` // idle | starting | recording | saving
	Elapsed  float64  `json:"elapsed"`
	Size     int64    `json:"size"`
	Markers  int      `json:"markers"`
	Encoder  string   `json:"encoder"`
	Monitor  string   `json:"monitor"`
	Restarts int      `json:"restarts"`
	Sources  []string `json:"sources"` // per track: "" = capturing, else why not
	File     string   `json:"file"`
}

// Library is the list of recordings kept in the app-data folder.
type Library struct {
	mu   sync.Mutex
	path string
}

// NewLibrary uses <dir>/clips.json.
func NewLibrary(dir string) *Library { return &Library{path: filepath.Join(dir, "clips.json")} }

// Dir is the app-data folder the list lives in.
func (l *Library) Dir() string { return filepath.Dir(l.path) }

func (l *Library) load() []Clip {
	var c []Clip
	if b, err := os.ReadFile(l.path); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func (l *Library) save(c []Clip) {
	if b, err := json.MarshalIndent(c, "", " "); err == nil {
		tmp := l.path + ".tmp"
		if os.WriteFile(tmp, b, 0o644) == nil {
			_ = os.Rename(tmp, l.path)
		}
	}
}

// Add records a new clip (replacing an entry for the same file).
func (l *Library) Add(c Clip) {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer crossLock()()
	list := l.load()
	out := []Clip{c}
	for _, x := range list {
		if !strings.EqualFold(x.File, c.File) {
			out = append(out, x)
		}
	}
	l.save(out)
}

// List returns the clips whose files still exist, newest first.
func (l *Library) List() []Clip {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer crossLock()()
	list := l.load()
	var out []Clip
	for _, c := range list {
		if st, err := os.Stat(c.File); err == nil && !st.IsDir() {
			c.Size = st.Size()
			out = append(out, c)
		}
	}
	if len(out) != len(list) {
		l.save(out) // forget files the user deleted or moved
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out
}

// Get returns one clip by file path.
func (l *Library) Get(file string) (Clip, bool) {
	for _, c := range l.List() {
		if strings.EqualFold(c.File, file) {
			return c, true
		}
	}
	return Clip{}, false
}

// Delete removes the clip's file and its entry. Only files in the list can be
// deleted, so a path from the UI can never point anywhere else.
func (l *Library) Delete(file string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer crossLock()()
	list := l.load()
	var out []Clip
	found := false
	for _, c := range list {
		if strings.EqualFold(c.File, file) {
			found = true
			if err := os.Remove(c.File); err != nil && !os.IsNotExist(err) {
				return err
			}
			if c.Cursor != "" {
				_ = os.Remove(c.Cursor)
			}
			continue
		}
		out = append(out, c)
	}
	if !found {
		return fmt.Errorf("not in the clip list")
	}
	l.save(out)
	return nil
}

// Keep marks a clip as one to keep.
func (l *Library) Keep(file string, keep bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer crossLock()()
	list := l.load()
	for i := range list {
		if strings.EqualFold(list[i].File, file) {
			list[i].Kept = keep
			l.save(list)
			return true
		}
	}
	return false
}

// ErrBadName means the new name can't be a file name.
var ErrBadName = errors.New("bad name")

// Rename gives a clip a new file name (same folder); the clip keeps its place
// in the list. It returns the clip as it is now.
func (l *Library) Rename(file, name string) (Clip, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer crossLock()()
	name = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(name), ".mp4"), ".png"))
	if name == "" || unsafeName.MatchString(name) || strings.HasSuffix(name, ".") || len(name) > 150 {
		return Clip{}, ErrBadName
	}
	list := l.load()
	for i, c := range list {
		if !strings.EqualFold(c.File, file) {
			continue
		}
		to := filepath.Join(filepath.Dir(c.File), name+filepath.Ext(c.File))
		if strings.EqualFold(to, c.File) {
			return c, nil
		}
		if _, err := os.Stat(to); err == nil {
			return Clip{}, os.ErrExist
		}
		if err := os.Rename(c.File, to); err != nil {
			return Clip{}, err
		}
		list[i].File, list[i].Title = to, name
		l.save(list)
		return list[i], nil
	}
	return Clip{}, fmt.Errorf("not in the clip list")
}

var unsafeName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

// GameLabel turns "EscapeFromTarkov.exe" into "EscapeFromTarkov".
func GameLabel(exe string) string {
	n := strings.TrimSpace(exe)
	if i := strings.LastIndexAny(n, `\/`); i >= 0 { // a full path on any system
		n = n[i+1:]
	}
	n = strings.TrimSuffix(n, filepath.Ext(n))
	n = strings.TrimSpace(unsafeName.ReplaceAllString(n, " "))
	if n == "" || n == "." {
		return ""
	}
	if len(n) > 40 {
		n = n[:40]
	}
	return n
}

// BaseName is the file name (without extension) for a new recording.
func BaseName(game string, t time.Time) string {
	label := GameLabel(game)
	if label == "" {
		label = "Smile Booster"
	}
	return label + " " + t.Format("2006-01-02 15-04-05")
}

// UniquePath returns path, or path with " (2)", " (3)" ... if it exists.
func UniquePath(path string) string {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	for i := 2; ; i++ {
		p := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return p
		}
	}
}

var partRe = regexp.MustCompile(`^(.*)\.recording-(\d+)\.mkv$`)

// LeftoverParts finds unfinished recordings in folder (from a crash or power
// cut), grouped by recording, parts in order.
func LeftoverParts(folder string) map[string][]string {
	out := map[string][]string{}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return out
	}
	for _, e := range entries { // each game can have its own folder
		if e.IsDir() {
			for base, parts := range leftoverIn(filepath.Join(folder, e.Name())) {
				out[base] = parts
			}
		}
	}
	for base, parts := range leftoverIn(folder) {
		out[base] = parts
	}
	return out
}

func leftoverIn(folder string) map[string][]string {
	out := map[string][]string{}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return out
	}
	type part struct {
		n    int
		path string
	}
	groups := map[string][]part{}
	for _, e := range entries {
		m := partRe.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() {
			continue
		}
		var n int
		fmt.Sscanf(m[2], "%d", &n)
		base := filepath.Join(folder, m[1])
		groups[base] = append(groups[base], part{n, filepath.Join(folder, e.Name())})
	}
	for base, ps := range groups {
		sort.Slice(ps, func(i, j int) bool { return ps[i].n < ps[j].n })
		for _, p := range ps {
			out[base] = append(out[base], p.path)
		}
	}
	return out
}

// PartPath is the file for part n of a recording.
func PartPath(base string, n int) string { return fmt.Sprintf("%s.recording-%d.mkv", base, n) }

// ParseProgress reads FFmpeg's -progress output: the encoded time (seconds)
// and the bytes written so far.
func ParseProgress(line string, outTime *float64, size *int64) {
	k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
	if !ok {
		return
	}
	switch k {
	case "out_time_us":
		var us int64
		if _, err := fmt.Sscanf(v, "%d", &us); err == nil && us >= 0 {
			*outTime = float64(us) / 1e6
		}
	case "total_size":
		var n int64
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil && n >= 0 {
			*size = n
		}
	}
}

// ffmpegNoise are FFmpeg messages that are expected and harmless here.
var ffmpegNoise = []string{"Ignoring maximum wav data size", "Guessed Channel Layout"}

// CleanLog drops the harmless lines from FFmpeg's error output.
func CleanLog(s string) string {
	var keep []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		noise := false
		for _, n := range ffmpegNoise {
			if strings.Contains(l, n) {
				noise = true
			}
		}
		if !noise {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}

// ErrorSummary picks the lines of an FFmpeg log that explain a failure: the
// first error lines (usually the cause) and the last one.
func ErrorSummary(log string) string {
	var hits []string
	lines := strings.Split(strings.TrimSpace(log), "\n")
	for _, l := range lines {
		low := strings.ToLower(l)
		if strings.Contains(low, "error") || strings.Contains(low, "failed") || strings.Contains(low, "could not") ||
			strings.Contains(low, "invalid") || strings.Contains(low, "cannot") || strings.Contains(low, "unable") {
			hits = append(hits, strings.TrimSpace(l))
		}
	}
	if len(hits) == 0 {
		hits = lines
		if len(hits) > 6 {
			hits = hits[len(hits)-6:]
		}
	} else if len(hits) > 7 {
		hits = append(hits[:6], hits[len(hits)-1])
	}
	return strings.Join(hits, " | ")
}
