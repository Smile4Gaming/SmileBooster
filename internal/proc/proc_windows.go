//go:build windows

package proc

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/w32"
)

const (
	processQueryLimited = 0x1000
	processQueryInfo    = 0x0400
	processSuspendRes   = 0x0800
	processSetInfo      = 0x0200
	processSetQuota     = 0x0100
	processVMRead       = 0x0010
)

type exeKey struct {
	pid uint32
	ct  int64
}

var (
	exeCacheMu sync.Mutex
	exeCache   = map[exeKey]string{}
)

func filetimeToInt(ft windows.Filetime) int64 {
	return int64(ft.HighDateTime)<<32 | int64(ft.LowDateTime)
}

// List returns every running process with name, parent, exe path, session and start time.
func List() Snapshot {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	out := make(Snapshot, 0, 256)
	seen := map[exeKey]bool{}
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		display := windows.UTF16ToString(entry.ExeFile[:])
		info := Info{
			PID:         entry.ProcessID,
			PPID:        entry.ParentProcessID,
			Name:        Norm(display),
			DisplayName: display,
		}
		if info.PID > 4 {
			if h, e := windows.OpenProcess(processQueryLimited, false, info.PID); e == nil {
				var c, x, k, u windows.Filetime
				if windows.GetProcessTimes(h, &c, &x, &k, &u) == nil {
					info.CreateTime = filetimeToInt(c)
				}
				key := exeKey{info.PID, info.CreateTime}
				exeCacheMu.Lock()
				exe, ok := exeCache[key]
				exeCacheMu.Unlock()
				if !ok {
					buf := make([]uint16, 1024)
					size := uint32(len(buf))
					if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) == nil {
						exe = windows.UTF16ToString(buf[:size])
					}
					exeCacheMu.Lock()
					exeCache[key] = exe
					exeCacheMu.Unlock()
				}
				seen[key] = true
				info.Exe = exe
				windows.CloseHandle(h)
			}
			var session uint32
			if windows.ProcessIdToSessionId(info.PID, &session) == nil {
				info.Session = session
			}
		}
		out = append(out, info)
	}
	// forget exe paths of processes that are gone
	exeCacheMu.Lock()
	for k := range exeCache {
		if !seen[k] {
			delete(exeCache, k)
		}
	}
	exeCacheMu.Unlock()
	return out
}

func open(pid uint32, access uint32) (windows.Handle, error) {
	return windows.OpenProcess(access, false, pid)
}

// CreateTime of a running process (0 if it is gone).
func CreateTime(pid uint32) (int64, error) {
	h, err := open(pid, processQueryLimited)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h)
	var c, x, k, u windows.Filetime
	if err := windows.GetProcessTimes(h, &c, &x, &k, &u); err != nil {
		return 0, err
	}
	return filetimeToInt(c), nil
}

// Name of a running process ("" if it is gone).
func Name(pid uint32) string {
	h, err := open(pid, processQueryLimited)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) != nil {
		return ""
	}
	path := windows.UTF16ToString(buf[:size])
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '\\' || path[i] == '/' {
			return Norm(path[i+1:])
		}
	}
	return Norm(path)
}

// Exists reports whether a process with this PID is running.
func Exists(pid uint32) bool {
	h, err := open(pid, processQueryLimited)
	if err != nil {
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer windows.CloseHandle(h)
	var code uint32
	if windows.GetExitCodeProcess(h, &code) != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}

func ntCall(p *windows.LazyProc, pid uint32) error {
	h, err := open(pid, processSuspendRes)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	r, _, _ := p.Call(uintptr(h))
	if r != 0 {
		return fmt.Errorf("NTSTATUS 0x%08X", uint32(r))
	}
	return nil
}

// Suspend freezes every thread of the process.
func Suspend(pid uint32) error { return ntCall(w32.NtSuspendProcess, pid) }

// Resume unfreezes a process frozen by Suspend.
func Resume(pid uint32) error { return ntCall(w32.NtResumeProcess, pid) }

type memCounters struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr // PROCESS_MEMORY_COUNTERS_EX
	PrivateWorkingSetSize      uintptr // PROCESS_MEMORY_COUNTERS_EX2
	SharedCommitUsage          uint64
}

// GetUsage returns memory (working set) and total CPU time of a process.
func GetUsage(pid uint32) (Usage, bool) {
	h, err := open(pid, processQueryLimited|processVMRead)
	if err != nil {
		h, err = open(pid, processQueryLimited)
		if err != nil {
			return Usage{}, false
		}
	}
	defer windows.CloseHandle(h)
	var u Usage
	var mc memCounters
	mc.Cb = uint32(unsafe.Sizeof(mc))
	if r, _, _ := w32.K32GetProcessMemInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&mc)), uintptr(mc.Cb)); r != 0 {
		u.MemBytes = uint64(mc.WorkingSetSize)
		u.PrivateBytes = uint64(mc.PrivateWorkingSetSize)
	} else {
		// older Windows: no private working set, so use the private bytes
		mc = memCounters{}
		mc.Cb = uint32(unsafe.Offsetof(mc.PrivateWorkingSetSize))
		if r, _, _ := w32.K32GetProcessMemInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&mc)), uintptr(mc.Cb)); r != 0 {
			u.MemBytes = uint64(mc.WorkingSetSize)
			u.PrivateBytes = uint64(mc.PrivateUsage)
		}
	}
	if u.PrivateBytes == 0 {
		u.PrivateBytes = u.MemBytes
	}
	var c, x, k, us windows.Filetime
	if windows.GetProcessTimes(h, &c, &x, &k, &us) == nil {
		u.CPUTime = filetimeToInt(k) + filetimeToInt(us)
	}
	return u, true
}

// SetHighPriority raises a process to HIGH_PRIORITY_CLASS.
func SetHighPriority(pid uint32) error {
	h, err := open(pid, processSetInfo)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.SetPriorityClass(h, windows.HIGH_PRIORITY_CLASS)
}

// LowerIfNormal moves a process from normal to below-normal priority and says
// whether it did (processes the owner set to another priority are left alone).
func LowerIfNormal(pid uint32) bool {
	h, err := open(pid, processSetInfo|processQueryInfo)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	if c, err := windows.GetPriorityClass(h); err != nil || c != windows.NORMAL_PRIORITY_CLASS {
		return false
	}
	return windows.SetPriorityClass(h, windows.BELOW_NORMAL_PRIORITY_CLASS) == nil
}

// RestoreIfLowered puts a process we lowered back to normal priority (unless
// something else changed it since).
func RestoreIfLowered(pid uint32) {
	h, err := open(pid, processSetInfo|processQueryInfo)
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	if c, err := windows.GetPriorityClass(h); err == nil && c == windows.BELOW_NORMAL_PRIORITY_CLASS {
		_ = windows.SetPriorityClass(h, windows.NORMAL_PRIORITY_CLASS)
	}
}

// EmptyWorkingSet trims a process's memory (its pages move to the standby list).
func EmptyWorkingSet(pid uint32) bool {
	h, err := open(pid, processQueryInfo|processSetQuota)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	r, _, _ := w32.K32EmptyWorkingSet.Call(uintptr(h))
	return r != 0
}

// Self is our own PID.
func Self() uint32 { return windows.GetCurrentProcessId() }

// TimeUnitsPerSecond for CPUTime values.
const TimeUnitsPerSecond = 10_000_000
