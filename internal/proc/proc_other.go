//go:build !windows

package proc

// Non-Windows implementation, only used to run the tests with real processes
// (SIGSTOP/SIGCONT behave like NtSuspendProcess/NtResumeProcess).

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func readStat(pid uint32) (ppid uint32, start int64, cpu int64, ok bool) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(int(pid)) + "/stat")
	if err != nil {
		return 0, 0, 0, false
	}
	s := string(data)
	end := strings.LastIndexByte(s, ')')
	if end < 0 {
		return 0, 0, 0, false
	}
	fields := strings.Fields(s[end+2:])
	if len(fields) < 20 || fields[0] == "Z" || fields[0] == "X" {
		return 0, 0, 0, false // zombie: already exited
	}
	p, _ := strconv.ParseUint(fields[1], 10, 32)
	ut, _ := strconv.ParseInt(fields[11], 10, 64)
	st, _ := strconv.ParseInt(fields[12], 10, 64)
	start, _ = strconv.ParseInt(fields[19], 10, 64)
	return uint32(p), start, (ut + st) * 100000, true // clock ticks (100Hz) -> 100ns units
}

func comm(pid uint32) string {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(int(pid)) + "/comm")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// List returns all processes.
func List() Snapshot {
	entries, _ := os.ReadDir("/proc")
	out := Snapshot{}
	for _, e := range entries {
		n, err := strconv.ParseUint(e.Name(), 10, 32)
		if err != nil {
			continue
		}
		pid := uint32(n)
		ppid, start, _, ok := readStat(pid)
		if !ok {
			continue
		}
		name := comm(pid)
		exe, _ := os.Readlink("/proc/" + e.Name() + "/exe")
		if exe != "" {
			name = filepath.Base(exe)
		}
		out = append(out, Info{PID: pid, PPID: ppid, Name: Norm(name), DisplayName: name,
			Exe: exe, Session: 1, CreateTime: start})
	}
	return out
}

func CreateTime(pid uint32) (int64, error) {
	_, start, _, ok := readStat(pid)
	if !ok {
		return 0, os.ErrNotExist
	}
	return start, nil
}

func Name(pid uint32) string {
	exe, err := os.Readlink("/proc/" + strconv.Itoa(int(pid)) + "/exe")
	if err == nil {
		return Norm(filepath.Base(exe))
	}
	return Norm(comm(pid))
}

func Exists(pid uint32) bool {
	_, _, _, ok := readStat(pid)
	return ok
}

func Suspend(pid uint32) error { return syscall.Kill(int(pid), syscall.SIGSTOP) }
func Resume(pid uint32) error  { return syscall.Kill(int(pid), syscall.SIGCONT) }

func GetUsage(pid uint32) (Usage, bool) {
	_, _, cpu, ok := readStat(pid)
	if !ok {
		return Usage{}, false
	}
	var u Usage
	u.CPUTime = cpu
	if data, err := os.ReadFile("/proc/" + strconv.Itoa(int(pid)) + "/statm"); err == nil {
		f := strings.Fields(string(data))
		if len(f) > 1 {
			pages, _ := strconv.ParseUint(f[1], 10, 64)
			u.MemBytes = pages * 4096
		}
	}
	return u, true
}

func SetHighPriority(pid uint32) error { return nil }
func LowerIfNormal(pid uint32) bool    { return false }
func RestoreIfLowered(pid uint32)      {}
func EmptyWorkingSet(pid uint32) bool  { return false }
func Self() uint32                     { return uint32(os.Getpid()) }

const TimeUnitsPerSecond = 10_000_000

// State returns the Linux process state letter (used by tests).
func State(pid uint32) string {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(int(pid)) + "/stat")
	if err != nil {
		return ""
	}
	s := string(data)
	end := strings.LastIndexByte(s, ')')
	if end < 0 || end+2 >= len(s) {
		return ""
	}
	return s[end+2 : end+3]
}
