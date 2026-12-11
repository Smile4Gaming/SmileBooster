// Package proc lists processes and freezes / unfreezes them.
//
// On Windows freezing uses NtSuspendProcess / NtResumeProcess (every thread is
// paused, the program keeps its memory and state). Other systems use
// SIGSTOP / SIGCONT, which is only used for running the tests.
package proc

import (
	"sort"
	"strings"
)

// Info describes one running process.
type Info struct {
	PID         uint32
	PPID        uint32
	Name        string // lowercase exe name, e.g. "chrome.exe"
	DisplayName string // original spelling
	Exe         string // full path when readable
	Session     uint32 // Windows session (0 = services)
	CreateTime  int64  // start time, used to detect PID re-use
}

// Usage is the memory/CPU footprint of a process.
type Usage struct {
	MemBytes     uint64 // working set
	PrivateBytes uint64 // private working set (what Task Manager shows as memory)
	CPUTime      int64  // total CPU time in 100ns units
}

// Norm lowercases and trims a process name.
func Norm(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// Snapshot is a list of processes taken at one moment.
type Snapshot []Info

// ByPID indexes a snapshot.
func (s Snapshot) ByPID() map[uint32]Info {
	m := make(map[uint32]Info, len(s))
	for _, p := range s {
		m[p.PID] = p
	}
	return m
}

// Ancestors returns the parent chain of pid. A parent is only trusted if it
// started before the child (otherwise the PID was re-used by another program).
func (s Snapshot) Ancestors(pid uint32) []uint32 {
	idx := s.ByPID()
	var out []uint32
	seen := map[uint32]bool{pid: true}
	cur, ok := idx[pid]
	for ok {
		parent, found := idx[cur.PPID]
		if !found || seen[parent.PID] || parent.PID == 0 {
			break
		}
		if parent.CreateTime != 0 && cur.CreateTime != 0 && parent.CreateTime > cur.CreateTime {
			break
		}
		out = append(out, parent.PID)
		seen[parent.PID] = true
		cur = parent
	}
	return out
}

// Descendants returns all children, grandchildren, ... of pid.
func (s Snapshot) Descendants(pid uint32) []uint32 {
	children := map[uint32][]Info{}
	idx := s.ByPID()
	for _, p := range s {
		if p.PPID != p.PID {
			children[p.PPID] = append(children[p.PPID], p)
		}
	}
	var out []uint32
	seen := map[uint32]bool{pid: true}
	queue := []uint32{pid}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		parent := idx[cur]
		for _, c := range children[cur] {
			if seen[c.PID] {
				continue
			}
			if parent.CreateTime != 0 && c.CreateTime != 0 && c.CreateTime < parent.CreateTime {
				continue // PID re-use
			}
			seen[c.PID] = true
			out = append(out, c.PID)
			queue = append(queue, c.PID)
		}
	}
	return out
}

// Tree returns pids plus all their ancestors and descendants.
func (s Snapshot) Tree(pids []uint32) map[uint32]bool {
	out := map[uint32]bool{}
	for _, pid := range pids {
		out[pid] = true
		for _, a := range s.Ancestors(pid) {
			out[a] = true
		}
		for _, d := range s.Descendants(pid) {
			out[d] = true
		}
	}
	return out
}

// SortedPIDs returns the keys of a pid set in order.
func SortedPIDs(m map[uint32]bool) []uint32 {
	out := make([]uint32, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
