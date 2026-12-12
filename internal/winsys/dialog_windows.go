//go:build windows

package winsys

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/w32"
)

var (
	comdlg32             = windows.NewLazySystemDLL("comdlg32.dll")
	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW = comdlg32.NewProc("GetSaveFileNameW")
)

// DesktopDir returns the current user's Desktop (or the home folder as a fallback).
func DesktopDir() string {
	if up := os.Getenv("USERPROFILE"); up != "" {
		d := filepath.Join(up, "Desktop")
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			return d
		}
		return up
	}
	home, _ := os.UserHomeDir()
	return home
}

// openFileNameW is OPENFILENAMEW (amd64). Field order matches the Win32 struct;
// lStructSize is set to the whole struct size at call time.
type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

// PickOpenFile shows the standard "open file" dialog and returns the chosen
// path. desc/pattern build the filter, e.g. ("ملف الإعدادات", "*.json").
func PickOpenFile(title, desc, pattern string) (string, bool) {
	return PickOpenFileIn(title, desc, pattern, DesktopDir())
}

// PickSaveFile shows the standard "save as" dialog, starting in dir with the
// suggested name; ext (".sbproj") is added when the name has none. Windows
// asks before a file is replaced.
func PickSaveFile(title, desc, pattern, ext, dir, name string) (string, bool) {
	var filt []uint16
	add := func(s string) {
		u, _ := windows.UTF16FromString(s)
		filt = append(filt, u...)
	}
	add(desc)
	add(pattern)
	filt = append(filt, 0)
	buf := make([]uint16, 2048)
	if u, err := windows.UTF16FromString(name); err == nil && len(u) < len(buf) {
		copy(buf, u)
	}
	var ofn openFileNameW
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.lpstrFilter = &filt[0]
	ofn.lpstrFile = &buf[0]
	ofn.nMaxFile = uint32(len(buf))
	if t, err := windows.UTF16PtrFromString(title); err == nil {
		ofn.lpstrTitle = t
	}
	if d, err := windows.UTF16PtrFromString(dir); err == nil && dir != "" {
		ofn.lpstrInitialDir = d
	}
	if e, err := windows.UTF16PtrFromString(strings.TrimPrefix(ext, ".")); err == nil && ext != "" {
		ofn.lpstrDefExt = e
	}
	const (
		ofnOverwritePrompt = 0x00000002
		ofnPathMustExist   = 0x00000800
		ofnNoChangeDir     = 0x00000008
		ofnExplorer        = 0x00080000
	)
	ofn.flags = ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir | ofnExplorer
	if r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

// PickOpenFiles shows the "open file" dialog where several files can be
// chosen at once, starting in dir.
func PickOpenFiles(title, desc, pattern, dir string) ([]string, bool) {
	var filt []uint16
	add := func(s string) {
		u, _ := windows.UTF16FromString(s)
		filt = append(filt, u...)
	}
	add(desc)
	add(pattern)
	filt = append(filt, 0)
	buf := make([]uint16, 64<<10)
	var ofn openFileNameW
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.lpstrFilter = &filt[0]
	ofn.lpstrFile = &buf[0]
	ofn.nMaxFile = uint32(len(buf))
	if t, err := windows.UTF16PtrFromString(title); err == nil {
		ofn.lpstrTitle = t
	}
	if d, err := windows.UTF16PtrFromString(dir); err == nil && dir != "" {
		ofn.lpstrInitialDir = d
	}
	const (
		ofnAllowMultiSelect = 0x00000200
		ofnFileMustExist    = 0x00001000
		ofnPathMustExist    = 0x00000800
		ofnNoChangeDir      = 0x00000008
		ofnExplorer         = 0x00080000
	)
	ofn.flags = ofnAllowMultiSelect | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnExplorer
	if r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
		return nil, false
	}
	return splitMulti(buf), true
}

// splitMulti reads the dialog's answer: one full path, or a folder followed
// by file names, each ending in a zero, the list in two.
func splitMulti(buf []uint16) []string {
	var parts []string
	start := 0
	for i := 0; i < len(buf); i++ {
		if buf[i] != 0 {
			continue
		}
		if i == start {
			break
		}
		parts = append(parts, syscall.UTF16ToString(buf[start:i]))
		start = i + 1
	}
	if len(parts) <= 1 {
		return parts
	}
	out := make([]string, 0, len(parts)-1)
	for _, f := range parts[1:] {
		out = append(out, parts[0]+`\`+f)
	}
	return out
}

// PickOpenFileIn is PickOpenFile starting in dir.
func PickOpenFileIn(title, desc, pattern, dir string) (string, bool) {
	// filter is a double-null-terminated UTF-16 string: desc \0 pattern \0 \0
	var filt []uint16
	add := func(s string) {
		u, _ := windows.UTF16FromString(s) // includes a trailing NUL
		filt = append(filt, u...)
	}
	add(desc)
	add(pattern)
	filt = append(filt, 0)

	buf := make([]uint16, 2048)
	var ofn openFileNameW
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.lpstrFilter = &filt[0]
	ofn.lpstrFile = &buf[0]
	ofn.nMaxFile = uint32(len(buf))
	if t, err := windows.UTF16PtrFromString(title); err == nil {
		ofn.lpstrTitle = t
	}
	if dir != "" {
		if d, err := windows.UTF16PtrFromString(dir); err == nil {
			ofn.lpstrInitialDir = d
		}
	}
	const (
		ofnFileMustExist = 0x00001000
		ofnPathMustExist = 0x00000800
		ofnNoChangeDir   = 0x00000008
		ofnExplorer      = 0x00080000
	)
	ofn.flags = ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnExplorer

	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false // cancelled or error
	}
	return syscall.UTF16ToString(buf), true
}

var (
	shell32Dlg                  = windows.NewLazySystemDLL("shell32.dll")
	procSHCreateItemFromParsing = shell32Dlg.NewProc("SHCreateItemFromParsingName")
	clsidFileOpenDialog         = windows.GUID{Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE, Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog          = windows.GUID{Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768, Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidIShellItem               = windows.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

// PickFolder shows the modern Windows folder picker (the same window as
// "Open" in Explorer) and returns the chosen folder.
func PickFolder(title, start string) (string, bool) {
	type result struct {
		path string
		ok   bool
	}
	ch := make(chan result, 1)
	go func() { // the dialog needs a single-threaded COM apartment of its own
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		_ = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
		defer windows.CoUninitialize()
		var dlg *comObject
		hr, _, _ := w32.CoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, 1,
			uintptr(unsafe.Pointer(&iidIFileOpenDialog)), uintptr(unsafe.Pointer(&dlg)))
		if hr != 0 || dlg == nil {
			ch <- result{}
			return
		}
		defer dlg.release()
		const fosPickFolders, fosForceFS, fosPathMustExist = 0x20, 0x40, 0x800
		var opts uint32
		dlg.call(10, uintptr(unsafe.Pointer(&opts)))                          // GetOptions
		dlg.call(9, uintptr(opts|fosPickFolders|fosForceFS|fosPathMustExist)) // SetOptions
		if title != "" {
			dlg.call(17, w32.StrPtr(title)) // SetTitle
		}
		if start != "" {
			var item *comObject
			if r, _, _ := procSHCreateItemFromParsing.Call(w32.StrPtr(start), 0, uintptr(unsafe.Pointer(&iidIShellItem)),
				uintptr(unsafe.Pointer(&item))); r == 0 && item != nil {
				dlg.call(12, uintptr(unsafe.Pointer(item))) // SetFolder
				item.release()
			}
		}
		if hr := dlg.call(3, 0); hr != 0 { // Show (cancelled = ERROR_CANCELLED)
			ch <- result{}
			return
		}
		var item *comObject
		if hr := dlg.call(20, uintptr(unsafe.Pointer(&item))); hr != 0 || item == nil { // GetResult
			ch <- result{}
			return
		}
		defer item.release()
		var p *uint16
		if hr := item.call(5, 0x80058000, uintptr(unsafe.Pointer(&p))); hr != 0 || p == nil { // GetDisplayName(SIGDN_FILESYSPATH)
			ch <- result{}
			return
		}
		path := windows.UTF16PtrToString(p)
		w32.CoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
		ch <- result{path, path != ""}
	}()
	r := <-ch
	return r.path, r.ok
}
