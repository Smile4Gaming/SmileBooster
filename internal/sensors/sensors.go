// Package sensors reads CPU / GPU temperatures and loads.
//
//   - CPU temperature: the PawnIO driver (signed, the replacement for the
//     WinRing0 driver that Windows Defender now blocks) with the same signed
//     modules LibreHardwareMonitor uses: Intel package/core sensors through
//     MSRs, AMD Ryzen Tctl/Tdie and CCD sensors through SMN registers.
//   - GPU temperature: NVIDIA NVML (driver library), otherwise the Windows
//     graphics kernel (D3DKMT), which is what Task Manager uses for any GPU.
//   - Loads: system CPU times, NVML or the "GPU Engine" performance counters.
package sensors

import (
	"sync"
	"sync/atomic"
	"time"
)

// Reading is one sample of every sensor. Nil-able values use pointers.
type Reading struct {
	CPUTemp    *float64 `json:"cpu_temp"`
	CPUCores   *float64 `json:"cpu_cores"` // hottest core / CCD
	GPUTemp    *float64 `json:"gpu_temp"`
	CPULoad    *float64 `json:"cpu_load"`
	CPUCoreMax *float64 `json:"cpu_core_max"` // the busiest logical processor (one maxed thread shows here)
	GPULoad    *float64 `json:"gpu_load"`
	RAMPercent *float64 `json:"ram_percent"`
	RAMUsedGB  *float64 `json:"ram_used_gb"`
	FPS        *float64 `json:"fps"` // in-game frame rate (set by the app, not a provider)
	CPUName    string   `json:"cpu_name"`
	GPUName    string   `json:"gpu_name"`
	CPUSource  string   `json:"cpu_source"`
	GPUSource  string   `json:"gpu_source"`
	Status     string   `json:"status"`
	Time       int64    `json:"time"`
}

// F returns a pointer to v (helper for optional values).
func F(v float64) *float64 { return &v }

// Provider fills part of a Reading.
type Provider interface {
	Name() string
	Read(r *Reading)
	Close()
}

// Hub samples all providers on its own goroutine and calls OnReading.
type Hub struct {
	mu        sync.Mutex
	providers []Provider
	interval  func() time.Duration
	OnReading func(Reading)
	status    string
	last      Reading
	stop      chan struct{}
	choice    func() string
	held      heldReadings
	done      chan *Reading // a finished sample from the reader goroutine
	inFlight  atomic.Bool   // a provider read is currently running
}

// heldReadings keeps the last good value of each sensor so a single failed
// hardware read (a busy MSR, SMN-mutex contention, or a D3DKMT query that
// momentarily fails while a game hammers the GPU) doesn't blank the display.
// A value is only dropped to "--" after it has been missing for a while.
type heldReadings struct {
	cpuTemp, cpuCores, gpuTemp, cpuLoad, gpuLoad, ramPct, ramGB heldVal
	cpuSrc, gpuSrc                                              string
}

type heldVal struct {
	v  *float64
	at time.Time
}

// hold carries *cur forward from the last good value when this sample is nil,
// up to window; after that it lets the value go to nil ("--").
func (h *heldVal) hold(cur **float64, now time.Time, window time.Duration) {
	if *cur != nil {
		h.v, h.at = *cur, now
		return
	}
	if h.v != nil && now.Sub(h.at) <= window {
		*cur = h.v
		return
	}
	h.v = nil
}

// smooth fills momentary gaps in a fresh reading from recently-held values.
func (h *Hub) smooth(r *Reading, now time.Time, window time.Duration) {
	cpuWasNil, gpuWasNil := r.CPUTemp == nil, r.GPUTemp == nil
	h.held.cpuTemp.hold(&r.CPUTemp, now, window)
	h.held.cpuCores.hold(&r.CPUCores, now, window)
	h.held.gpuTemp.hold(&r.GPUTemp, now, window)
	h.held.cpuLoad.hold(&r.CPULoad, now, window)
	h.held.gpuLoad.hold(&r.GPULoad, now, window)
	h.held.ramPct.hold(&r.RAMPercent, now, window)
	h.held.ramGB.hold(&r.RAMUsedGB, now, window)
	// keep the sensor-source label consistent with a carried-forward value
	if r.CPUSource != "" {
		h.held.cpuSrc = r.CPUSource
	} else if cpuWasNil && r.CPUTemp != nil {
		r.CPUSource = h.held.cpuSrc
	}
	if r.GPUSource != "" {
		h.held.gpuSrc = r.GPUSource
	} else if gpuWasNil && r.GPUTemp != nil {
		r.GPUSource = h.held.gpuSrc
	}
}

// NewHub creates a hub. open is called on the hub's goroutine to create the providers.
func NewHub(interval func() time.Duration, cpuChoice func() string) *Hub {
	return &Hub{interval: interval, stop: make(chan struct{}), choice: cpuChoice,
		done: make(chan *Reading, 1)}
}

// Last returns the most recent reading.
func (h *Hub) Last() Reading {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.last
}

// Run starts sampling; open builds the providers and returns a status text.
func (h *Hub) Run(open func() ([]Provider, string)) {
	go func() {
		h.providers, h.status = open()
		for {
			now := time.Now()
			d := h.interval()
			if d < 500*time.Millisecond {
				d = 500 * time.Millisecond
			}
			r := h.sample(now, d)
			if h.choice != nil {
				switch h.choice() {
				case "cores":
					if r.CPUCores != nil {
						r.CPUTemp = r.CPUCores
					}
				}
			}
			// bridge momentary read failures: hold the last good value for a
			// few sample intervals (at least 5s) before showing "--".
			window := 5 * d
			if window < 5*time.Second {
				window = 5 * time.Second
			}
			h.smooth(&r, time.Now(), window)
			h.mu.Lock()
			h.last = r
			h.mu.Unlock()
			if h.OnReading != nil {
				h.OnReading(r)
			}
			select {
			case <-h.stop:
				for _, p := range h.providers {
					p.Close()
				}
				return
			case <-time.After(d):
			}
		}
	}()
}

// sample reads every provider with a watchdog so a hung hardware read (a PawnIO
// ioctl that blocks on chipset contention) can never freeze the loop. The read
// runs on its own goroutine; if it doesn't finish within the watchdog this cycle
// falls back to the held values. Only one read runs at a time, so a stuck read
// doesn't pile up goroutines — when it finally returns, the next cycle starts a
// fresh one and the app recovers on its own, without a restart.
func (h *Hub) sample(now time.Time, interval time.Duration) Reading {
	status := h.status
	if h.inFlight.CompareAndSwap(false, true) {
		rp := &Reading{Time: now.Unix(), Status: status}
		provs := h.providers
		start := now
		go func() {
			defer h.inFlight.Store(false)
			defer func() { _ = recover() }()
			for _, p := range provs {
				if p != nil {
					// isolate each provider: one panicking read must not skip the rest
					func() {
						defer func() { _ = recover() }()
						p.Read(rp)
					}()
				}
			}
			if time.Since(start) > 3*time.Second {
				return // overran the watchdog — the data is stale, drop it
			}
			select { // discard an older unconsumed sample, then publish
			case <-h.done:
			default:
			}
			select {
			case h.done <- rp:
			default:
			}
		}()
	}
	wait := interval
	if wait > 1500*time.Millisecond {
		wait = 1500 * time.Millisecond
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case rp := <-h.done:
		return *rp
	case <-timer.C:
		return Reading{Time: now.Unix(), Status: status} // held values fill the gaps
	}
}

// Stop ends sampling.
func (h *Hub) Stop() {
	select {
	case <-h.stop:
	default:
		close(h.stop)
	}
}
