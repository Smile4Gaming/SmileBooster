//go:build windows

package winsys

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/sysdir"
)

// Files that run as administrator must not sit where any program of the user
// can change them. They are kept in the "data" folder next to the installed
// program (Program Files), which only administrators can write to.

var protectedRoot = sync.OnceValue(func() string {
	exe := ExePath()
	if !IsAdmin() || !InProtectedFolder(exe) {
		return ""
	}
	root := filepath.Join(filepath.Dir(exe), "data")
	if os.MkdirAll(root, 0o755) != nil || ProtectDir(root) != nil {
		return ""
	}
	return root
})

// SafeDir makes and returns a folder that only administrators can write to.
// ok is false when this copy isn't installed or doesn't run as administrator;
// then nothing it starts has administrator rights by itself either.
func SafeDir(sub string) (dir string, ok bool) {
	root := protectedRoot()
	if root == "" {
		return "", false
	}
	dir = filepath.Join(root, sub)
	if os.MkdirAll(dir, 0o755) != nil {
		return "", false
	}
	return dir, true
}

// ProtectDir lets only administrators and Windows change a folder and what is
// in it. The current user can read it; other users of the PC can't.
func ProtectDir(dir string) error {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	// OW: whoever owns a file in it gets no right to change its permissions
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;OW)(A;OICI;0x1200a9;;;" + u.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// LockedTemp writes data to a new file in a new temporary folder and keeps it
// open so no other program can change, replace or delete it until release.
func LockedTemp(name string, data []byte) (path string, release func(), err error) {
	dir, err := os.MkdirTemp("", "smilebooster-")
	if err != nil {
		return "", nil, err
	}
	path = filepath.Join(dir, name)
	fail := func(err error) (string, func(), error) { _ = os.RemoveAll(dir); return "", nil, err }
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fail(err)
	}
	unlock, err := LockFile(path, func(b []byte) bool { return bytes.Equal(b, data) })
	if err != nil {
		return fail(err)
	}
	return path, func() { unlock(); _ = os.RemoveAll(dir) }, nil
}

// LockFile keeps a file open so other programs can only read it, then checks
// what is in it: after a good check nothing can be put in its place.
func LockFile(path string, check func([]byte) bool) (unlock func(), err error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	var b bytes.Buffer
	if _, err := b.ReadFrom(f); err != nil {
		f.Close()
		return nil, err
	}
	if !check(b.Bytes()) {
		f.Close()
		return nil, errors.New("the file changed before it was used")
	}
	return func() { f.Close() }, nil
}

var (
	createProcessWithToken = windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateProcessWithTokenW")
	getShellWindow         = windows.NewLazySystemDLL("user32.dll").NewProc("GetShellWindow")
)

// StartAsUser starts a program with the user's normal rights, even when this
// program runs as administrator. It returns an error when that isn't
// possible; the caller then decides what to do.
func StartAsUser(exe string, args []string, dir string) error {
	line := windows.EscapeArg(exe)
	for _, a := range args {
		line += " " + windows.EscapeArg(a)
	}
	return StartLineAsUser(exe, line, dir)
}

// StartLineAsUser is StartAsUser for a ready command line.
func StartLineAsUser(exe, line, dir string) error {
	hwnd, _, _ := getShellWindow.Call()
	if hwnd == 0 {
		return errors.New("no desktop")
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid); err != nil || pid == 0 {
		return errors.New("no desktop program")
	}
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(p)
	var tok, dup windows.Token
	if err := windows.OpenProcessToken(p, windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer tok.Close()
	// another account's desktop has other folders and settings: not the same user
	mine, err1 := windows.GetCurrentProcessToken().GetTokenUser()
	theirs, err2 := tok.GetTokenUser()
	if err1 != nil || err2 != nil || !mine.User.Sid.Equals(theirs.User.Sid) {
		return errors.New("the desktop belongs to another account")
	}
	const access = windows.TOKEN_ASSIGN_PRIMARY | windows.TOKEN_DUPLICATE | windows.TOKEN_QUERY | windows.TOKEN_ADJUST_DEFAULT | windows.TOKEN_ADJUST_SESSIONID
	if err := windows.DuplicateTokenEx(tok, access, nil, windows.SecurityImpersonation, windows.TokenPrimary, &dup); err != nil {
		return err
	}
	defer dup.Close()
	exe16, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	line16, err := windows.UTF16FromString(line)
	if err != nil {
		return err
	}
	var dir16 *uint16
	if dir != "" {
		if dir16, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	si := windows.StartupInfo{}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	r, _, e := createProcessWithToken.Call(uintptr(dup), 0, uintptr(unsafe.Pointer(exe16)), uintptr(unsafe.Pointer(&line16[0])),
		windows.CREATE_UNICODE_ENVIRONMENT, 0, uintptr(unsafe.Pointer(dir16)), uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	if r == 0 {
		if e == nil || e == syscall.Errno(0) {
			e = errors.New("CreateProcessWithToken failed")
		}
		return e
	}
	windows.CloseHandle(pi.Thread)
	windows.CloseHandle(pi.Process)
	return nil
}

// openAsUser opens a link, file or folder with the user's normal rights, so a
// browser this program opens doesn't run as administrator.
func openAsUser(target string) bool {
	if !IsAdmin() || target == "" || strings.ContainsAny(target, "\"\r\n") {
		return false
	}
	exe := filepath.Join(sysdir.System(), "rundll32.exe")
	return StartLineAsUser(exe, `"`+exe+`" url.dll,FileProtocolHandler `+target, "") == nil
}
