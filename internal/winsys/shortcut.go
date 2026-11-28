//go:build windows

package winsys

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/w32"
)

var (
	clsidShellLink  = windows.GUID{Data1: 0x00021401, Data2: 0, Data3: 0, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW  = windows.GUID{Data1: 0x000214F9, Data2: 0, Data3: 0, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistFile = windows.GUID{Data1: 0x0000010B, Data2: 0, Data3: 0, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

type comObject struct{ vtbl *[32]uintptr }

func (o *comObject) call(index int, args ...uintptr) uintptr {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	r, _, _ := syscall.SyscallN(o.vtbl[index], all...)
	return r
}

func (o *comObject) release() { o.call(2) }

// CreateShortcut writes a .lnk file (IShellLinkW + IPersistFile).
func CreateShortcut(lnkPath, target, args, workDir, iconPath, description string) error {
	_ = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	var link *comObject
	hr, _, _ := w32.CoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if hr != 0 || link == nil {
		return fmt.Errorf("CoCreateInstance 0x%08X", uint32(hr))
	}
	defer link.release()
	// IShellLinkW vtable: 7 SetDescription, 9 SetWorkingDirectory, 11 SetArguments, 17 SetIconLocation, 20 SetPath
	link.call(20, w32.StrPtr(target))
	if args != "" {
		link.call(11, w32.StrPtr(args))
	}
	if workDir != "" {
		link.call(9, w32.StrPtr(workDir))
	}
	if description != "" {
		link.call(7, w32.StrPtr(description))
	}
	if iconPath != "" {
		link.call(17, w32.StrPtr(iconPath), 0)
	}
	var file *comObject
	if hr := link.call(0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&file))); hr != 0 || file == nil {
		return fmt.Errorf("QueryInterface IPersistFile 0x%08X", uint32(hr))
	}
	defer file.release()
	// IPersistFile vtable: 6 Save(pszFileName, fRemember)
	if hr := file.call(6, w32.StrPtr(lnkPath), 1); hr != 0 {
		return fmt.Errorf("IPersistFile.Save 0x%08X", uint32(hr))
	}
	return nil
}
