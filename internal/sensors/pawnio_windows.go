//go:build windows

package sensors

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"runtime"
	"time"

	"golang.org/x/sys/windows"

	"gamebooster/internal/w32"
)

// Signed PawnIO modules (LGPL-2.1, PawnIO.Modules 0.2.11, same files LibreHardwareMonitor ships).
var (
	//go:embed pawnio/IntelMSR.bin
	modIntelMSR []byte
	//go:embed pawnio/AMDFamily17.bin
	modAMD17 []byte
	//go:embed pawnio/AMDFamily10.bin
	modAMD10 []byte
)

const (
	pawnDeviceType = uint32(41394) << 16
	ioctlPawnLoad  = pawnDeviceType | (0x821 << 2)
	ioctlPawnExec  = pawnDeviceType | (0x841 << 2)
	pawnFnNameLen  = 32
)

type pawnModule struct{ h windows.Handle }

// loadPawn opens the PawnIO device and loads one signed module into it.
func loadPawn(bin []byte) (*pawnModule, error) {
	h, err := windows.CreateFile(w32.Str(`\\?\GLOBALROOT\Device\PawnIO`),
		3, // FILE_READ_DATA | FILE_WRITE_DATA
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	var ret uint32
	if err := windows.DeviceIoControl(h, ioctlPawnLoad, &bin[0], uint32(len(bin)), nil, 0, &ret, nil); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &pawnModule{h: h}, nil
}

func (m *pawnModule) exec(name string, in []int64, outLen int) ([]int64, error) {
	if m == nil || m.h == 0 {
		return nil, errors.New("pawnio not loaded")
	}
	buf := make([]byte, pawnFnNameLen+8*len(in))
	n := copy(buf[:pawnFnNameLen-1], name)
	_ = n
	for i, v := range in {
		binary.LittleEndian.PutUint64(buf[pawnFnNameLen+8*i:], uint64(v))
	}
	out := make([]byte, 8*outLen+8)
	var ret uint32
	if err := windows.DeviceIoControl(m.h, ioctlPawnExec, &buf[0], uint32(len(buf)),
		&out[0], uint32(8*outLen), &ret, nil); err != nil {
		return nil, err
	}
	res := make([]int64, ret/8)
	for i := range res {
		res[i] = int64(binary.LittleEndian.Uint64(out[8*i:]))
	}
	return res, nil
}

func (m *pawnModule) close() {
	if m != nil && m.h != 0 {
		windows.CloseHandle(m.h)
		m.h = 0
	}
}

func (m *pawnModule) readMSR(index uint32) (uint64, bool) {
	r, err := m.exec("ioctl_read_msr", []int64{int64(index)}, 1)
	if err != nil || len(r) < 1 {
		return 0, false
	}
	return uint64(r[0]), true
}

// ---------------------------------------------------------------- shared bus mutex

// The PCI bus mutex is shared by every hardware monitor (HWiNFO, LHM, ...)
// so two tools never talk to the chipset at the same time.
type busMutex struct{ h windows.Handle }

func openBusMutex(name string) *busMutex {
	h, err := windows.CreateMutex(nil, false, w32.Str(name))
	if err != nil && h == 0 {
		// Another monitor (e.g. MSI Center's service) created it with a stricter
		// DACL. Opening it needs MUTEX_MODIFY_STATE as well as SYNCHRONIZE: with
		// SYNCHRONIZE alone we could take the mutex but never release it, which
		// would block every monitor on the PC until the app exits.
		const mutexModifyState = 0x0001
		h, err = windows.OpenMutex(windows.SYNCHRONIZE|mutexModifyState, false, w32.Str(name))
		if err != nil {
			return &busMutex{} // can't share it safely: read without it
		}
	}
	return &busMutex{h: h}
}

// run takes the shared PCI-bus mutex, runs fn, and releases it.
//
// A Windows mutex is owned by the OS thread that acquired it, and ReleaseMutex
// from any other thread fails. Go can move a goroutine between OS threads at
// any point, so the goroutine is pinned to one thread for the whole critical
// section. Without this the release could silently fail and the mutex stayed
// held by a stray thread: temperature reads then only worked when they happened
// to land on that thread (the value vanished and came back at random), and other
// monitors such as MSI Center were blocked too.
func (b *busMutex) run(timeout time.Duration, fn func()) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if b != nil && b.h != 0 {
		r, _ := windows.WaitForSingleObject(b.h, uint32(timeout/time.Millisecond))
		if r != windows.WAIT_OBJECT_0 && r != windows.WAIT_ABANDONED {
			return false // another monitor is busy on the bus; the held value covers it
		}
		defer windows.ReleaseMutex(b.h)
	}
	fn()
	return true
}
