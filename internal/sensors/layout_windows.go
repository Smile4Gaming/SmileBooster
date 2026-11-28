//go:build windows

package sensors

import "unsafe"

// D3DKMT and PDH structures (x64).
var (
	_ = [1]struct{}{}[unsafe.Sizeof(d3dkmtAdapterInfo{})-20]
	_ = [1]struct{}{}[unsafe.Sizeof(d3dkmtEnumAdapters2{})-16]
	_ = [1]struct{}{}[unsafe.Sizeof(d3dkmtQueryAdapterInfo{})-24]
	_ = [1]struct{}{}[unsafe.Sizeof(d3dkmtAdapterPerfData{})-64]
	_ = [1]struct{}{}[unsafe.Sizeof(pdhItem{})-24]
)
