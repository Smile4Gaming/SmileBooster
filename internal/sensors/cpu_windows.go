//go:build windows

package sensors

import (
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/w32"
)

const (
	msrIA32ThermStatus        = 0x19C
	msrIA32TemperatureTarget  = 0x1A2
	msrIA32PackageThermStatus = 0x1B1

	smnThmTconCurTmp = 0x00059800
	smnM70hCCD1Temp  = 0x00059954
	smnM61hCCD1Temp  = 0x00059b08
	smn1AhM00hCCD1   = 0x000599F0
)

// withAffinity runs fn pinned to one logical processor (MSRs are per core).
func withAffinity(cpu int, fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	thread := windows.CurrentThread()
	prev, _, _ := w32.SetThreadAffinityMask.Call(uintptr(thread), uintptr(1)<<uint(cpu))
	fn()
	if prev != 0 {
		w32.SetThreadAffinityMask.Call(uintptr(thread), prev)
	}
}

func logicalCPUs() int {
	n := runtime.NumCPU()
	if n > 64 {
		n = 64
	}
	return n
}

// ---------------------------------------------------------------- Intel

type intelCPU struct {
	mod     *pawnModule
	tjMax   []float64
	name    string
	nextAll time.Time
	cores   *float64
}

func newIntelCPU(name string) (*intelCPU, error) {
	m, err := loadPawn(modIntelMSR)
	if err != nil {
		return nil, err
	}
	c := &intelCPU{mod: m, name: name}
	n := logicalCPUs()
	c.tjMax = make([]float64, n)
	for i := 0; i < n; i++ {
		tj := 100.0
		withAffinity(i, func() {
			if v, ok := m.readMSR(msrIA32TemperatureTarget); ok {
				tj = intelTjMax(uint32(v))
			}
		})
		c.tjMax[i] = tj
	}
	return c, nil
}

func (c *intelCPU) Name() string { return "PawnIO (Intel MSR)" }

func (c *intelCPU) Read(r *Reading) {
	r.CPUName = c.name
	if v, ok := c.mod.readMSR(msrIA32PackageThermStatus); ok {
		if t, valid := intelTemp(uint32(v), c.tjMax[0]); valid {
			r.CPUTemp = F(t)
			r.CPUSource = "CPU Package"
		}
	}
	// hottest core (refreshed every 2 s to keep the overhead tiny)
	if time.Now().After(c.nextAll) {
		c.nextAll = time.Now().Add(2 * time.Second)
		var hottest *float64
		for i := range c.tjMax {
			withAffinity(i, func() {
				if v, ok := c.mod.readMSR(msrIA32ThermStatus); ok {
					if t, valid := intelTemp(uint32(v), c.tjMax[i]); valid {
						if hottest == nil || t > *hottest {
							hottest = F(t)
						}
					}
				}
			})
		}
		c.cores = hottest
	}
	r.CPUCores = c.cores
	if r.CPUTemp == nil && c.cores != nil {
		r.CPUTemp = c.cores
		r.CPUSource = "Core Max"
	}
}

func (c *intelCPU) Close() { c.mod.close() }

// ---------------------------------------------------------------- AMD Ryzen (family 17h, 19h, 1Ah)

type amdZen struct {
	mod      *pawnModule
	info     cpuInfo
	mutex    *busMutex
	offset   float64
	ccd      bool
	ccdBase  uint32
	ccdCount int
	turin    bool
}

func newAmdZen(ci cpuInfo) (*amdZen, error) {
	m, err := loadPawn(modAMD17)
	if err != nil {
		return nil, err
	}
	z := &amdZen{mod: m, info: ci, mutex: openBusMutex(`Global\Access_PCI`), offset: amdTctlOffset(ci.name)}
	z.turin = ci.family == 0x1A && ci.model <= 0x2F
	switch {
	case z.turin:
		z.ccd, z.ccdBase, z.ccdCount = true, smn1AhM00hCCD1, 16
	case ci.model == 0x61 || ci.model == 0x44:
		z.ccd, z.ccdBase, z.ccdCount = true, smnM61hCCD1Temp, 8
	case ci.model == 0x31 || ci.model == 0x71 || ci.model == 0x21:
		z.ccd, z.ccdBase, z.ccdCount = true, smnM70hCCD1Temp, 8
	}
	return z, nil
}

func (z *amdZen) Name() string { return "PawnIO (AMD SMN)" }

func (z *amdZen) readSMN(addr uint32) (uint32, bool) {
	r, err := z.mod.exec("ioctl_read_smn", []int64{int64(addr)}, 1)
	if err != nil || len(r) < 1 {
		return 0, false
	}
	return uint32(r[0]), true
}

func (z *amdZen) Read(r *Reading) {
	r.CPUName = z.info.name
	// MSI Center and other monitors share this mutex; wait long enough for their
	// short reads to finish instead of giving up after 10 ms.
	if !z.mutex.run(300*time.Millisecond, func() { z.readTemps(r) }) {
		// bus busy: try once more right away before falling back to the held value
		z.mutex.run(300*time.Millisecond, func() { z.readTemps(r) })
	}
}

// readTemps reads Tctl/Tdie and the CCD sensors; the caller holds the bus mutex.
func (z *amdZen) readTemps(r *Reading) {
	raw, ok := z.readSMN(smnThmTconCurTmp)
	var ccds []float64
	if ok && z.ccd {
		for i := 0; i < z.ccdCount; i++ {
			v, ok2 := z.readSMN(z.ccdBase + uint32(i)*4)
			if !ok2 {
				continue
			}
			if t, present := amdCCD(v, z.turin); present {
				ccds = append(ccds, t)
			}
		}
	}
	if !ok {
		return
	}
	t, source := amdTctl(raw, z.offset)
	r.CPUSource = source
	if t > 0 && t < 130 {
		r.CPUTemp = F(t)
	}
	if len(ccds) > 0 {
		hot := ccds[0]
		for _, c := range ccds {
			if c > hot {
				hot = c
			}
		}
		r.CPUCores = F(hot)
	}
}

func (z *amdZen) Close() { z.mod.close() }

// ---------------------------------------------------------------- older AMD (family 10h - 16h)

type amdK10 struct {
	mod  *pawnModule
	info cpuInfo
}

func newAmdK10(ci cpuInfo) (*amdK10, error) {
	if ci.family == 0x15 && ci.model >= 0x60 && ci.model <= 0x7F {
		return nil, fmt.Errorf("unsupported model")
	}
	m, err := loadPawn(modAMD10)
	if err != nil {
		return nil, err
	}
	return &amdK10{mod: m, info: ci}, nil
}

func (a *amdK10) Name() string { return "PawnIO (AMD K10)" }

func (a *amdK10) Read(r *Reading) {
	r.CPUName = a.info.name
	res, err := a.mod.exec("ioctl_read_miscctl", []int64{0, 0xA4}, 1)
	if err != nil || len(res) < 1 {
		return
	}
	t := amdK10Temp(uint32(res[0]), a.info.family, a.info.model)
	if t > 0 && t < 130 {
		r.CPUTemp = F(t)
		r.CPUSource = "CPU Cores"
	}
}

func (a *amdK10) Close() { a.mod.close() }

// ---------------------------------------------------------------- CPU load + RAM (always available)

type systemLoad struct {
	idle, kernel, user uint64
	have               bool
	cores              []coreTimes // last per-processor times
}

// coreTimes is SYSTEM_PROCESSOR_PERFORMANCE_INFORMATION (48 bytes).
type coreTimes struct {
	Idle, Kernel, User int64
	_                  [2]int64
	_                  uint32
	_                  uint32
}

// coreMax is the load of the busiest logical processor since the last call.
func (s *systemLoad) coreMax() (float64, bool) {
	n := runtime.NumCPU()
	now := make([]coreTimes, n)
	var got uint32
	const systemProcessorPerformanceInformation = 8
	if err := windows.NtQuerySystemInformation(systemProcessorPerformanceInformation, unsafe.Pointer(&now[0]),
		uint32(n)*uint32(unsafe.Sizeof(now[0])), &got); err != nil {
		return 0, false
	}
	now = now[:min(n, int(got/uint32(unsafe.Sizeof(now[0]))))]
	prev := s.cores
	s.cores = now
	if len(prev) != len(now) {
		return 0, false
	}
	best := 0.0
	for i := range now {
		total := (now[i].Kernel - prev[i].Kernel) + (now[i].User - prev[i].User) // kernel time includes idle
		if total <= 0 {
			continue
		}
		load := 100 * (1 - float64(now[i].Idle-prev[i].Idle)/float64(total))
		best = max(best, min(100, max(0, load)))
	}
	return best, true
}

func ftU64(ft windows.Filetime) uint64 { return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime) }

func (s *systemLoad) Name() string { return "Windows" }

func (s *systemLoad) Read(r *Reading) {
	var idle, kernel, user windows.Filetime
	if ok, _, _ := w32.GetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user))); ok != 0 {
		i, k, u := ftU64(idle), ftU64(kernel), ftU64(user)
		if s.have {
			total := (k - s.kernel) + (u - s.user)
			if total > 0 {
				load := 100 * (1 - float64(i-s.idle)/float64(total))
				if load < 0 {
					load = 0
				}
				r.CPULoad = F(load)
			}
		}
		s.idle, s.kernel, s.user, s.have = i, k, u, true
	}
	if c, ok := s.coreMax(); ok {
		r.CPUCoreMax = F(c)
	}
	var m struct {
		Length, MemoryLoad                       uint32
		TotalPhys, AvailPhys                     uint64
		TotalPageFile, AvailPageFile             uint64
		TotalVirtual, AvailVirtual, AvailExtVirt uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	if ok, _, _ := w32.GlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); ok != 0 {
		r.RAMPercent = F(float64(m.MemoryLoad))
		r.RAMUsedGB = F(float64(m.TotalPhys-m.AvailPhys) / (1 << 30))
	}
}

func (s *systemLoad) Close() {}
