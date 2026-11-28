//go:build windows

package recorder

import (
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// comObj is a COM interface pointer: the object's first word is its vtable.
type comObj struct{ vtbl *[64]uintptr }

func (o *comObj) call(i int, args ...uintptr) uint32 {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	r, _, _ := syscall.SyscallN(o.vtbl[i], all...)
	return uint32(r)
}

func (o *comObj) release() {
	if o != nil {
		o.call(2)
	}
}

func failed(hr uint32) bool { return int32(hr) < 0 }

var (
	dxgiDLL                = windows.NewLazySystemDLL("dxgi.dll")
	procCreateDXGIFactory1 = dxgiDLL.NewProc("CreateDXGIFactory1")
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procGetDisplayConfigSz = user32.NewProc("GetDisplayConfigBufferSizes")
	procQueryDisplayConfig = user32.NewProc("QueryDisplayConfig")
	procDisplayConfigInfo  = user32.NewProc("DisplayConfigGetDeviceInfo")

	iidIDXGIFactory1 = windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba,
		Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
)

// Monitor is one screen.
type Monitor struct {
	Device     string `json:"device"` // \\.\DISPLAY1
	Name       string `json:"name"`   // model from the screen itself, e.g. "TM28EUI"
	Number     int    `json:"number"` // the N in \\.\DISPLAYN
	Output     int    `json:"output"` // DXGI output index on the main graphics card
	X          int    `json:"x"`
	Y          int    `json:"y"`
	W          int    `json:"w"`
	H          int    `json:"h"`
	Primary    bool   `json:"primary"`
	Capturable bool   `json:"capturable"` // on the main graphics card (the only one FFmpeg's screen source uses)
}

type dxgiOutputDesc struct {
	DeviceName               [32]uint16
	Left, Top, Right, Bottom int32
	AttachedToDesktop        int32
	Rotation                 uint32
	Monitor                  uintptr
}

var _ = [1]struct{}{}[unsafe.Sizeof(dxgiOutputDesc{})-96]

// Monitors lists the screens attached to the desktop, in DXGI order.
func Monitors() []Monitor {
	names := monitorNames()
	var f *comObj
	hr, _, _ := procCreateDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidIDXGIFactory1)), uintptr(unsafe.Pointer(&f)))
	if failed(uint32(hr)) || f == nil {
		return nil
	}
	defer f.release()
	var list []Monitor
	for a := 0; ; a++ {
		var ad *comObj
		if failed(f.call(12, uintptr(a), uintptr(unsafe.Pointer(&ad)))) || ad == nil { // EnumAdapters1
			break
		}
		for o := 0; ; o++ {
			var out *comObj
			if failed(ad.call(7, uintptr(o), uintptr(unsafe.Pointer(&out)))) || out == nil { // EnumOutputs
				break
			}
			var d dxgiOutputDesc
			out.call(7, uintptr(unsafe.Pointer(&d))) // GetDesc
			out.release()
			if d.AttachedToDesktop == 0 {
				continue
			}
			dev := windows.UTF16ToString(d.DeviceName[:])
			m := Monitor{Device: dev, Name: names[strings.ToUpper(dev)], Output: o,
				X: int(d.Left), Y: int(d.Top), W: int(d.Right - d.Left), H: int(d.Bottom - d.Top),
				Primary: d.Left == 0 && d.Top == 0, Capturable: a == 0}
			if i := strings.LastIndex(strings.ToUpper(dev), "DISPLAY"); i >= 0 {
				m.Number, _ = strconv.Atoi(dev[i+7:])
			}
			list = append(list, m)
		}
		ad.release()
	}
	return list
}

// PickMonitor returns the screen to record: the chosen device if it can be
// captured, otherwise the main screen.
func PickMonitor(list []Monitor, device string) (Monitor, bool) {
	for _, m := range list {
		if m.Capturable && strings.EqualFold(m.Device, device) {
			return m, true
		}
	}
	for _, m := range list {
		if m.Capturable && m.Primary {
			return m, true
		}
	}
	for _, m := range list {
		if m.Capturable {
			return m, true
		}
	}
	return Monitor{}, false
}

// ---- monitor model names (from the EDID) through the display-config API

type displayConfigPathInfo struct {
	SrcAdapter     windows.LUID
	SrcID          uint32
	SrcModeIdx     uint32
	SrcStatus      uint32
	TgtAdapter     windows.LUID
	TgtID          uint32
	TgtModeIdx     uint32
	TgtTech        uint32
	TgtRotation    uint32
	TgtScaling     uint32
	TgtRefreshNum  uint32
	TgtRefreshDen  uint32
	TgtScanline    uint32
	TgtAvailable   int32
	TgtStatusFlags uint32
	Flags          uint32
}

type displayConfigHeader struct {
	Type    uint32
	Size    uint32
	Adapter windows.LUID
	ID      uint32
}

type displayConfigSourceName struct {
	Header displayConfigHeader
	GDI    [32]uint16
}

type displayConfigTargetName struct {
	Header         displayConfigHeader
	Flags          uint32
	Tech           uint32
	Manufacturer   uint16
	Product        uint16
	ConnectorInst  uint32
	FriendlyName   [64]uint16
	MonitorDevPath [128]uint16
}

var (
	_ = [1]struct{}{}[unsafe.Sizeof(displayConfigPathInfo{})-72]
	_ = [1]struct{}{}[unsafe.Sizeof(displayConfigSourceName{})-84]
	_ = [1]struct{}{}[unsafe.Sizeof(displayConfigTargetName{})-420]
)

// monitorNames maps \\.\DISPLAYN to the monitor's own model name.
func monitorNames() map[string]string {
	out := map[string]string{}
	for gdi, t := range MonitorTargets() {
		if t.Name != "" {
			out[gdi] = t.Name
		}
	}
	return out
}

// MonitorTarget is a screen's model name and its device path (the name Windows
// Color Management uses for the screen).
type MonitorTarget struct{ Name, Path string }

// MonitorTargets maps \\.\DISPLAYN (upper case) to the screen behind it.
func MonitorTargets() map[string]MonitorTarget {
	out := map[string]MonitorTarget{}
	const qdcOnlyActive = 2
	var nPaths, nModes uint32
	if r, _, _ := procGetDisplayConfigSz.Call(qdcOnlyActive, uintptr(unsafe.Pointer(&nPaths)), uintptr(unsafe.Pointer(&nModes))); r != 0 || nPaths == 0 {
		return out
	}
	paths := make([]displayConfigPathInfo, nPaths)
	modes := make([]byte, 64*int(nModes)+64)
	if r, _, _ := procQueryDisplayConfig.Call(qdcOnlyActive, uintptr(unsafe.Pointer(&nPaths)), uintptr(unsafe.Pointer(&paths[0])),
		uintptr(unsafe.Pointer(&nModes)), uintptr(unsafe.Pointer(&modes[0])), 0); r != 0 {
		return out
	}
	for _, p := range paths[:nPaths] {
		src := displayConfigSourceName{Header: displayConfigHeader{Type: 1, Size: uint32(unsafe.Sizeof(displayConfigSourceName{})), Adapter: p.SrcAdapter, ID: p.SrcID}}
		if r, _, _ := procDisplayConfigInfo.Call(uintptr(unsafe.Pointer(&src))); r != 0 {
			continue
		}
		tgt := displayConfigTargetName{Header: displayConfigHeader{Type: 2, Size: uint32(unsafe.Sizeof(displayConfigTargetName{})), Adapter: p.TgtAdapter, ID: p.TgtID}}
		if r, _, _ := procDisplayConfigInfo.Call(uintptr(unsafe.Pointer(&tgt))); r != 0 {
			continue
		}
		out[strings.ToUpper(windows.UTF16ToString(src.GDI[:]))] = MonitorTarget{
			Name: strings.TrimSpace(windows.UTF16ToString(tgt.FriendlyName[:])),
			Path: windows.UTF16ToString(tgt.MonitorDevPath[:]),
		}
	}
	return out
}
