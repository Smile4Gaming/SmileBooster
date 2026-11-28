package booster

import (
	"gamebooster/internal/i18n"
	"runtime"
	"sort"
	"sync"
	"time"

	"gamebooster/internal/proc"
)

// ProcGroup is one program in the "background apps" list (all its processes together).
type ProcGroup struct {
	Name      string  `json:"name"`   // display name
	Key       string  `json:"key"`    // lowercase exe name
	Count     int     `json:"count"`  // number of processes
	CPU       float64 `json:"cpu"`    // % of total CPU
	MemMB     float64 `json:"mem_mb"` // working set
	Exe       string  `json:"exe"`
	Protected bool    `json:"protected"`
	Caution   string  `json:"caution"`
	Suspended int     `json:"suspended"`
	Selected  bool    `json:"selected"`
	Running   bool    `json:"running"`
}

type cpuSample struct {
	cpu int64
	at  time.Time
	ct  int64
}

// Scanner builds the process list with CPU usage (needs two samples).
type Scanner struct {
	mu   sync.Mutex
	last map[uint32]cpuSample
	ncpu float64
}

func NewScanner() *Scanner {
	return &Scanner{last: map[uint32]cpuSample{}, ncpu: float64(runtime.NumCPU())}
}

// Scan lists programs. Without showSystem only the user's own apps (not
// services, not protected Windows parts) are returned.
func (sc *Scanner) Scan(showSystem bool, frozen map[uint32]bool, selected map[string]bool, exclude map[uint32]bool) []ProcGroup {
	snap := proc.List()
	now := time.Now()
	sc.mu.Lock()
	defer sc.mu.Unlock()
	next := map[uint32]cpuSample{}
	groups := map[string]*ProcGroup{}
	for _, p := range snap {
		if p.Name == "" || p.PID <= 4 || exclude[p.PID] {
			continue
		}
		protected := IsProtected(p.Name)
		if !showSystem && (protected || p.Session == 0) {
			continue
		}
		usage, ok := proc.GetUsage(p.PID)
		cpu := 0.0
		if ok {
			if prev, had := sc.last[p.PID]; had && prev.ct == p.CreateTime {
				dt := now.Sub(prev.at).Seconds()
				if dt > 0 {
					cpu = float64(usage.CPUTime-prev.cpu) / proc.TimeUnitsPerSecond / dt * 100 / sc.ncpu
					if cpu < 0 {
						cpu = 0
					}
				}
			}
			next[p.PID] = cpuSample{cpu: usage.CPUTime, at: now, ct: p.CreateTime}
		}
		g := groups[p.Name]
		if g == nil {
			g = &ProcGroup{Name: p.DisplayName, Key: p.Name, Protected: protected,
				Caution: i18n.T(Caution[p.Name]), Selected: selected[p.Name], Running: true}
			groups[p.Name] = g
		}
		g.Count++
		g.CPU += cpu
		g.MemMB += float64(usage.MemBytes) / 1048576
		if g.Exe == "" {
			g.Exe = p.Exe
		}
		if frozen[p.PID] {
			g.Suspended++
		}
	}
	sc.last = next
	out := make([]ProcGroup, 0, len(groups)+len(selected))
	for _, g := range groups {
		out = append(out, *g)
	}
	// apps that are ticked but not running right now stay visible so they can be unticked
	for name := range selected {
		if groups[name] == nil {
			out = append(out, ProcGroup{Name: name, Key: name, Selected: true, Caution: i18n.T(Caution[name])})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Running != out[j].Running {
			return out[i].Running
		}
		return out[i].MemMB > out[j].MemMB
	})
	return out
}
