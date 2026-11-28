//go:build windows

package winsys

import "unsafe"

// SYSTEM_MEMORY_LIST_INFORMATION, MEMORYSTATUSEX and SHQUERYRBINFO (x64).
var (
	_ = [1]struct{}{}[unsafe.Sizeof(memoryListInfo{})-176]
	_ = [1]struct{}{}[unsafe.Sizeof(memoryStatusEx{})-64]
	_ = [1]struct{}{}[unsafe.Sizeof(shQueryRBInfo{})-24]
)
