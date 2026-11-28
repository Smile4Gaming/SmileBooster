package booster

import (
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"sync"

	"gamebooster/internal/proc"
)

type frozen struct {
	Name       string `json:"name"`
	CreateTime int64  `json:"ct"`
}

// Suspender remembers exactly which processes we froze (PID + start time, so a
// re-used PID is never touched) and saves the list to disk, so a crash or a
// forced close can never leave apps frozen: the next start resumes them.
type Suspender struct {
	mu        sync.Mutex
	statePath string
	frozen    map[uint32]frozen
}

func NewSuspender(statePath string) *Suspender {
	return &Suspender{statePath: statePath, frozen: map[uint32]frozen{}}
}

func (s *Suspender) save() {
	if len(s.frozen) == 0 {
		_ = os.Remove(s.statePath)
		return
	}
	m := map[string]frozen{}
	for pid, f := range s.frozen {
		m[strconv.FormatUint(uint64(pid), 10)] = f
	}
	if data, err := json.Marshal(m); err == nil {
		_ = os.WriteFile(s.statePath, data, 0o644)
	}
}

// Recover resumes everything a previous run left frozen. Returns how many.
func (s *Suspender) Recover() int {
	data, err := os.ReadFile(s.statePath)
	if err != nil {
		return 0
	}
	m := map[string]frozen{}
	_ = json.Unmarshal(data, &m)
	s.mu.Lock()
	for k, f := range m {
		if pid, err := strconv.ParseUint(k, 10, 32); err == nil {
			s.frozen[uint32(pid)] = f
		}
	}
	s.mu.Unlock()
	return s.ResumeAll()
}

// PIDs currently frozen by us.
func (s *Suspender) PIDs() map[uint32]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[uint32]bool, len(s.frozen))
	for pid := range s.frozen {
		out[pid] = true
	}
	return out
}

// Count of processes frozen by us.
func (s *Suspender) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.frozen)
}

// SuspendNames freezes every process whose exe name is in names, except the
// excluded PIDs and protected programs. Returns (count, names that failed).
func (s *Suspender) SuspendNames(names map[string]bool, exclude map[uint32]bool, snap proc.Snapshot) (int, []string) {
	want := map[string]bool{}
	for n := range names {
		if n != "" && !IsProtected(n) {
			want[proc.Norm(n)] = true
		}
	}
	if len(want) == 0 {
		return 0, nil
	}
	if snap == nil {
		snap = proc.List()
	}
	self := proc.Self()
	s.mu.Lock()
	defer s.mu.Unlock()
	done := 0
	failedSet := map[string]bool{}
	for _, p := range snap {
		if !want[p.Name] || exclude[p.PID] || p.PID == self || p.PID <= 4 {
			continue
		}
		if _, already := s.frozen[p.PID]; already {
			continue
		}
		// make sure the PID still belongs to the same program
		if proc.Name(p.PID) != p.Name {
			continue
		}
		ct, err := proc.CreateTime(p.PID)
		if err != nil {
			continue
		}
		if err := proc.Suspend(p.PID); err != nil {
			failedSet[p.Name] = true
			continue
		}
		s.frozen[p.PID] = frozen{Name: p.Name, CreateTime: ct}
		done++
	}
	if done > 0 {
		s.save()
	}
	failed := make([]string, 0, len(failedSet))
	for n := range failedSet {
		failed = append(failed, n)
	}
	sort.Strings(failed)
	return done, failed
}

func resumeOne(pid uint32, f frozen) bool {
	ct, err := proc.CreateTime(pid)
	if err != nil {
		return false
	}
	if f.CreateTime != 0 && ct != f.CreateTime {
		return false // PID now belongs to a different process
	}
	return proc.Resume(pid) == nil
}

// ResumeNames resumes the processes with these names.
func (s *Suspender) ResumeNames(names map[string]bool) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for pid, f := range s.frozen {
		if names[f.Name] {
			if resumeOne(pid, f) {
				count++
			}
			delete(s.frozen, pid)
		}
	}
	s.save()
	return count
}

// ResumeAll resumes everything we froze.
func (s *Suspender) ResumeAll() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for pid, f := range s.frozen {
		if resumeOne(pid, f) {
			count++
		}
	}
	s.frozen = map[uint32]frozen{}
	s.save()
	return count
}

// ForgetDead drops processes that exited.
func (s *Suspender) ForgetDead() {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for pid, f := range s.frozen {
		if ct, err := proc.CreateTime(pid); err != nil || (f.CreateTime != 0 && ct != f.CreateTime) {
			delete(s.frozen, pid)
			changed = true
		}
	}
	if changed {
		s.save()
	}
}
