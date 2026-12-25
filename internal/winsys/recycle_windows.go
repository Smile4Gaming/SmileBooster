//go:build windows

package winsys

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shFileOperation = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")

type shFileOp struct {
	hwnd     uintptr
	fn       uint32
	from, to *uint16
	flags    uint16
	aborted  int32
	names    uintptr
	progress *uint16
}

// ToRecycleBin moves a file to the Recycle Bin, so it can be brought back.
func ToRecycleBin(path string) error {
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0) // the list of files ends with a second zero
	// 3 = delete; allow undo, no questions, no window, no error boxes; but Windows warns when it can't be brought back
	op := shFileOp{fn: 3, from: &from[0], flags: 0x40 | 0x10 | 0x4 | 0x400 | 0x4000}
	if r, _, _ := shFileOperation.Call(uintptr(unsafe.Pointer(&op))); r != 0 {
		return fmt.Errorf("recycle: %#x", r)
	}
	if op.aborted != 0 {
		return fmt.Errorf("recycle: stopped")
	}
	return nil
}
