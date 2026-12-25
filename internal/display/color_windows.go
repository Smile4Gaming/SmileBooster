//go:build windows

package display

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"gamebooster/internal/config"
	"gamebooster/internal/recorder"
	"gamebooster/internal/sysdir"
)

var (
	gdi32                 = windows.NewLazySystemDLL("gdi32.dll")
	procCreateDC          = gdi32.NewProc("CreateDCW")
	procDeleteDC          = gdi32.NewProc("DeleteDC")
	procSetDeviceGamma    = gdi32.NewProc("SetDeviceGammaRamp")
	procGetDeviceGamma    = gdi32.NewProc("GetDeviceGammaRamp")
	mscms                 = windows.NewLazySystemDLL("mscms.dll")
	procInstallProfile    = mscms.NewProc("InstallColorProfileW")
	procWcsAssociate      = mscms.NewProc("WcsAssociateColorProfileWithDevice")
	procWcsDisassociate   = mscms.NewProc("WcsDisassociateColorProfileFromDevice")
	procWcsPerUser        = mscms.NewProc("WcsSetUsePerUserProfiles")
	procWcsSetDefault     = mscms.NewProc("WcsSetDefaultColorProfile")
	procWcsCalibrationSet = mscms.NewProc("WcsSetCalibrationManagementState")
	procGetColorDirectory = mscms.NewProc("GetColorDirectoryW")
)

// Screen is one monitor whose colours can be changed.
type Screen struct {
	Device   string `json:"device"` // \\.\DISPLAY1
	Name     string `json:"name"`   // model, e.g. TM28EUI
	Number   int    `json:"number"`
	Primary  bool   `json:"primary"`
	Vibrance bool   `json:"vibrance"` // NVIDIA digital vibrance available
	path     string // device path for Color Management
}

// Screens lists the monitors on the desktop.
func Screens() []Screen {
	targets := recorder.MonitorTargets()
	var out []Screen
	for _, m := range recorder.Monitors() {
		t := targets[strings.ToUpper(m.Device)]
		out = append(out, Screen{Device: m.Device, Name: m.Name, Number: m.Number, Primary: m.Primary,
			Vibrance: nvHandle(m.Device) != 0, path: t.Path})
	}
	return out
}

func screenPath(device string) string {
	return recorder.MonitorTargets()[strings.ToUpper(device)].Path
}

// ---------------------------------------------------------------- gamma ramp

func withDC(device string, fn func(dc uintptr) bool) bool {
	dev, _ := syscall.UTF16PtrFromString(device)
	dc, _, _ := procCreateDC.Call(0, uintptr(unsafe.Pointer(dev)), 0, 0)
	if dc == 0 {
		return false
	}
	defer procDeleteDC.Call(dc)
	return fn(dc)
}

// SetRamp loads a gamma ramp into the graphics card for one screen.
func SetRamp(device string, r Ramp) bool {
	return withDC(device, func(dc uintptr) bool {
		ok, _, _ := procSetDeviceGamma.Call(dc, uintptr(unsafe.Pointer(&r)))
		return ok != 0
	})
}

// GetRamp reads the screen's current gamma ramp.
func GetRamp(device string) (Ramp, bool) {
	var r Ramp
	ok := withDC(device, func(dc uintptr) bool {
		v, _, _ := procGetDeviceGamma.Call(dc, uintptr(unsafe.Pointer(&r)))
		return v != 0
	})
	return r, ok
}

// AllowFullRange lets SetDeviceGammaRamp take strong settings (Windows otherwise
// refuses ramps far from normal). Needs admin; harmless if it fails.
func AllowFullRange() {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ICM`, registry.SET_VALUE|registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return
	}
	defer k.Close()
	if v, _, err := k.GetIntegerValue("GdiIcmGammaRange"); err == nil && v == 256 {
		return
	}
	_ = k.SetDWordValue("GdiIcmGammaRange", 256)
}

// ---------------------------------------------------------------- NVIDIA digital vibrance

var nv struct {
	once                 sync.Once
	ok                   bool
	enum, name, get, set uintptr
}

func nvInit() bool {
	nv.once.Do(func() {
		dll := windows.NewLazySystemDLL("nvapi64.dll")
		q := dll.NewProc("nvapi_QueryInterface")
		if q.Find() != nil {
			return
		}
		fn := func(id uintptr) uintptr { p, _, _ := q.Call(id); return p }
		initFn := fn(0x0150E828)
		nv.enum, nv.name, nv.get, nv.set = fn(0x9ABDD40D), fn(0x22A78B05), fn(0x4085DE45), fn(0x172409B4)
		if initFn == 0 || nv.enum == 0 || nv.name == 0 || nv.get == 0 || nv.set == 0 {
			return
		}
		r, _, _ := syscall.SyscallN(initFn)
		nv.ok = r == 0
	})
	return nv.ok
}

// nvHandle returns NVIDIA's display handle for \\.\DISPLAYn (0 = not an NVIDIA screen).
func nvHandle(device string) uintptr {
	if !nvInit() {
		return 0
	}
	for i := uintptr(0); i < 16; i++ {
		var h uintptr
		if r, _, _ := syscall.SyscallN(nv.enum, i, uintptr(unsafe.Pointer(&h))); r != 0 {
			break
		}
		var name [64]byte
		if r, _, _ := syscall.SyscallN(nv.name, h, uintptr(unsafe.Pointer(&name[0]))); r == 0 {
			if strings.EqualFold(windows.ByteSliceToString(name[:]), device) {
				return h
			}
		}
	}
	return 0
}

type dvcInfo struct{ Version, Current, Min, Max uint32 }

func dvc(h uintptr) (dvcInfo, bool) {
	d := dvcInfo{Version: uint32(unsafe.Sizeof(dvcInfo{})) | 1<<16}
	r, _, _ := syscall.SyscallN(nv.get, h, 0, uintptr(unsafe.Pointer(&d)))
	return d, r == 0 && d.Max > 0
}

// vibranceLevel maps 50-100 % (the NVIDIA panel's numbers) to the driver's level.
func vibranceLevel(percent int, d dvcInfo) uint32 {
	p := min(100, max(50, percent))
	return d.Min + uint32(float64(d.Max-d.Min)*float64(p-50)/50+0.5)
}

// SetVibrance sets NVIDIA digital vibrance for a screen (false if not NVIDIA).
func SetVibrance(device string, percent int) bool {
	h := nvHandle(device)
	if h == 0 {
		return false
	}
	d, ok := dvc(h)
	if !ok {
		return false
	}
	lvl := vibranceLevel(percent, d)
	if d.Current == lvl {
		return true
	}
	r, _, _ := syscall.SyscallN(nv.set, h, 0, uintptr(lvl))
	return r == 0
}

// VibranceIs reports whether the screen's vibrance already matches.
func VibranceIs(device string, percent int) bool {
	h := nvHandle(device)
	if h == 0 {
		return true
	}
	d, ok := dvc(h)
	return !ok || d.Current == vibranceLevel(percent, d)
}

// ---------------------------------------------------------------- apply

// Apply puts a colour setting on a screen right now.
func Apply(device string, c config.ColorAdjust) error {
	c = c.Clamp()
	var err error
	if !SetRamp(device, RampFor(c)) {
		err = errors.New("gamma")
	}
	SetVibrance(device, c.Vibrance)
	return err
}

// ApplyRamp puts a ready curve on a screen (a profile from Color Management);
// digital vibrance goes back to normal.
func ApplyRamp(device string, r Ramp) error {
	SetVibrance(device, 50)
	if !SetRamp(device, r) {
		return errors.New("gamma")
	}
	return nil
}

// RampMatches reports whether the screen still shows this curve.
func RampMatches(device string, r Ramp) bool {
	cur, ok := GetRamp(device)
	return !ok || Close(cur, r)
}

// Matches reports whether the screen still shows this setting (Windows resets the
// ramp after some events, like a display change or a UAC prompt).
func Matches(device string, c config.ColorAdjust) bool {
	cur, ok := GetRamp(device)
	return (!ok || Close(cur, RampFor(c))) && VibranceIs(device, c.Clamp().Vibrance)
}

// ---------------------------------------------------------------- Windows Color Management

func colorDir() string {
	var buf [windows.MAX_PATH]uint16
	n := uint32(len(buf) * 2)
	if r, _, _ := procGetColorDirectory.Call(0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r != 0 {
		return windows.UTF16ToString(buf[:])
	}
	return filepath.Join(sysdir.System(), `spool\drivers\color`)
}

func u16(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }

const (
	scopeUser    = 1          // WCS_PROFILE_MANAGEMENT_SCOPE_CURRENT_USER
	classMonitor = 0x6D6E7472 // 'mntr'
)

// InstallProfile writes the ICC profile into Windows' colour folder and links it
// to the screen, so it shows up in Color Management for that screen.
func InstallProfile(device, name string, r Ramp) error {
	file := ProfileFileName(name)
	dir, err := os.MkdirTemp("", "smilebooster-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, file)
	if err := os.WriteFile(tmp, ICC(name, r), 0o600); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(colorDir(), file)) // replace an older version of the same profile
	if ok, _, e := procInstallProfile.Call(0, u16(tmp)); ok == 0 {
		return e
	}
	if path := screenPath(device); path != "" {
		procWcsAssociate.Call(scopeUser, u16(file), u16(path))
	}
	return nil
}

// UseProfile makes a profile file the screen's default in Color Management and
// turns on "Use Windows display calibration", so Windows loads it again at sign-in.
// An empty file removes Smile Booster's own profiles (ours) from the screen.
func UseProfile(device, file string, ours []string) {
	path := screenPath(device)
	if path == "" {
		return
	}
	procWcsPerUser.Call(u16(path), classMonitor, 1)
	if file == "" {
		for _, f := range ours {
			procWcsDisassociate.Call(scopeUser, u16(f), u16(path))
		}
		return
	}
	procWcsAssociate.Call(scopeUser, u16(file), u16(path))
	procWcsSetDefault.Call(scopeUser, u16(path), 0 /* CPT_ICC */, 4 /* CPST_NONE */, 0, u16(file))
	procWcsCalibrationSet.Call(1)
}

// RemoveProfile deletes a profile from Windows' colour folder.
func RemoveProfile(device, name string) {
	file := ProfileFileName(name)
	if path := screenPath(device); path != "" {
		procWcsDisassociate.Call(scopeUser, u16(file), u16(path))
	}
	_ = os.Remove(filepath.Join(colorDir(), file))
}

// ---------------------------------------------------------------- reading Color Management

var (
	procWcsEnumSize = mscms.NewProc("WcsEnumColorProfilesSize")
	procWcsEnum     = mscms.NewProc("WcsEnumColorProfiles")
)

// enumType is ENUMTYPEW.
type enumType struct {
	Size, Version, Fields             uint32
	DeviceName                        *uint16
	MediaType, Dither                 uint32
	Resolution                        [2]uint32
	CMMType, Class, DataSpace, PCS    uint32
	Signature, Platform, ProfileFlags uint32
	Manufacturer, Model               uint32
	Attributes                        [2]uint32
	Intent, Creator, DeviceClass      uint32
}

// linkedProfiles lists the profile files linked to a screen (user and system).
func linkedProfiles(path string) map[string]bool {
	out := map[string]bool{}
	if path == "" {
		return out
	}
	dev, _ := syscall.UTF16PtrFromString(path)
	e := enumType{Version: 0x0300, Fields: 0x1 | 0x10000, DeviceName: dev, DeviceClass: classMonitor} // ET_DEVICENAME | ET_DEVICECLASS
	e.Size = uint32(unsafe.Sizeof(e))
	for _, scope := range []uintptr{0, scopeUser} { // system wide, current user
		var size uint32
		if r, _, _ := procWcsEnumSize.Call(scope, uintptr(unsafe.Pointer(&e)), uintptr(unsafe.Pointer(&size))); r == 0 || size < 4 {
			continue
		}
		buf := make([]uint16, size/2+1)
		var n uint32
		if r, _, _ := procWcsEnum.Call(scope, uintptr(unsafe.Pointer(&e)), uintptr(unsafe.Pointer(&buf[0])), uintptr(size), uintptr(unsafe.Pointer(&n))); r == 0 {
			continue
		}
		// the buffer holds several strings separated by zeros
		start := 0
		for i, c := range buf {
			if c == 0 {
				if i > start {
					out[strings.ToLower(filepath.Base(windows.UTF16ToString(buf[start:i])))] = true
				}
				start = i + 1
			}
		}
	}
	return out
}

// ListProfiles lists the display profiles installed in Windows' colour folder
// (not Smile Booster's own), marking the ones linked to the screen.
func ListProfiles(device string) []ICCInfo {
	linked := linkedProfiles(screenPath(device))
	dir := colorDir()
	var out []ICCInfo
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if e.IsDir() || (ext != ".icm" && ext != ".icc") || IsOurs(name) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || len(b) > 8<<20 {
			continue
		}
		info, ok := ParseICC(b)
		if !ok || !info.Display {
			continue
		}
		info.File = name
		info.Linked = linked[strings.ToLower(name)]
		if info.Name == "" {
			info.Name = strings.TrimSuffix(name, filepath.Ext(name))
		}
		out = append(out, info)
	}
	return out
}

// ReadProfile reads one profile from Windows' colour folder.
func ReadProfile(file string) (ICCInfo, bool) {
	if file != filepath.Base(file) {
		return ICCInfo{}, false
	}
	b, err := os.ReadFile(filepath.Join(colorDir(), file))
	if err != nil {
		return ICCInfo{}, false
	}
	info, ok := ParseICC(b)
	info.File = file
	if info.Name == "" {
		info.Name = strings.TrimSuffix(file, filepath.Ext(file))
	}
	return info, ok
}

// OpenColorManagement opens Windows' Color Management window.
func OpenColorManagement() error {
	return exec.Command(filepath.Join(sysdir.System(), "colorcpl.exe")).Start()
}
