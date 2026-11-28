//go:build windows

package winsys

import (
	"fmt"
	"gamebooster/internal/i18n"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/booster"
	"gamebooster/internal/config"
	"gamebooster/internal/proc"
	"gamebooster/internal/w32"
)

const (
	systemMemoryListInformation = 80
	memoryFlushModifiedList     = 3
	memoryPurgeStandbyList      = 4
	statusPrivilegeNotHeld      = 0xC0000061
	pageMB                      = 4096.0 / (1024 * 1024)
)

type memoryListInfo struct {
	ZeroPageCount             uintptr
	FreePageCount             uintptr
	ModifiedPageCount         uintptr
	ModifiedNoWritePageCount  uintptr
	BadPageCount              uintptr
	PageCountByPriority       [8]uintptr
	RepurposedPagesByPriority [8]uintptr
	ModifiedPageCountPageFile uintptr
}

var privOnce sync.Once

// EnablePrivilege turns on a privilege in our token.
func EnablePrivilege(name string) bool {
	var token windows.Token
	if windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token) != nil {
		return false
	}
	defer token.Close()
	var luid windows.LUID
	if windows.LookupPrivilegeValue(nil, w32.Str(name), &luid) != nil {
		return false
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	return windows.AdjustTokenPrivileges(token, false, &tp, 0, nil, nil) == nil
}

func ensurePrivileges() {
	privOnce.Do(func() {
		EnablePrivilege("SeProfileSingleProcessPrivilege")
		EnablePrivilege("SeIncreaseQuotaPrivilege")
		EnablePrivilege("SeDebugPrivilege")
	})
}

// MemStatus is shown on the RAM page.
type MemStatus struct {
	TotalMB     float64 `json:"total_mb"`
	AvailableMB float64 `json:"available_mb"`
	UsedMB      float64 `json:"used_mb"`
	Percent     float64 `json:"percent"`
	StandbyMB   float64 `json:"standby_mb"`
	FreeMB      float64 `json:"free_mb"`
	ModifiedMB  float64 `json:"modified_mb"`
	HasLists    bool    `json:"has_lists"`
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func globalMemory() memoryStatusEx {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	w32.GlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	return m
}

func memoryLists() (standby, free, modified float64, ok bool) {
	ensurePrivileges()
	var info memoryListInfo
	var ret uint32
	err := windows.NtQuerySystemInformation(systemMemoryListInformation, unsafe.Pointer(&info),
		uint32(unsafe.Sizeof(info)), &ret)
	if err != nil {
		return 0, 0, 0, false
	}
	var sb uintptr
	for _, v := range info.PageCountByPriority {
		sb += v
	}
	return float64(sb) * pageMB, float64(info.ZeroPageCount+info.FreePageCount) * pageMB,
		float64(info.ModifiedPageCount) * pageMB, true
}

// Memory returns the RAM status.
func Memory() MemStatus {
	g := globalMemory()
	s := MemStatus{
		TotalMB:     float64(g.TotalPhys) / 1048576,
		AvailableMB: float64(g.AvailPhys) / 1048576,
		Percent:     float64(g.MemoryLoad),
	}
	s.UsedMB = s.TotalMB - s.AvailableMB
	if sb, fr, md, ok := memoryLists(); ok {
		s.StandbyMB, s.FreeMB, s.ModifiedMB, s.HasLists = sb, fr, md, true
	}
	return s
}

func memoryCommand(cmd int32) (bool, string) {
	ensurePrivileges()
	err := windows.NtSetSystemInformation(systemMemoryListInformation, unsafe.Pointer(&cmd), uint32(unsafe.Sizeof(cmd)))
	if err == nil {
		return true, i18n.T("تم")
	}
	if st, ok := err.(windows.NTStatus); ok && uint32(st) == statusPrivilegeNotHeld {
		return false, i18n.T("يحتاج صلاحية المسؤول")
	}
	return false, fmt.Sprintf(i18n.T("فشل (%v)"), err)
}

// PurgeStandby empties the standby list (what ISLC / RAMMap do).
func PurgeStandby() (bool, string) { return memoryCommand(memoryPurgeStandbyList) }

// FlushModified writes the modified list to disk so it becomes standby.
func FlushModified() (bool, string) { return memoryCommand(memoryFlushModifiedList) }

// ShouldAutoPurge: big standby list AND little free memory.
func ShouldAutoPurge(standbyLimit, freeLimit float64) bool {
	sb, fr, _, ok := memoryLists()
	return ok && sb >= standbyLimit && fr < freeLimit
}

// FreeMemory frees RAM in the order that works: trim -> flush -> purge.
func FreeMemory(exclude map[uint32]bool, trim bool) booster.MemReport {
	before := globalMemory().AvailPhys
	trimmed := 0
	if trim {
		ensurePrivileges()
		for _, p := range proc.List() {
			if p.PID <= 4 || exclude[p.PID] || p.Session == 0 {
				continue
			}
			if proc.EmptyWorkingSet(p.PID) {
				trimmed++
			}
		}
	}
	FlushModified()
	ok, msg := PurgeStandby()
	time.Sleep(300 * time.Millisecond)
	after := globalMemory().AvailPhys
	r := booster.MemReport{OK: ok, Message: msg, Trimmed: trimmed}
	if after > before {
		r.FreedMB = float64(after-before) / 1048576
	}
	if _, fr, _, ok := memoryLists(); ok {
		r.FreeMB = fr
	}
	config.Logf(i18n.T("تفضية الرام: %s | تحرر تقريباً %.0f MB | برامج تم تقليصها: %d"), msg, r.FreedMB, trimmed)
	return r
}
