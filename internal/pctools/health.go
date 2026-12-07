package pctools

import (
	"encoding/json"
	"sync"
)

// Disk is one drive's health.
type Disk struct {
	Name     string `json:"name"`
	Media    string `json:"media"` // SSD | HDD | Unspecified
	Bus      string `json:"bus"`   // NVMe | SATA | USB ...
	Health   string `json:"health"`
	Size     int64  `json:"size"`
	Wear     *int   `json:"wear"` // % of its life used (SSD), nil when unknown
	Temp     *int   `json:"temp"`
	Hours    *int64 `json:"hours"`
	ReadErr  *int64 `json:"readErr"`
	WriteErr *int64 `json:"writeErr"`
	Verdict  string `json:"verdict"` // good | watch | replace | unknown
}

// RAMStick is one memory module.
type RAMStick struct {
	Maker string `json:"maker"`
	Part  string `json:"part"`
	Size  int64  `json:"size"`
	Rated int    `json:"rated"` // speed the module reports (MT/s)
	Now   int    `json:"now"`   // speed it runs at now
	Type  int    `json:"type"`  // SMBIOS: 26 = DDR4, 34 = DDR5
}

// RAMInfo is what the memory runs at and whether its fast profile is on.
type RAMInfo struct {
	Sticks  []RAMStick `json:"sticks"`
	Kind    string     `json:"kind"` // DDR4 | DDR5 | ""
	Speed   int        `json:"speed"`
	Profile string     `json:"profile"` // on | off | unknown  (XMP / EXPO)
}

// HealthReport is the PC health check.
type HealthReport struct {
	Disks []Disk  `json:"disks"`
	RAM   RAMInfo `json:"ram"`
}

// ParseHealth reads the PowerShell answer and adds the verdicts.
func ParseHealth(js []byte) (HealthReport, error) {
	var raw struct {
		Disks []Disk     `json:"disks"`
		RAM   []RAMStick `json:"ram"`
	}
	if err := json.Unmarshal(js, &raw); err != nil {
		return HealthReport{}, err
	}
	var r HealthReport
	for _, d := range raw.Disks {
		d.Verdict = "unknown"
		switch {
		case d.Health != "" && d.Health != "Healthy":
			d.Verdict = "replace"
		case d.Wear != nil && *d.Wear >= 85:
			d.Verdict = "replace"
		case d.Wear != nil && *d.Wear >= 50:
			d.Verdict = "watch"
		case (d.ReadErr != nil && *d.ReadErr > 0) || (d.WriteErr != nil && *d.WriteErr > 0):
			d.Verdict = "watch"
		case d.Health == "Healthy":
			d.Verdict = "good"
		}
		r.Disks = append(r.Disks, d)
	}
	r.RAM = ramInfo(raw.RAM)
	return r, nil
}

func ramInfo(sticks []RAMStick) RAMInfo {
	info := RAMInfo{Sticks: sticks, Profile: "unknown"}
	if len(sticks) == 0 {
		return info
	}
	s := sticks[0]
	speed := s.Now
	if speed == 0 {
		speed = s.Rated
	}
	jedecMax := 0
	switch s.Type {
	case 34:
		info.Kind, jedecMax = "DDR5", 5600
		if speed > 0 && speed < 4000 { // some boards report half the transfer rate
			speed *= 2
		}
	case 26:
		info.Kind, jedecMax = "DDR4", 3200
		if speed > 0 && speed < 2000 {
			speed *= 2
		}
	}
	info.Speed = speed
	if jedecMax > 0 && speed > 0 {
		if speed > jedecMax {
			info.Profile = "on"
		} else {
			info.Profile = "off" // running at a standard speed: XMP / EXPO is off (or the RAM has none)
		}
	}
	return info
}

// TempWatch keeps the CPU and GPU temperatures seen at rest and under load.
type TempWatch struct {
	mu               sync.Mutex
	cpuIdle, gpuIdle avg
	cpuLoad, gpuLoad avg
	cpuPeak, gpuPeak float64
}

type avg struct {
	sum float64
	n   int
}

func (a *avg) add(v float64) { a.sum += v; a.n++ }
func (a avg) get() float64 {
	if a.n == 0 {
		return 0
	}
	return a.sum / float64(a.n)
}

// Add takes one sensor reading (nil values are skipped). Rest = the
// processor under 12 % and the graphics card under 15 %; load = either busy.
func (w *TempWatch) Add(cpuT, gpuT, cpuL, gpuL *float64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	cl, gl := 0.0, 0.0
	if cpuL != nil {
		cl = *cpuL
	}
	if gpuL != nil {
		gl = *gpuL
	}
	rest := cl < 12 && gl < 15
	busy := cl > 45 || gl > 60
	if cpuT != nil && *cpuT > 0 {
		if rest {
			w.cpuIdle.add(*cpuT)
		}
		if busy {
			w.cpuLoad.add(*cpuT)
		}
		w.cpuPeak = max(w.cpuPeak, *cpuT)
	}
	if gpuT != nil && *gpuT > 0 {
		if rest {
			w.gpuIdle.add(*gpuT)
		}
		if busy {
			w.gpuLoad.add(*gpuT)
		}
		w.gpuPeak = max(w.gpuPeak, *gpuT)
	}
}

// Snapshot is the summary since the program started (0 = not seen yet).
func (w *TempWatch) Snapshot() map[string]float64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return map[string]float64{
		"cpuIdle": w.cpuIdle.get(), "cpuLoad": w.cpuLoad.get(), "cpuPeak": w.cpuPeak,
		"gpuIdle": w.gpuIdle.get(), "gpuLoad": w.gpuLoad.get(), "gpuPeak": w.gpuPeak,
	}
}
