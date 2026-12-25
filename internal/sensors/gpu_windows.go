//go:build windows

package sensors

import (
	"errors"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/sysdir"
	"gamebooster/internal/w32"
)

// ---------------------------------------------------------------- NVIDIA NVML

type nvml struct {
	dll                             *windows.DLL
	getTemp, getUtil, getName, shut *windows.Proc
	device                          uintptr
	name                            string
}

func loadNVML() (*nvml, error) {
	var dll *windows.DLL
	var err error
	for _, p := range []string{
		filepath.Join(sysdir.System(), "nvml.dll"),
		filepath.Join(sysdir.ProgramFiles(), "NVIDIA Corporation", "NVSMI", "nvml.dll"),
	} {
		if dll, err = windows.LoadDLL(p); err == nil {
			break
		}
	}
	if dll == nil {
		return nil, errors.New("nvml.dll not found")
	}
	n := &nvml{dll: dll}
	find := func(names ...string) *windows.Proc {
		for _, name := range names {
			if p, e := dll.FindProc(name); e == nil {
				return p
			}
		}
		return nil
	}
	initp := find("nvmlInit_v2", "nvmlInit")
	count := find("nvmlDeviceGetCount_v2", "nvmlDeviceGetCount")
	handle := find("nvmlDeviceGetHandleByIndex_v2", "nvmlDeviceGetHandleByIndex")
	n.getTemp = find("nvmlDeviceGetTemperature")
	n.getUtil = find("nvmlDeviceGetUtilizationRates")
	n.getName = find("nvmlDeviceGetName")
	n.shut = find("nvmlShutdown")
	if initp == nil || count == nil || handle == nil || n.getTemp == nil {
		dll.Release()
		return nil, errors.New("nvml functions missing")
	}
	if r, _, _ := initp.Call(); r != 0 {
		dll.Release()
		return nil, errors.New("nvmlInit failed")
	}
	var c uint32
	if r, _, _ := count.Call(uintptr(unsafe.Pointer(&c))); r != 0 || c == 0 {
		n.Close()
		return nil, errors.New("no NVIDIA GPU")
	}
	if r, _, _ := handle.Call(0, uintptr(unsafe.Pointer(&n.device))); r != 0 {
		n.Close()
		return nil, errors.New("nvml handle failed")
	}
	if n.getName != nil {
		buf := make([]byte, 96)
		if r, _, _ := n.getName.Call(n.device, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); r == 0 {
			n.name = strings.TrimRight(string(buf), "\x00")
		}
	}
	return n, nil
}

func (n *nvml) Name() string { return "NVIDIA NVML" }

func (n *nvml) Read(r *Reading) {
	var t uint32
	if res, _, _ := n.getTemp.Call(n.device, 0, uintptr(unsafe.Pointer(&t))); res == 0 && t > 0 && t < 130 {
		r.GPUTemp = F(float64(t))
		r.GPUSource = "NVML"
	}
	if n.getUtil != nil {
		var u struct{ GPU, Memory uint32 }
		if res, _, _ := n.getUtil.Call(n.device, uintptr(unsafe.Pointer(&u))); res == 0 {
			r.GPULoad = F(float64(u.GPU))
		}
	}
	if n.name != "" {
		r.GPUName = n.name
	}
}

func (n *nvml) Close() {
	if n.shut != nil {
		n.shut.Call()
	}
	n.dll.Release()
}

// ---------------------------------------------------------------- D3DKMT (any WDDM 2.4+ GPU)

type d3dkmtAdapterInfo struct {
	HAdapter     uint32
	LuidLow      uint32
	LuidHigh     int32
	NumSources   uint32
	PrecisePrefd int32
}

type d3dkmtEnumAdapters2 struct {
	NumAdapters uint32
	_           uint32
	Adapters    uintptr
}

type d3dkmtQueryAdapterInfo struct {
	HAdapter uint32
	Type     int32
	Data     uintptr
	DataSize uint32
	_        uint32
}

type d3dkmtAdapterPerfData struct {
	PhysicalAdapterIndex uint32
	_                    uint32
	MemoryFrequency      uint64
	MaxMemoryFrequency   uint64
	MaxMemoryFrequencyOC uint64
	MemoryBandwidth      uint64
	PCIEBandwidth        uint64
	FanRPM               uint32
	Power                uint32
	Temperature          uint32 // deci-Celsius
	PowerStateOverride   uint8
	_                    [3]uint8
}

const kmtqaiAdapterPerfData = 62

type d3dkmt struct{ adapters []uint32 }

func loadD3DKMT() (*d3dkmt, error) {
	if w32.D3DKMTEnumAdapters2.Find() != nil {
		return nil, errors.New("D3DKMT not available")
	}
	var e d3dkmtEnumAdapters2
	if r, _, _ := w32.D3DKMTEnumAdapters2.Call(uintptr(unsafe.Pointer(&e))); r != 0 || e.NumAdapters == 0 {
		return nil, errors.New("no adapters")
	}
	infos := make([]d3dkmtAdapterInfo, e.NumAdapters)
	e.Adapters = uintptr(unsafe.Pointer(&infos[0]))
	if r, _, _ := w32.D3DKMTEnumAdapters2.Call(uintptr(unsafe.Pointer(&e))); r != 0 {
		return nil, errors.New("enum adapters failed")
	}
	d := &d3dkmt{}
	for i := 0; i < int(e.NumAdapters) && i < len(infos); i++ {
		d.adapters = append(d.adapters, infos[i].HAdapter)
	}
	// keep only adapters that really report a temperature
	var keep []uint32
	for _, h := range d.adapters {
		if t, ok := d.temp(h); ok && t > 0 {
			keep = append(keep, h)
		} else {
			closeAdapter(h)
		}
	}
	if len(keep) == 0 {
		return nil, errors.New("no adapter reports temperature")
	}
	d.adapters = keep
	return d, nil
}

func closeAdapter(h uint32) {
	arg := struct{ H uint32 }{h}
	w32.D3DKMTCloseAdapter.Call(uintptr(unsafe.Pointer(&arg)))
}

func (d *d3dkmt) temp(h uint32) (float64, bool) {
	var perf d3dkmtAdapterPerfData
	q := d3dkmtQueryAdapterInfo{HAdapter: h, Type: kmtqaiAdapterPerfData,
		Data: uintptr(unsafe.Pointer(&perf)), DataSize: uint32(unsafe.Sizeof(perf))}
	if r, _, _ := w32.D3DKMTQueryAdapterInfo.Call(uintptr(unsafe.Pointer(&q))); r != 0 {
		return 0, false
	}
	return float64(perf.Temperature) / 10, true
}

func (d *d3dkmt) Name() string { return "Windows D3DKMT" }

func (d *d3dkmt) Read(r *Reading) {
	if r.GPUTemp != nil {
		return
	}
	var best float64
	for _, h := range d.adapters {
		if t, ok := d.temp(h); ok && t > best && t < 130 {
			best = t
		}
	}
	if best > 0 {
		r.GPUTemp = F(best)
		r.GPUSource = "D3DKMT"
	}
}

func (d *d3dkmt) Close() {
	for _, h := range d.adapters {
		closeAdapter(h)
	}
}

// ---------------------------------------------------------------- GPU load (performance counters)

type pdhGPU struct {
	query, counter uintptr
	primed         bool
}

const (
	pdhFmtDouble = 0x00000200
	pdhMoreData  = 0x800007D2
)

func loadPdhGPU() (*pdhGPU, error) {
	if w32.PdhOpenQueryW.Find() != nil {
		return nil, errors.New("pdh missing")
	}
	p := &pdhGPU{}
	if r, _, _ := w32.PdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&p.query))); r != 0 {
		return nil, errors.New("PdhOpenQuery failed")
	}
	path := `\GPU Engine(*engtype_3D)\Utilization Percentage`
	if r, _, _ := w32.PdhAddEnglishCounterW.Call(p.query, w32.StrPtr(path), 0, uintptr(unsafe.Pointer(&p.counter))); r != 0 {
		w32.PdhCloseQuery.Call(p.query)
		return nil, errors.New("GPU counters missing")
	}
	w32.PdhCollectQueryData.Call(p.query)
	return p, nil
}

type pdhItem struct {
	Name   *uint16
	Status uint32
	_      uint32
	Value  float64
}

func (p *pdhGPU) Name() string { return "GPU Engine counters" }

func (p *pdhGPU) Read(r *Reading) {
	if r.GPULoad != nil {
		return
	}
	if res, _, _ := w32.PdhCollectQueryData.Call(p.query); res != 0 {
		return
	}
	var size, count uint32
	res, _, _ := w32.PdhGetFormattedCounterArrW.Call(p.counter, pdhFmtDouble,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if uint32(res) != pdhMoreData || size == 0 {
		return
	}
	buf := make([]byte, size)
	res, _, _ = w32.PdhGetFormattedCounterArrW.Call(p.counter, pdhFmtDouble,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0])))
	if res != 0 {
		return
	}
	items := unsafe.Slice((*pdhItem)(unsafe.Pointer(&buf[0])), count)
	perGPU := map[string]float64{}
	for _, it := range items {
		if it.Status != 0 && it.Status != 1 { // PDH_CSTATUS_VALID_DATA / NEW_DATA
			continue
		}
		name := windows.UTF16PtrToString(it.Name)
		key := name
		if i := strings.Index(name, "luid_"); i >= 0 {
			key = name[i:]
			if j := strings.Index(key, "_eng_"); j >= 0 {
				key = key[:j]
			}
		}
		perGPU[key] += it.Value
	}
	var best float64
	for _, v := range perGPU {
		if v > best {
			best = v
		}
	}
	if best > 100 {
		best = 100
	}
	r.GPULoad = F(best)
}

func (p *pdhGPU) Close() { w32.PdhCloseQuery.Call(p.query) }
