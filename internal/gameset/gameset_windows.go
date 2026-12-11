//go:build windows

package gameset

import (
	"errors"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"gamebooster/internal/w32"
)

// ErrAdmin means the change needs administrator rights.
var ErrAdmin = errors.New("needs administrator")

const (
	gameBarKey = `Software\Microsoft\GameBar`
	gpuKey     = `SYSTEM\CurrentControlSet\Control\GraphicsDrivers`
	dvrKey     = `Software\Microsoft\Windows\CurrentVersion\GameDVR`
	dxKey      = `Software\Microsoft\DirectX\UserGpuPreferences`
)

var procSPI = w32.User32.NewProc("SystemParametersInfoW")

func readDWORD(root registry.Key, path, name string) (uint32, bool) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	return uint32(v), err == nil
}

func readString(root registry.Key, path, name string) (string, bool) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	return v, err == nil
}

func writeValue(root registry.Key, path, name string, set func(k registry.Key) error) error {
	k, _, err := registry.CreateKey(root, path, registry.SET_VALUE|registry.WOW64_64KEY)
	if err != nil {
		if isDenied(err) {
			return ErrAdmin
		}
		return err
	}
	defer k.Close()
	if err := set(k); err != nil {
		if isDenied(err) {
			return ErrAdmin
		}
		return err
	}
	return nil
}

func deleteValue(root registry.Key, path, name string) error {
	k, err := registry.OpenKey(root, path, registry.SET_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return nil
	}
	defer k.Close()
	if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		if isDenied(err) {
			return ErrAdmin
		}
		return err
	}
	return nil
}

func isDenied(err error) bool { return errors.Is(err, windows.ERROR_ACCESS_DENIED) }

func build() int {
	s, _ := readString(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "CurrentBuildNumber")
	n, _ := strconv.Atoi(s)
	return n
}

func mouse() ([3]int, bool) {
	var v [3]int32
	if r, _, _ := procSPI.Call(0x0003, 0, uintptr(unsafe.Pointer(&v)), 0); r == 0 { // SPI_GETMOUSE
		return [3]int{}, false
	}
	return [3]int{int(v[0]), int(v[1]), int(v[2])}, true
}

func setMouse(m [3]int) error {
	v := [3]int32{int32(m[0]), int32(m[1]), int32(m[2])}
	// SPI_SETMOUSE, saved for this user and told to every program
	if r, _, err := procSPI.Call(0x0004, 0, uintptr(unsafe.Pointer(&v)), 0x01|0x02); r == 0 {
		return err
	}
	return nil
}

// Check reads every setting.
func Check() []Item {
	mu.Lock()
	bk := loadBackup()
	mu.Unlock()
	out := make([]Item, 0, len(IDs))
	for _, id := range IDs {
		it := Item{ID: id, State: "ok"}
		_, it.Changed = bk[id]
		switch id {
		case "gamemode": // missing = on (the Windows default)
			if v, ok := readDWORD(registry.CURRENT_USER, gameBarKey, "AutoGameModeEnabled"); ok && v == 0 {
				it.State = "fix"
			}
		case "hags": // 2 = on; needs Windows 10 2004 or newer
			it.Admin, it.Restart = true, true
			if build() < 19041 {
				it.State = "na"
			} else if v, _ := readDWORD(registry.LOCAL_MACHINE, gpuKey, "HwSchMode"); v != 2 {
				it.State = "fix"
			}
		case "dvr": // background recording by the Xbox Game Bar
			if v, ok := readDWORD(registry.CURRENT_USER, dvrKey, "HistoricalCaptureEnabled"); ok && v == 1 {
				it.State = "fix"
			}
		case "mouse": // "Enhance pointer precision" = mouse acceleration
			if m, ok := mouse(); !ok {
				it.State = "na"
			} else if m[2] != 0 {
				it.State = "fix"
			}
		case "windowed": // Windows 11 22H2 and newer
			if build() < 22621 {
				it.State = "na"
			} else if s, _ := readString(registry.CURRENT_USER, dxKey, "DirectXUserGlobalSettings"); !swapEffectOn(s) {
				it.State = "fix"
			}
		}
		out = append(out, it)
	}
	return out
}

// Fix sets one setting the way games like it; the old value is kept first
// (only the very first one, so Undo goes back to how it was before the program).
func Fix(id string) error {
	mu.Lock()
	defer mu.Unlock()
	bk := loadBackup()
	_, kept := bk[id]
	var old saved
	var apply func() error
	switch id {
	case "gamemode":
		v, ok := readDWORD(registry.CURRENT_USER, gameBarKey, "AutoGameModeEnabled")
		old = saved{Existed: ok, Num: v}
		apply = func() error {
			return writeValue(registry.CURRENT_USER, gameBarKey, "AutoGameModeEnabled", func(k registry.Key) error { return k.SetDWordValue("AutoGameModeEnabled", 1) })
		}
	case "hags":
		v, ok := readDWORD(registry.LOCAL_MACHINE, gpuKey, "HwSchMode")
		old = saved{Existed: ok, Num: v}
		apply = func() error {
			return writeValue(registry.LOCAL_MACHINE, gpuKey, "HwSchMode", func(k registry.Key) error { return k.SetDWordValue("HwSchMode", 2) })
		}
	case "dvr":
		v, ok := readDWORD(registry.CURRENT_USER, dvrKey, "HistoricalCaptureEnabled")
		old = saved{Existed: ok, Num: v}
		apply = func() error {
			return writeValue(registry.CURRENT_USER, dvrKey, "HistoricalCaptureEnabled", func(k registry.Key) error { return k.SetDWordValue("HistoricalCaptureEnabled", 0) })
		}
	case "mouse":
		m, ok := mouse()
		if !ok {
			return errors.New("mouse settings unavailable")
		}
		old = saved{Existed: true, Mouse: m}
		apply = func() error { return setMouse([3]int{0, 0, 0}) }
	case "windowed":
		s, ok := readString(registry.CURRENT_USER, dxKey, "DirectXUserGlobalSettings")
		old = saved{Existed: ok, Text: s}
		apply = func() error {
			return writeValue(registry.CURRENT_USER, dxKey, "DirectXUserGlobalSettings", func(k registry.Key) error {
				return k.SetStringValue("DirectXUserGlobalSettings", withSwapEffect(s, true))
			})
		}
	default:
		return errors.New("unknown setting")
	}
	if !kept {
		bk[id] = old
		if err := saveBackup(bk); err != nil {
			return err
		}
	}
	if err := apply(); err != nil {
		if !kept { // nothing changed: forget the copy
			delete(bk, id)
			_ = saveBackup(bk)
		}
		return err
	}
	return nil
}

// Undo puts a setting back as it was before this program changed it.
func Undo(id string) error {
	mu.Lock()
	defer mu.Unlock()
	bk := loadBackup()
	old, ok := bk[id]
	if !ok {
		return nil
	}
	dword := func(root registry.Key, path, name string) error {
		if !old.Existed {
			return deleteValue(root, path, name)
		}
		return writeValue(root, path, name, func(k registry.Key) error { return k.SetDWordValue(name, old.Num) })
	}
	var err error
	switch id {
	case "gamemode":
		err = dword(registry.CURRENT_USER, gameBarKey, "AutoGameModeEnabled")
	case "hags":
		err = dword(registry.LOCAL_MACHINE, gpuKey, "HwSchMode")
	case "dvr":
		err = dword(registry.CURRENT_USER, dvrKey, "HistoricalCaptureEnabled")
	case "mouse":
		err = setMouse(old.Mouse)
	case "windowed":
		if !old.Existed {
			err = deleteValue(registry.CURRENT_USER, dxKey, "DirectXUserGlobalSettings")
		} else {
			err = writeValue(registry.CURRENT_USER, dxKey, "DirectXUserGlobalSettings", func(k registry.Key) error {
				return k.SetStringValue("DirectXUserGlobalSettings", old.Text)
			})
		}
	}
	if err != nil {
		return err
	}
	delete(bk, id)
	return saveBackup(bk)
}
