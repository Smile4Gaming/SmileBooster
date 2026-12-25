//go:build windows

// Package winsys wraps the Windows features the program uses: admin rights,
// memory lists, power plans, windows, recycle bin, PowerShell, tasks, hotkeys.
package winsys

import (
	"fmt"
	"gamebooster/internal/i18n"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"gamebooster/internal/w32"
)

const createNoWindow = 0x08000000

// ---------------------------------------------------------------- admin

// IsAdmin reports whether we run elevated.
func IsAdmin() bool {
	r, _, _ := w32.IsUserAnAdmin.Call()
	return r != 0
}

// ExePath of the running program.
func ExePath() string {
	p, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}
	return p
}

// RelaunchAsAdmin starts an elevated copy with the given args (UAC prompt).
func RelaunchAsAdmin(args []string) bool {
	params := strings.Join(quoteAll(args), " ")
	r, _, _ := w32.ShellExecuteW.Call(0, w32.StrPtr("runas"), w32.StrPtr(ExePath()),
		w32.StrPtr(params), w32.StrPtr(filepath.Dir(ExePath())), w32.SW_SHOWNORMAL)
	return r > 32
}

func quoteAll(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = syscall.EscapeArg(a)
	}
	return out
}

// RunHidden runs a command without showing a console window.
func RunHidden(timeout time.Duration, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	done := make(chan struct{})
	var out []byte
	var err error
	go func() {
		out, err = cmd.CombinedOutput()
		close(done)
	}()
	select {
	case <-done:
		return out, err
	case <-time.After(timeout):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return nil, fmt.Errorf("timeout")
	}
}

// HasBattery is true on laptops.
func HasBattery() bool {
	var st struct {
		ACLineStatus        byte
		BatteryFlag         byte
		BatteryLifePercent  byte
		SystemStatusFlag    byte
		BatteryLifeTime     uint32
		BatteryFullLifeTime uint32
	}
	r, _, _ := w32.GetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&st)))
	if r == 0 {
		return false
	}
	return st.BatteryFlag != 128 && st.BatteryFlag != 255 // 128 = no system battery
}

// ---------------------------------------------------------------- single instance & signals

const (
	mutexName = `Local\SmileBooster.Single`
	showEvent = `Local\SmileBooster.Show`
	QuitEvent = `Local\SmileBooster.Quit`
	// LegacyQuitEvent closes the old "Game Booster" when Smile Booster is installed over it.
	LegacyQuitEvent = `Local\GameBooster.Quit`
)

// SingleInstance returns false (and asks the running copy to show itself) if
// another copy is already running.
func SingleInstance() (bool, windows.Handle) {
	h, err := windows.CreateMutex(nil, false, w32.Str(mutexName))
	if err == windows.ERROR_ALREADY_EXISTS || err == windows.ERROR_ACCESS_DENIED {
		if e, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, w32.Str(showEvent)); err == nil {
			_ = windows.SetEvent(e)
			windows.CloseHandle(e)
		}
		if h != 0 {
			windows.CloseHandle(h)
		}
		return false, 0
	}
	return true, h
}

// WaitSignals calls onShow / onQuit when another process signals us
// (a second launch, or the uninstaller asking us to close).
func WaitSignals(onShow, onQuit func()) {
	show, err1 := windows.CreateEvent(nil, 0, 0, w32.Str(showEvent))
	quit, err2 := windows.CreateEvent(nil, 1, 0, w32.Str(QuitEvent))
	if err1 != nil || err2 != nil {
		return
	}
	go func() {
		handles := []windows.Handle{show, quit}
		for {
			r, err := windows.WaitForMultipleObjects(handles, false, windows.INFINITE)
			if err != nil {
				return
			}
			switch r {
			case windows.WAIT_OBJECT_0:
				onShow()
			case windows.WAIT_OBJECT_0 + 1:
				onQuit()
				return
			}
		}
	}()
}

// SignalQuit asks a running Smile Booster (and an old Game Booster) to close.
func SignalQuit() bool {
	ok := false
	for _, name := range []string{QuitEvent, LegacyQuitEvent} {
		e, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, w32.Str(name))
		if err != nil {
			continue
		}
		ok = windows.SetEvent(e) == nil || ok
		windows.CloseHandle(e)
	}
	return ok
}

// ---------------------------------------------------------------- power plans

var guidRe = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

// HighPerformanceGUID is Windows' built-in "High performance" plan.
const HighPerformanceGUID = "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c"

func powercfg(args ...string) string {
	out, err := RunHidden(15*time.Second, "powercfg", args...)
	if err != nil && len(out) == 0 {
		return ""
	}
	return string(out) // only the ASCII GUIDs are used
}

// PowerActive returns the GUID of the active power plan.
func PowerActive() string {
	return strings.ToLower(guidRe.FindString(powercfg("/getactivescheme")))
}

// PowerSet activates a power plan.
func PowerSet(guid string) bool {
	if guid == "" {
		return false
	}
	_, err := RunHidden(15*time.Second, "powercfg", "/setactive", guid)
	return err == nil
}

// PowerEnsureHigh returns a High performance plan, creating it once if Windows hid it.
func PowerEnsureHigh(known string) string {
	list := strings.ToLower(powercfg("/list"))
	if strings.Contains(list, HighPerformanceGUID) {
		return HighPerformanceGUID
	}
	if known != "" && strings.Contains(list, strings.ToLower(known)) {
		return strings.ToLower(known)
	}
	return strings.ToLower(guidRe.FindString(powercfg("-duplicatescheme", HighPerformanceGUID)))
}

// ---------------------------------------------------------------- PawnIO

// PawnIOVersion returns the installed PawnIO version ("" if missing).
func PawnIOVersion() string {
	for _, access := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE,
			`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\PawnIO`, registry.QUERY_VALUE|access)
		if err != nil {
			continue
		}
		v, _, err := k.GetStringValue("DisplayVersion")
		k.Close()
		if err == nil && v != "" {
			return v
		}
	}
	return ""
}

// ---------------------------------------------------------------- shell helpers

// OpenURL opens a link or a folder with the default program.
func OpenURL(target string) {
	if openAsUser(target) {
		return
	}
	w32.ShellExecuteW.Call(0, w32.StrPtr("open"), w32.StrPtr(target), 0, 0, w32.SW_SHOWNORMAL)
}

// RunAsAdmin starts a program with admin rights (there is no prompt when this
// program already has them).
func RunAsAdmin(exe, args string) bool {
	r, _, _ := w32.ShellExecuteW.Call(0, w32.StrPtr("runas"), w32.StrPtr(exe), w32.StrPtr(args), 0, w32.SW_SHOWNORMAL)
	return r > 32
}

// OpenPowerShell opens a PowerShell window (optionally as admin) running command.
func OpenPowerShell(admin bool, command string) bool {
	verb := "open"
	if admin {
		verb = "runas"
	}
	params := "-NoExit -NoLogo"
	if command != "" {
		params += " -Command " + syscall.EscapeArg(command)
	}
	home, _ := os.UserHomeDir()
	r, _, _ := w32.ShellExecuteW.Call(0, w32.StrPtr(verb), w32.StrPtr("powershell.exe"),
		w32.StrPtr(params), w32.StrPtr(home), w32.SW_SHOWNORMAL)
	return r > 32
}

var logWindow *exec.Cmd

// ShowLogPowerShell opens (or closes) a PowerShell window that follows the log live.
func ShowLogPowerShell(show bool, logPath string) {
	if !show {
		if logWindow != nil && logWindow.Process != nil {
			_ = logWindow.Process.Kill()
		}
		logWindow = nil
		return
	}
	if logWindow != nil && logWindow.ProcessState == nil {
		return // already open
	}
	script := i18n.T("$Host.UI.RawUI.WindowTitle = 'Smile Booster - السجل'; [Console]::OutputEncoding = [Text.Encoding]::UTF8; ") +
		"Get-Content -Path " + psQuote(logPath) + " -Encoding UTF8 -Tail 40 -Wait"
	cmd := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000010} // CREATE_NEW_CONSOLE
	if cmd.Start() == nil {
		logWindow = cmd
		go func(c *exec.Cmd) { _ = c.Wait() }(cmd)
	}
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// ---------------------------------------------------------------- recycle bin

type shQueryRBInfo struct {
	Size     uint32
	_        uint32
	Bytes    int64
	NumItems int64
}

// RecycleBinSize returns bytes and items in the recycle bins of all drives.
func RecycleBinSize() (int64, int) {
	var info shQueryRBInfo
	info.Size = uint32(unsafe.Sizeof(info))
	r, _, _ := w32.SHQueryRecycleBinW.Call(0, uintptr(unsafe.Pointer(&info)))
	if r != 0 {
		return 0, 0
	}
	return info.Bytes, int(info.NumItems)
}

// EmptyRecycleBin empties every recycle bin without Windows' own prompt
// (the app asks the user first).
func EmptyRecycleBin() bool {
	r, _, _ := w32.SHEmptyRecycleBinW.Call(0, 0, 0x1|0x2|0x4)
	return r == 0 || uint32(r) == 0x8000FFFF
}

// ---------------------------------------------------------------- full-screen / windows

const (
	qunsBusy       = 2
	qunsD3DFull    = 3
	gwOwner        = 4
	monitorNearest = 2
)

// NotificationState wraps SHQueryUserNotificationState.
func NotificationState() int {
	var st int32
	r, _, _ := w32.SHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&st)))
	if r != 0 {
		return 5
	}
	return int(st)
}

func windowPID(hwnd uintptr) uint32 {
	var pid uint32
	w32.GetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

// FullscreenPID returns the PID of the foreground app if it covers its whole monitor.
func FullscreenPID() uint32 {
	hwnd, _, _ := w32.GetForegroundWindow.Call()
	if hwnd == 0 {
		return 0
	}
	desk, _, _ := w32.GetDesktopWindow.Call()
	shell, _, _ := w32.GetShellWindow.Call()
	if hwnd == desk || hwnd == shell {
		return 0
	}
	var rc w32.Rect
	if r, _, _ := w32.GetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); r == 0 {
		return 0
	}
	mon, _, _ := w32.MonitorFromWindow.Call(hwnd, monitorNearest)
	var mi w32.MonitorInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	if r, _, _ := w32.GetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return 0
	}
	m := mi.Monitor
	covers := rc.Left <= m.Left && rc.Top <= m.Top && rc.Right >= m.Right && rc.Bottom >= m.Bottom
	st := NotificationState()
	if covers || st == qunsBusy || st == qunsD3DFull {
		return windowPID(hwnd)
	}
	return 0
}

var enumResult map[uint32]bool
var enumMinW, enumMinH int32
var enumCallback = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
	if v, _, _ := w32.IsWindowVisible.Call(hwnd); v == 0 {
		return 1
	}
	if ic, _, _ := w32.IsIconic.Call(hwnd); ic != 0 {
		return 1
	}
	if owner, _, _ := w32.GetWindow.Call(hwnd, gwOwner); owner != 0 {
		return 1
	}
	var rc w32.Rect
	if r, _, _ := w32.GetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); r != 0 {
		if rc.Right-rc.Left >= enumMinW && rc.Bottom-rc.Top >= enumMinH {
			enumResult[windowPID(hwnd)] = true
		}
	}
	return 1
})

var enumLock = make(chan struct{}, 1)

// VisibleWindowPIDs returns PIDs owning a visible, non-minimized main window.
func VisibleWindowPIDs() map[uint32]bool { return visibleWindowPIDs(400, 300) }

// WindowedApps is used by "add a game from open apps" (smaller windows allowed).
func WindowedAppPIDs() map[uint32]bool { return visibleWindowPIDs(200, 150) }

func visibleWindowPIDs(minW, minH int32) map[uint32]bool {
	enumLock <- struct{}{}
	defer func() { <-enumLock }()
	enumResult = map[uint32]bool{}
	enumMinW, enumMinH = minW, minH
	w32.EnumWindows.Call(enumCallback, 0)
	out := enumResult
	enumResult = nil
	return out
}

// DisplayAdapters lists the graphics cards (each name once). Windows lists
// one entry per screen output, so a card can show up several times.
func DisplayAdapters() []string {
	type displayDevice struct {
		Cb           uint32
		DeviceName   [32]uint16
		DeviceString [128]uint16
		StateFlags   uint32
		DeviceID     [128]uint16
		DeviceKey    [128]uint16
	}
	var out []string
	seen := map[string]bool{}
	for i := uint32(0); i < 32; i++ {
		var dd displayDevice
		dd.Cb = uint32(unsafe.Sizeof(dd))
		r, _, _ := w32.EnumDisplayDevicesW.Call(0, uintptr(i), uintptr(unsafe.Pointer(&dd)), 0)
		if r == 0 {
			break
		}
		name := strings.TrimSpace(windows.UTF16ToString(dd.DeviceString[:]))
		low := strings.ToLower(name)
		if name == "" || strings.Contains(low, "basic") || strings.Contains(low, "remote") || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// DisplayAdapterName returns the main graphics card: a gaming card wins over
// the graphics built into the processor.
func DisplayAdapterName() string { return BestAdapter(DisplayAdapters()) }

// CPUName reads the processor name from the registry.
func CPUName() (name, vendor, identifier string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return "", "", ""
	}
	defer k.Close()
	name, _, _ = k.GetStringValue("ProcessorNameString")
	vendor, _, _ = k.GetStringValue("VendorIdentifier")
	identifier, _, _ = k.GetStringValue("Identifier")
	return strings.TrimSpace(name), vendor, identifier
}
