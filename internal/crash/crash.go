// Package crash notices when the program or the studio closed by itself, so
// the user can be shown what happened and asked whether to report it.
// Everything stays in a folder on this PC.
package crash

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

// mark is left while a program runs, and taken away when it closes normally.
type mark struct {
	Kind    string `json:"kind"` // app | studio
	PID     uint32 `json:"pid"`
	Start   int64  `json:"start"`
	Version string `json:"version"`
	Boot    int64  `json:"boot"` // when Windows started
}

// Crash is one time a program closed by itself.
type Crash struct {
	Kind    string `json:"kind"`
	Version string `json:"version"`
	At      int64  `json:"at"`
	Text    string `json:"text"` // what Go wrote ("" = it just went away)
	Sig     string `json:"sig"`  // the same for the same problem
}

var cur struct {
	sync.Mutex
	mark, out string
	f         *os.File
}

func folder(dir string) string { return filepath.Join(dir, "crash") }

// Begin is called when a program starts.
func Begin(dir, kind, version string, now time.Time, boot int64) {
	d := folder(dir)
	if os.MkdirAll(d, 0o755) != nil {
		return
	}
	pid := uint32(os.Getpid())
	base := filepath.Join(d, fmt.Sprintf("%s-%d-%d", kind, pid, now.Unix()))
	b, _ := json.Marshal(mark{kind, pid, now.Unix(), version, boot})
	cur.Lock()
	defer cur.Unlock()
	cur.mark, cur.out = base+".run", base+".txt"
	if os.WriteFile(cur.mark, b, 0o644) != nil {
		return
	}
	if f, err := os.Create(cur.out); err == nil {
		cur.f = f
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	}
}

// Note keeps an error that was caught just before the program closes.
func Note(text string) {
	cur.Lock()
	defer cur.Unlock()
	if cur.f != nil {
		_, _ = cur.f.WriteString(text)
		_ = cur.f.Sync()
	}
}

// End is called when the program closes normally (or Windows shuts down).
func End() {
	cur.Lock()
	defer cur.Unlock()
	if cur.mark == "" {
		return
	}
	_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
	if cur.f != nil {
		_ = cur.f.Close()
	}
	_ = os.Remove(cur.out)
	_ = os.Remove(cur.mark)
	cur.mark, cur.out, cur.f = "", "", nil
}

// Forget drops every mark (the installer closes the programs itself).
func Forget(dir string) {
	files, _ := filepath.Glob(filepath.Join(folder(dir), "*.run"))
	for _, f := range files {
		_ = os.Remove(f)
		_ = os.Remove(strings.TrimSuffix(f, ".run") + ".txt")
	}
}

// PC is what Collect asks the PC.
type PC struct {
	Alive   func(pid uint32, start int64) bool
	Version string // the version running now
	Boot    int64
	// Watched: this program saw the others running, so one that went away
	// without a word was not closed by Windows shutting down.
	Watched bool
}

const maxText = 24 << 10

// Collect gives the programs that closed by themselves since the last look.
func Collect(dir string, pc PC, now time.Time) []Crash {
	files, _ := filepath.Glob(filepath.Join(folder(dir), "*.run"))
	var out []Crash
	for _, f := range files {
		b, err := os.ReadFile(f)
		var m mark
		if err != nil || json.Unmarshal(b, &m) != nil {
			_ = os.Remove(f)
			continue
		}
		if m.PID == uint32(os.Getpid()) || pc.Alive(m.PID, m.Start) {
			continue
		}
		txt := strings.TrimSuffix(f, ".run") + ".txt"
		at := now.Unix()
		if st, err := os.Stat(txt); err == nil && st.Size() > 0 {
			at = st.ModTime().Unix()
		}
		t, _ := os.ReadFile(txt)
		_ = os.Remove(txt)
		if os.Remove(f) != nil {
			continue // asked about again and again otherwise
		}
		text := strings.TrimSpace(string(t))
		if text == "" {
			d := m.Boot - pc.Boot
			if m.Version != pc.Version || d > 120 || d < -120 { // the power went, or it was being updated
				continue
			}
			if m.Kind != "app" && !pc.Watched {
				continue
			}
		}
		if len(text) > maxText {
			text = strings.ToValidUTF8(text[:maxText], "") + "\n…"
		}
		out = append(out, Crash{Kind: m.Kind, Version: m.Version, At: at, Text: text, Sig: Signature(m.Kind, text)})
	}
	return out
}

var frame = regexp.MustCompile(`(?m)^([\w./*()\[\]-]+)\(.*\)$`)
var digits = regexp.MustCompile(`0x[0-9a-fA-F]+|\d+`)

// Signature is the same for the same problem: the first line and the first
// calls, without numbers.
func Signature(kind, text string) string {
	h := fnv.New64a()
	first, _, _ := strings.Cut(text, "\n")
	fmt.Fprintln(h, kind, digits.ReplaceAllString(first, "#"))
	n := 0
	for _, m := range frame.FindAllStringSubmatch(text, -1) {
		if strings.HasPrefix(m[1], "runtime.") || strings.HasPrefix(m[1], "panic") {
			continue
		}
		fmt.Fprintln(h, m[1])
		if n++; n == 4 {
			break
		}
	}
	return fmt.Sprintf("%016x", h.Sum64())
}

func ignoredFile(dir string) string { return filepath.Join(folder(dir), "ignored.json") }

func ignored(dir string) map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(ignoredFile(dir)); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// Ignored says whether the user has already answered about this problem in this version.
func Ignored(dir string, c Crash) bool { return ignored(dir)[c.Sig] == c.Version }

// Ignore remembers not to ask about this problem again in this version.
func Ignore(dir string, c Crash) {
	m := ignored(dir)
	if len(m) > 200 {
		m = map[string]string{}
	}
	m[c.Sig] = c.Version
	if b, err := json.Marshal(m); err == nil {
		_ = os.WriteFile(ignoredFile(dir), b, 0o644)
	}
}
