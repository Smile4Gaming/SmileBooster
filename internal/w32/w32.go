//go:build windows

// Package w32 holds the raw Windows API entry points used across the program.
package w32

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	Kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	User32   = windows.NewLazySystemDLL("user32.dll")
	Gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	Shell32  = windows.NewLazySystemDLL("shell32.dll")
	Ntdll    = windows.NewLazySystemDLL("ntdll.dll")
	Advapi32 = windows.NewLazySystemDLL("advapi32.dll")
	Ole32    = windows.NewLazySystemDLL("ole32.dll")
	Comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	Dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	Pdh      = windows.NewLazySystemDLL("pdh.dll")
	UxTheme  = windows.NewLazySystemDLL("uxtheme.dll")

	// kernel32
	GetSystemTimes        = Kernel32.NewProc("GetSystemTimes")
	GlobalMemoryStatusEx  = Kernel32.NewProc("GlobalMemoryStatusEx")
	K32GetProcessMemInfo  = Kernel32.NewProc("K32GetProcessMemoryInfo")
	K32EmptyWorkingSet    = Kernel32.NewProc("K32EmptyWorkingSet")
	SetThreadAffinityMask = Kernel32.NewProc("SetThreadAffinityMask")
	GetConsoleWindow      = Kernel32.NewProc("GetConsoleWindow")
	GetSystemPowerStatus  = Kernel32.NewProc("GetSystemPowerStatus")
	MoveFileExW           = Kernel32.NewProc("MoveFileExW")
	GetModuleHandleW      = Kernel32.NewProc("GetModuleHandleW")
	MulDiv                = Kernel32.NewProc("MulDiv")
	GetUserDefaultUILang  = Kernel32.NewProc("GetUserDefaultUILanguage")

	// ntdll
	NtSuspendProcess = Ntdll.NewProc("NtSuspendProcess")
	NtResumeProcess  = Ntdll.NewProc("NtResumeProcess")

	// user32
	RegisterClassExW           = User32.NewProc("RegisterClassExW")
	CreateWindowExW            = User32.NewProc("CreateWindowExW")
	DefWindowProcW             = User32.NewProc("DefWindowProcW")
	DestroyWindow              = User32.NewProc("DestroyWindow")
	ShowWindow                 = User32.NewProc("ShowWindow")
	UpdateWindow               = User32.NewProc("UpdateWindow")
	SetWindowPos               = User32.NewProc("SetWindowPos")
	GetWindowRect              = User32.NewProc("GetWindowRect")
	GetClientRect              = User32.NewProc("GetClientRect")
	MoveWindow                 = User32.NewProc("MoveWindow")
	SetWindowLongPtrW          = User32.NewProc("SetWindowLongPtrW")
	GetWindowLongPtrW          = User32.NewProc("GetWindowLongPtrW")
	CallWindowProcW            = User32.NewProc("CallWindowProcW")
	SetLayeredWindowAttributes = User32.NewProc("SetLayeredWindowAttributes")
	InvalidateRect             = User32.NewProc("InvalidateRect")
	BeginPaint                 = User32.NewProc("BeginPaint")
	EndPaint                   = User32.NewProc("EndPaint")
	GetDC                      = User32.NewProc("GetDC")
	ReleaseDC                  = User32.NewProc("ReleaseDC")
	FillRect                   = User32.NewProc("FillRect")
	DrawTextW                  = User32.NewProc("DrawTextW")
	SetTimer                   = User32.NewProc("SetTimer")
	KillTimer                  = User32.NewProc("KillTimer")
	PostMessageW               = User32.NewProc("PostMessageW")
	SendMessageW               = User32.NewProc("SendMessageW")
	PostThreadMessageW         = User32.NewProc("PostThreadMessageW")
	GetMessageW                = User32.NewProc("GetMessageW")
	TranslateMessage           = User32.NewProc("TranslateMessage")
	DispatchMessageW           = User32.NewProc("DispatchMessageW")
	PostQuitMessage            = User32.NewProc("PostQuitMessage")
	RegisterHotKey             = User32.NewProc("RegisterHotKey")
	UnregisterHotKey           = User32.NewProc("UnregisterHotKey")
	LoadImageW                 = User32.NewProc("LoadImageW")
	LoadCursorW                = User32.NewProc("LoadCursorW")
	LoadIconW                  = User32.NewProc("LoadIconW")
	CreatePopupMenu            = User32.NewProc("CreatePopupMenu")
	AppendMenuW                = User32.NewProc("AppendMenuW")
	TrackPopupMenu             = User32.NewProc("TrackPopupMenu")
	DestroyMenu                = User32.NewProc("DestroyMenu")
	GetCursorPos               = User32.NewProc("GetCursorPos")
	SetForegroundWindow        = User32.NewProc("SetForegroundWindow")
	GetForegroundWindow        = User32.NewProc("GetForegroundWindow")
	GetDesktopWindow           = User32.NewProc("GetDesktopWindow")
	GetShellWindow             = User32.NewProc("GetShellWindow")
	GetWindowThreadProcessId   = User32.NewProc("GetWindowThreadProcessId")
	MonitorFromWindow          = User32.NewProc("MonitorFromWindow")
	MonitorFromPoint           = User32.NewProc("MonitorFromPoint")
	GetMonitorInfoW            = User32.NewProc("GetMonitorInfoW")
	EnumWindows                = User32.NewProc("EnumWindows")
	IsWindowVisible            = User32.NewProc("IsWindowVisible")
	IsIconic                   = User32.NewProc("IsIconic")
	GetWindow                  = User32.NewProc("GetWindow")
	MessageBoxW                = User32.NewProc("MessageBoxW")
	SetWindowTextW             = User32.NewProc("SetWindowTextW")
	GetSystemMetrics           = User32.NewProc("GetSystemMetrics")
	EnumDisplayDevicesW        = User32.NewProc("EnumDisplayDevicesW")
	IsWindow                   = User32.NewProc("IsWindow")
	SetWindowRgn               = User32.NewProc("SetWindowRgn")
	ReleaseCapture             = User32.NewProc("ReleaseCapture")
	SetCapture                 = User32.NewProc("SetCapture")
	GetDpiForWindow            = User32.NewProc("GetDpiForWindow")
	SetProcessDpiAwarenessCtx  = User32.NewProc("SetProcessDpiAwarenessContext")
	EnableWindow               = User32.NewProc("EnableWindow")
	SetFocus                   = User32.NewProc("SetFocus")
	IsDialogMessageW           = User32.NewProc("IsDialogMessageW")
	GetAncestor                = User32.NewProc("GetAncestor")
	FindWindowW                = User32.NewProc("FindWindowW")
	FlashWindow                = User32.NewProc("FlashWindow")
	SystemParametersInfoW      = User32.NewProc("SystemParametersInfoW")

	// gdi32
	AddFontMemResourceEx   = Gdi32.NewProc("AddFontMemResourceEx")
	CreateCompatibleDC     = Gdi32.NewProc("CreateCompatibleDC")
	CreateCompatibleBitmap = Gdi32.NewProc("CreateCompatibleBitmap")
	SelectObject           = Gdi32.NewProc("SelectObject")
	DeleteObject           = Gdi32.NewProc("DeleteObject")
	DeleteDC               = Gdi32.NewProc("DeleteDC")
	BitBlt                 = Gdi32.NewProc("BitBlt")
	CreateSolidBrush       = Gdi32.NewProc("CreateSolidBrush")
	CreatePen              = Gdi32.NewProc("CreatePen")
	CreateFontW            = Gdi32.NewProc("CreateFontW")
	SetTextColor           = Gdi32.NewProc("SetTextColor")
	SetBkMode              = Gdi32.NewProc("SetBkMode")
	SetBkColor             = Gdi32.NewProc("SetBkColor")
	RoundRect              = Gdi32.NewProc("RoundRect")
	CreateRoundRectRgn     = Gdi32.NewProc("CreateRoundRectRgn")
	Ellipse                = Gdi32.NewProc("Ellipse")
	GetDeviceCaps          = Gdi32.NewProc("GetDeviceCaps")
	GetStockObject         = Gdi32.NewProc("GetStockObject")
	D3DKMTEnumAdapters2    = Gdi32.NewProc("D3DKMTEnumAdapters2")
	D3DKMTQueryAdapterInfo = Gdi32.NewProc("D3DKMTQueryAdapterInfo")
	D3DKMTCloseAdapter     = Gdi32.NewProc("D3DKMTCloseAdapter")

	// shell32
	ShellExecuteW                = Shell32.NewProc("ShellExecuteW")
	ShellExecuteExW              = Shell32.NewProc("ShellExecuteExW")
	ShellNotifyIconW             = Shell32.NewProc("Shell_NotifyIconW")
	SHQueryUserNotificationState = Shell32.NewProc("SHQueryUserNotificationState")
	SHEmptyRecycleBinW           = Shell32.NewProc("SHEmptyRecycleBinW")
	SHQueryRecycleBinW           = Shell32.NewProc("SHQueryRecycleBinW")
	IsUserAnAdmin                = Shell32.NewProc("IsUserAnAdmin")
	SHBrowseForFolderW           = Shell32.NewProc("SHBrowseForFolderW")
	SHGetPathFromIDListW         = Shell32.NewProc("SHGetPathFromIDListW")
	SHChangeNotify               = Shell32.NewProc("SHChangeNotify")
	ExtractIconExW               = Shell32.NewProc("ExtractIconExW")

	// ole32
	CoCreateInstance = Ole32.NewProc("CoCreateInstance")
	CoTaskMemFree    = Ole32.NewProc("CoTaskMemFree")

	// comctl32
	InitCommonControlsEx = Comctl32.NewProc("InitCommonControlsEx")

	// dwmapi
	DwmSetWindowAttribute = Dwmapi.NewProc("DwmSetWindowAttribute")

	// pdh
	PdhOpenQueryW              = Pdh.NewProc("PdhOpenQueryW")
	PdhAddEnglishCounterW      = Pdh.NewProc("PdhAddEnglishCounterW")
	PdhCollectQueryData        = Pdh.NewProc("PdhCollectQueryData")
	PdhGetFormattedCounterArrW = Pdh.NewProc("PdhGetFormattedCounterArrayW")
	PdhCloseQuery              = Pdh.NewProc("PdhCloseQuery")
)

// Window messages and constants used in several places.
const (
	WM_DESTROY        = 0x0002
	WM_SIZE           = 0x0005
	WM_PAINT          = 0x000F
	WM_CLOSE          = 0x0010
	WM_ENDSESSION     = 0x0016
	WM_QUIT           = 0x0012
	WM_ERASEBKGND     = 0x0014
	WM_SHOWWINDOW     = 0x0018
	WM_SETFONT        = 0x0030
	WM_GETMINMAXINFO  = 0x0024
	WM_NCHITTEST      = 0x0084
	WM_COMMAND        = 0x0111
	WM_TIMER          = 0x0113
	WM_CTLCOLORSTATIC = 0x0138
	WM_CTLCOLORBTN    = 0x0135
	WM_CTLCOLOREDIT   = 0x0133
	WM_MOUSEMOVE      = 0x0200
	WM_LBUTTONDOWN    = 0x0201
	WM_LBUTTONUP      = 0x0202
	WM_RBUTTONUP      = 0x0205
	WM_LBUTTONDBLCLK  = 0x0203
	WM_EXITSIZEMOVE   = 0x0232
	WM_DPICHANGED     = 0x02E0
	WM_HOTKEY         = 0x0312
	WM_APP            = 0x8000
	WM_USER           = 0x0400

	HTCLIENT  = 1
	HTCAPTION = 2

	MONITOR_DEFAULTTONULL    = 0
	MONITOR_DEFAULTTONEAREST = 2
	HTTRANSPARENT            = ^uintptr(0) // -1

	SW_HIDE           = 0
	SW_SHOWNORMAL     = 1
	SW_SHOW           = 5
	SW_RESTORE        = 9
	SW_SHOWNOACTIVATE = 4

	WS_POPUP            = 0x80000000
	WS_CHILD            = 0x40000000
	WS_VISIBLE          = 0x10000000
	WS_CAPTION          = 0x00C00000
	WS_SYSMENU          = 0x00080000
	WS_MINIMIZEBOX      = 0x00020000
	WS_TABSTOP          = 0x00010000
	WS_EX_TOPMOST       = 0x00000008
	WS_EX_TRANSPARENT   = 0x00000020
	WS_EX_TOOLWINDOW    = 0x00000080
	WS_EX_LAYERED       = 0x00080000
	WS_EX_NOACTIVATE    = 0x08000000
	WS_EX_LAYOUTRTL     = 0x00400000
	WS_EX_CONTROLPARENT = 0x00010000

	GWL_EXSTYLE  = -20
	GWLP_WNDPROC = -4

	SWP_NOSIZE       = 0x0001
	SWP_NOMOVE       = 0x0002
	SWP_NOZORDER     = 0x0004
	SWP_NOACTIVATE   = 0x0010
	SWP_FRAMECHANGED = 0x0020
	SWP_SHOWWINDOW   = 0x0040

	HWND_TOP       = 0
	HWND_BOTTOM    = 1
	HWND_TOPMOST   = ^uintptr(0)     // -1
	HWND_NOTOPMOST = ^uintptr(0) - 1 // -2

	LWA_ALPHA = 0x2

	MB_OK              = 0x0
	MB_OKCANCEL        = 0x1
	MB_YESNO           = 0x4
	MB_ICONERROR       = 0x10
	MB_ICONQUESTION    = 0x20
	MB_ICONWARNING     = 0x30
	MB_ICONINFORMATION = 0x40
	MB_TOPMOST         = 0x40000
	MB_SETFOREGROUND   = 0x10000
	MB_RTLREADING      = 0x2000
	MB_RIGHT           = 0x80000
	IDOK               = 1
	IDYES              = 6
)

// Point / Rect / Msg mirror the Win32 structs.
type Point struct{ X, Y int32 }

type Rect struct{ Left, Top, Right, Bottom int32 }

type Msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      Point
	_       uint32
}

type WndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type PaintStruct struct {
	Hdc         uintptr
	Erase       int32
	RcPaint     Rect
	Restore     int32
	IncUpdate   int32
	RgbReserved [32]byte
}

type MonitorInfo struct {
	Size    uint32
	Monitor Rect
	Work    Rect
	Flags   uint32
}

// Str converts a Go string to a UTF-16 pointer (nil-safe for empty strings).
func Str(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

// StrPtr is Str as a uintptr for Proc.Call.
func StrPtr(s string) uintptr { return uintptr(unsafe.Pointer(Str(s))) }

// RGB builds a COLORREF.
func RGB(r, g, b uint8) uintptr { return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16 }

// HInstance of this exe.
func HInstance() uintptr {
	h, _, _ := GetModuleHandleW.Call(0)
	return h
}

// MessageBox shows a simple Arabic-friendly message box.
func MessageBox(owner uintptr, text, title string, flags uintptr) int {
	r, _, _ := MessageBoxW.Call(owner, StrPtr(text), StrPtr(title), flags|MB_RTLREADING|MB_RIGHT|MB_SETFOREGROUND)
	return int(r)
}

// MakeLParam / LOWORD helpers.
func LoWord(v uintptr) uint16 { return uint16(v & 0xFFFF) }
func HiWord(v uintptr) uint16 { return uint16((v >> 16) & 0xFFFF) }

// BrandTitleBar paints the window frame in the Smile Booster colours: a dark
// title bar everywhere, and on Windows 11 a black caption, white title text
// and a red border. Older systems ignore the attributes they do not know.
func BrandTitleBar(hwnd uintptr) {
	set := func(attr uintptr, v uint32) {
		DwmSetWindowAttribute.Call(hwnd, attr, uintptr(unsafe.Pointer(&v)), 4)
	}
	set(20, 1)                          // DWMWA_USE_IMMERSIVE_DARK_MODE
	set(35, uint32(RGB(10, 10, 10)))    // DWMWA_CAPTION_COLOR
	set(36, uint32(RGB(255, 255, 255))) // DWMWA_TEXT_COLOR
	set(34, uint32(RGB(134, 25, 26)))   // DWMWA_BORDER_COLOR (logo red)
}
