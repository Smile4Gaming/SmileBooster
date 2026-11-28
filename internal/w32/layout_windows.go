//go:build windows

package w32

import "unsafe"

// Compile-time checks that the Go structs match the Win32 x64 layouts.
// A wrong size makes the build fail ("index out of range").
var (
	_ = [1]struct{}{}[unsafe.Sizeof(Msg{})-48]
	_ = [1]struct{}{}[unsafe.Sizeof(WndClassEx{})-80]
	_ = [1]struct{}{}[unsafe.Sizeof(PaintStruct{})-72]
	_ = [1]struct{}{}[unsafe.Sizeof(MonitorInfo{})-40]
	_ = [1]struct{}{}[unsafe.Sizeof(Rect{})-16]
	_ = [1]struct{}{}[unsafe.Sizeof(Point{})-8]
)
