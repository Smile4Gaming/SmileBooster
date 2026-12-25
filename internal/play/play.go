// Package play keeps how long each game is played, and during play works out
// what holds the frame rate back: the graphics card, the processor, or a
// frame limit.
package play

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Sample is one sensor reading taken while a game runs (nil = unknown).
type Sample struct {
	CPU, Core, GPU, FPS, RAM *float64
	CPUTemp, GPUTemp         *float64
}

// Verdict is what held a play session back.
type Verdict struct {
	Label  string         `json:"label"`             // gpu | cpu | cap | mixed ("" = not enough readings)
	GPU    float64        `json:"gpu"`               // average graphics card load %
	CPU    float64        `json:"cpu"`               // average processor load %
	Core   float64        `json:"core"`              // average load of the busiest processor thread %
	FPS    float64        `json:"fps"`               // average frames a second (0 = unknown)
	Share  map[string]int `json:"share"`             // % of readings per label
	At     int64          `json:"at"`                // when it was judged (unix seconds)
	RAM    float64        `json:"ram,omitempty"`     // the most memory in use %
	CPUMax float64        `json:"cpu_max,omitempty"` // the hottest the processor and the card got
	GPUMax float64        `json:"gpu_max,omitempty"`
}

// classify judges one reading:
//
//	gpu: the graphics card is full (the normal, good case: it sets the frame rate)
//	cpu: the graphics card waits while the processor (or one of its threads) is full
//	cap: neither is full: a frame limit, V-Sync, or the game itself holds it
//	mixed: in between
func classify(s Sample) string {
	if s.GPU == nil {
		return ""
	}
	g := *s.GPU
	switch {
	case g >= 93:
		return "gpu"
	case g >= 85:
		return "mixed"
	}
	if (s.Core != nil && *s.Core >= 88) || (s.CPU != nil && *s.CPU >= 85) {
		return "cpu"
	}
	return "cap"
}

// MinReadings is how many readings a verdict needs (about half a minute or more).
const MinReadings = 20

// Judge works out a session's verdict from its readings.
func Judge(samples []Sample, now time.Time) Verdict {
	v := Verdict{Share: map[string]int{}, At: now.Unix()}
	count := map[string]int{}
	n := 0
	var sg, sc, sk, sf float64
	var nc, nk, nf int
	top := func(to *float64, v *float64) {
		if v != nil && *v > *to {
			*to = math.Round(*v*10) / 10
		}
	}
	for _, s := range samples {
		top(&v.RAM, s.RAM)
		top(&v.CPUMax, s.CPUTemp)
		top(&v.GPUMax, s.GPUTemp)
		l := classify(s)
		if l == "" {
			continue
		}
		n++
		count[l]++
		sg += *s.GPU
		if s.CPU != nil {
			sc += *s.CPU
			nc++
		}
		if s.Core != nil {
			sk += *s.Core
			nk++
		}
		if s.FPS != nil && *s.FPS > 0 {
			sf += *s.FPS
			nf++
		}
	}
	if n < MinReadings {
		return v
	}
	avg := func(sum float64, k int) float64 {
		if k == 0 {
			return 0
		}
		return math.Round(sum/float64(k)*10) / 10
	}
	v.GPU, v.CPU, v.Core, v.FPS = avg(sg, n), avg(sc, nc), avg(sk, nk), avg(sf, nf)
	best, bestN := "mixed", 0
	for _, l := range []string{"gpu", "cpu", "cap", "mixed"} {
		v.Share[l] = int(math.Round(float64(count[l]) * 100 / float64(n)))
		if count[l] > bestN {
			best, bestN = l, count[l]
		}
	}
	if bestN*2 <= n { // nothing held it most of the time
		best = "mixed"
	}
	v.Label = best
	return v
}

// Game is one game's play record.
type Game struct {
	Exe      string   `json:"exe"`
	Total    int64    `json:"total"`    // seconds played
	Sessions int      `json:"sessions"` // times played (a minute or more)
	Last     int64    `json:"last"`     // when last played (unix seconds)
	Check    *Verdict `json:"check,omitempty"`
	// Days is the seconds played on each of the last days ("2026-12-25"); Today
	// is today's, worked out when the list is asked for
	Days  map[string]int64 `json:"days,omitempty"`
	Today int64            `json:"today,omitempty"`
}

// keepDays is how many days of play are kept day by day.
const keepDays = 14

// addDays puts a stretch of play on the days it was on (it can pass midnight).
func addDays(days map[string]int64, from, to time.Time) {
	for from.Before(to) {
		y, m, d := from.Date()
		end := time.Date(y, m, d+1, 0, 0, 0, 0, from.Location())
		if end.After(to) {
			end = to
		}
		days[from.Format(time.DateOnly)] += int64(end.Sub(from).Seconds())
		from = end
	}
}

type session struct {
	start   time.Time
	samples []Sample
}

// Tracker follows the games that run and keeps their records in a file.
type Tracker struct {
	mu    sync.Mutex
	path  string
	games map[string]*Game
	cur   map[string]*session
	// OnEnd is told when a session of a minute or more ends.
	OnEnd func(g Game, played time.Duration)
}

// MinSession is the shortest play that counts.
const MinSession = time.Minute

const maxSamples = 4000

// Open reads the records (a missing or broken file starts empty).
func Open(path string) *Tracker {
	t := &Tracker{path: path, games: map[string]*Game{}, cur: map[string]*session{}}
	if b, err := os.ReadFile(path); err == nil {
		var list []*Game
		if json.Unmarshal(b, &list) == nil {
			for _, g := range list {
				if g != nil && g.Exe != "" {
					t.games[g.Exe] = g
				}
			}
		}
	}
	return t
}

// Update is called with every reading: the games running now (exe names)
// and the reading itself (nil when there is none).
func (t *Tracker) Update(now time.Time, running []string, s *Sample) {
	t.mu.Lock()
	on := map[string]bool{}
	for _, e := range running {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		on[e] = true
		if t.cur[e] == nil {
			t.cur[e] = &session{start: now}
		}
	}
	var ended []func()
	for e, ss := range t.cur {
		if !on[e] {
			if f := t.endLocked(e, ss, now); f != nil {
				ended = append(ended, f)
			}
			delete(t.cur, e)
			continue
		}
		if s != nil {
			if len(ss.samples) >= maxSamples { // keep every other one: the whole session still counts
				half := ss.samples[:0]
				for i := 0; i < len(ss.samples); i += 2 {
					half = append(half, ss.samples[i])
				}
				ss.samples = half
			}
			ss.samples = append(ss.samples, *s)
		}
	}
	t.mu.Unlock()
	for _, f := range ended {
		f()
	}
}

// endLocked closes a session; it returns the call to OnEnd (made without the lock).
func (t *Tracker) endLocked(exe string, ss *session, now time.Time) func() {
	played := now.Sub(ss.start)
	if played < MinSession {
		return nil
	}
	g := t.games[exe]
	if g == nil {
		g = &Game{Exe: exe}
		t.games[exe] = g
	}
	g.Total += int64(played.Seconds())
	g.Sessions++
	g.Last = now.Unix()
	if g.Days == nil {
		g.Days = map[string]int64{}
	}
	addDays(g.Days, ss.start, now)
	old := now.AddDate(0, 0, -keepDays).Format(time.DateOnly)
	for d := range g.Days {
		if d < old {
			delete(g.Days, d)
		}
	}
	if v := Judge(ss.samples, now); v.Label != "" {
		g.Check = &v
	}
	t.saveLocked()
	copy := *g
	if t.OnEnd == nil {
		return nil
	}
	f := t.OnEnd
	return func() { f(copy, played) }
}

// Flush ends every running session (when the program closes).
func (t *Tracker) Flush(now time.Time) { t.Update(now, nil, nil) }

// Live is the verdict so far for a game being played (Label "" until enough readings).
func (t *Tracker) Live(now time.Time) map[string]Verdict {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[string]Verdict{}
	for e, ss := range t.cur {
		out[e] = Judge(ss.samples, now)
	}
	return out
}

// List is every game's record, the last played first; a game being played
// now counts its time so far.
func (t *Tracker) List(now time.Time) []Game {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Game, 0, len(t.games)+len(t.cur))
	seen := map[string]bool{}
	day := now.Format(time.DateOnly)
	live := func(ss *session) int64 {
		d := map[string]int64{}
		addDays(d, ss.start, now)
		return d[day]
	}
	for e, g := range t.games {
		c := *g
		c.Days, c.Today = nil, g.Days[day]
		if ss := t.cur[e]; ss != nil {
			c.Today += live(ss)
			c.Total += int64(now.Sub(ss.start).Seconds())
			c.Last = now.Unix()
		}
		out = append(out, c)
		seen[e] = true
	}
	for e, ss := range t.cur {
		if !seen[e] {
			out = append(out, Game{Exe: e, Total: int64(now.Sub(ss.start).Seconds()), Last: now.Unix(), Today: live(ss)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Last > out[j].Last })
	return out
}

// SetTotal is the user's own word on how long a game was played (before the
// program, or on another PC); what is played from now on is added to it.
func (t *Tracker) SetTotal(exe string, seconds int64) {
	exe = strings.ToLower(strings.TrimSpace(exe))
	if exe == "" || seconds < 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	g := t.games[exe]
	if g == nil {
		g = &Game{Exe: exe}
		t.games[exe] = g
	}
	g.Total = seconds
	t.saveLocked()
}

func (t *Tracker) saveLocked() {
	list := make([]*Game, 0, len(t.games))
	for _, g := range t.games {
		list = append(list, g)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Exe < list[j].Exe })
	b, _ := json.MarshalIndent(list, "", " ")
	_ = os.MkdirAll(filepath.Dir(t.path), 0o755)
	tmp := t.path + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, t.path)
	}
}
