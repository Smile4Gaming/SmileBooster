//go:build windows

// Package fps measures the real frame rate of a running game from outside it,
// the same way Microsoft's PresentMon does: it listens to the kernel's frame
// "present" events through ETW (Event Tracing for Windows) and counts how many
// frames each process presents per second.
//
// It watches the Microsoft-Windows-DXGI provider's "Present" event, which fires
// once per rendered frame for Direct3D 9/10/11/12 games (the vast majority).
// Pure Vulkan or OpenGL titles that never call through DXGI won't report, and a
// real-time ETW session needs administrator rights — the app already runs
// elevated. Everything here is best-effort: if a trace can't be started the
// counter simply reports no FPS, it never affects the rest of the program.
package fps

import (
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ---------------------------------------------------------------- ETW bindings

var (
	advapi32          = windows.NewLazySystemDLL("advapi32.dll")
	procStartTraceW   = advapi32.NewProc("StartTraceW")
	procEnableTrace2  = advapi32.NewProc("EnableTraceEx2")
	procControlTraceW = advapi32.NewProc("ControlTraceW")
	procOpenTraceW    = advapi32.NewProc("OpenTraceW")
	procProcessTrace  = advapi32.NewProc("ProcessTrace")
	procCloseTrace    = advapi32.NewProc("CloseTrace")
)

const (
	wnodeFlagTracedGUID   = 0x00020000
	realTimeMode          = 0x00000100 // EVENT_TRACE_REAL_TIME_MODE
	processTraceRealTime  = 0x00000100 // PROCESS_TRACE_MODE_REAL_TIME
	processTraceEventRec  = 0x10000000 // PROCESS_TRACE_MODE_EVENT_RECORD
	controlStop           = 1          // EVENT_TRACE_CONTROL_STOP
	enableProvider        = 1          // EVENT_CONTROL_CODE_ENABLE_PROVIDER
	traceLevelVerbose     = 5
	invalidTraceHandle    = ^uint64(0)
	sessionName           = "SmileBoosterFPS"
	dxgiPresentStartEvent = 42 // IDXGISwapChain::Present (Present_Start)
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// {CA11C036-0102-4A2D-A6AD-F03CFED5D3C9} Microsoft-Windows-DXGI
var dxgiProvider = guid{0xCA11C036, 0x0102, 0x4A2D, [8]byte{0xA6, 0xAD, 0xF0, 0x3C, 0xFE, 0xD5, 0xD3, 0xC9}}

type wnodeHeader struct {
	BufferSize        uint32
	ProviderId        uint32
	HistoricalContext uint64
	TimeStamp         int64
	Guid              guid
	ClientContext     uint32
	Flags             uint32
}

type eventTraceProperties struct {
	Wnode               wnodeHeader
	BufferSize          uint32
	MinimumBuffers      uint32
	MaximumBuffers      uint32
	MaximumFileSize     uint32
	LogFileMode         uint32
	FlushTimer          uint32
	EnableFlags         uint32
	AgeLimit            int32
	NumberOfBuffers     uint32
	FreeBuffers         uint32
	EventsLost          uint32
	BuffersWritten      uint32
	LogBuffersLost      uint32
	RealTimeBuffersLost uint32
	LoggerThreadId      uintptr
	LogFileNameOffset   uint32
	LoggerNameOffset    uint32
}

// Compile-time guards: if any field layout is wrong the build fails here.
var _ = [1]struct{}{}[unsafe.Sizeof(wnodeHeader{})-48]
var _ = [1]struct{}{}[unsafe.Sizeof(eventTraceProperties{})-120]

// eventTraceLogfile is EVENT_TRACE_LOGFILEW. The embedded EVENT_TRACE (88 B) and
// TRACE_LOGFILE_HEADER (280 B) are opaque to us, so they are byte blobs; only the
// fields we actually touch are named. Size must be 448 on amd64.
type eventTraceLogfile struct {
	LogFileName      *uint16
	LoggerName       *uint16
	CurrentTime      int64
	BuffersRead      uint32
	ProcessTraceMode uint32
	CurrentEvent     [88]byte
	LogfileHeader    [280]byte
	BufferCallback   uintptr
	BufferSize       uint32
	Filled           uint32
	EventsLost       uint32
	_                uint32
	Callback         uintptr // EventRecordCallback
	IsKernelTrace    uint32
	_                uint32
	Context          uintptr
}

var _ = [1]struct{}{}[unsafe.Sizeof(eventTraceLogfile{})-448]

type eventDescriptor struct {
	Id      uint16
	Version uint8
	Channel uint8
	Level   uint8
	Opcode  uint8
	Task    uint16
	Keyword uint64
}

// eventHeader is the EVENT_HEADER at offset 0 of every EVENT_RECORD. We read only
// ProcessId, ProviderId and the event Id, all inside the first 56 bytes.
type eventHeader struct {
	Size            uint16
	HeaderType      uint16
	Flags           uint16
	EventProperty   uint16
	ThreadId        uint32
	ProcessId       uint32
	TimeStamp       int64
	ProviderId      guid
	EventDescriptor eventDescriptor
}

var _ = [1]struct{}{}[unsafe.Sizeof(eventHeader{})-56]

func sameGUID(a, b *guid) bool {
	return a.Data1 == b.Data1 && a.Data2 == b.Data2 && a.Data3 == b.Data3 && a.Data4 == b.Data4
}

// ---------------------------------------------------------------- counter

// Counter tracks present counts per process and turns them into a frame rate.
type Counter struct {
	mu      sync.Mutex
	count   map[uint32]uint64  // cumulative presents per PID
	last    map[uint32]uint64  // counts at the last sample
	fps     map[uint32]float64 // frames per second per PID
	seen    map[uint32]time.Time
	lastT   time.Time
	running atomic.Bool
	session uint64
	trace   uint64
	stop    chan struct{}
	done    chan struct{}
}

// the ETW callback runs on a thread we don't own, so it reaches the live
// counter through this package-global rather than a closure.
var active atomic.Pointer[Counter]

// New creates a stopped counter.
func New() *Counter {
	return &Counter{
		count: map[uint32]uint64{},
		last:  map[uint32]uint64{},
		fps:   map[uint32]float64{},
		seen:  map[uint32]time.Time{},
	}
}

var callback = syscall.NewCallback(func(rec *eventHeader) uintptr {
	c := active.Load()
	if c == nil || rec == nil {
		return 0
	}
	if rec.EventDescriptor.Id != dxgiPresentStartEvent || !sameGUID(&rec.ProviderId, &dxgiProvider) {
		return 0
	}
	pid := rec.ProcessId
	c.mu.Lock()
	c.count[pid]++
	c.mu.Unlock()
	return 0
})

// Start opens a real-time ETW session for DXGI present events and begins
// counting. It returns an error if the session can't be created (e.g. not
// elevated); in that case the counter stays idle and FPS always returns false.
func (c *Counter) Start() error {
	if !c.running.CompareAndSwap(false, true) {
		return nil
	}
	if err := c.startSession(); err != nil {
		c.running.Store(false)
		return err
	}
	active.Store(c)
	c.stop = make(chan struct{})
	c.done = make(chan struct{})
	c.lastT = time.Now()
	go c.processLoop()
	go c.sampleLoop()
	return nil
}

func (c *Counter) startSession() error {
	name16, err := windows.UTF16FromString(sessionName)
	if err != nil {
		return err
	}
	const nameBytes = 2 * 128 // room for the session name the API copies in
	buf := make([]byte, unsafe.Sizeof(eventTraceProperties{})+nameBytes)
	props := (*eventTraceProperties)(unsafe.Pointer(&buf[0]))
	props.Wnode.BufferSize = uint32(len(buf))
	props.Wnode.Flags = wnodeFlagTracedGUID
	props.Wnode.ClientContext = 1 // QPC timestamps
	props.BufferSize = 64         // KB
	props.MinimumBuffers = 8
	props.MaximumBuffers = 64
	props.FlushTimer = 1
	props.LogFileMode = realTimeMode
	props.LoggerNameOffset = uint32(unsafe.Sizeof(eventTraceProperties{}))

	// a previous run that crashed may have left the session registered
	controlProps := make([]byte, len(buf))
	copy(controlProps, buf)
	procControlTraceW.Call(0, uintptr(unsafe.Pointer(&name16[0])),
		uintptr(unsafe.Pointer(&controlProps[0])), controlStop)

	r, _, _ := procStartTraceW.Call(uintptr(unsafe.Pointer(&c.session)),
		uintptr(unsafe.Pointer(&name16[0])), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return syscall.Errno(r)
	}

	r, _, _ = procEnableTrace2.Call(uintptr(c.session), uintptr(unsafe.Pointer(&dxgiProvider)),
		enableProvider, traceLevelVerbose, ^uintptr(0), 0, 0, 0) // any keyword; asking for all of them at once lets nothing through
	if r != 0 {
		c.stopSession()
		return syscall.Errno(r)
	}

	logfile := eventTraceLogfile{
		LoggerName:       &name16[0],
		ProcessTraceMode: processTraceRealTime | processTraceEventRec,
		Callback:         callback,
	}
	h, _, _ := procOpenTraceW.Call(uintptr(unsafe.Pointer(&logfile)))
	if uint64(h) == invalidTraceHandle {
		err := windows.GetLastError()
		c.stopSession()
		if err == nil {
			err = syscall.EINVAL
		}
		return err
	}
	c.trace = uint64(h)
	return nil
}

// processLoop drives ProcessTrace, which blocks and delivers events to the
// callback until the trace is closed.
func (c *Counter) processLoop() {
	defer close(c.done)
	handles := [1]uint64{c.trace}
	procProcessTrace.Call(uintptr(unsafe.Pointer(&handles[0])), 1, 0, 0)
}

// sampleLoop converts cumulative counts into frames per second once a second.
func (c *Counter) sampleLoop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-c.stop:
			return
		case now := <-t.C:
			c.mu.Lock()
			dt := now.Sub(c.lastT).Seconds()
			c.lastT = now
			if dt <= 0 {
				c.mu.Unlock()
				continue
			}
			for pid, total := range c.count {
				delta := total - c.last[pid]
				c.last[pid] = total
				f := float64(delta) / dt
				c.fps[pid] = f
				if delta > 0 {
					c.seen[pid] = now
				}
			}
			// forget processes that stopped presenting a while ago
			for pid, when := range c.seen {
				if now.Sub(when) > 5*time.Second {
					delete(c.seen, pid)
					delete(c.fps, pid)
					delete(c.count, pid)
					delete(c.last, pid)
				}
			}
			c.mu.Unlock()
		}
	}
}

// FPS returns the frame rate of whichever of the given PIDs is presenting
// frames (the game's render process). ok is false when none are.
func (c *Counter) FPS(pids map[uint32]bool) (float64, bool) {
	if c == nil || !c.running.Load() || len(pids) == 0 {
		return 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	best, ok := 0.0, false
	for pid := range pids {
		if f, seen := c.fps[pid]; seen && f > best {
			best, ok = f, true
		}
	}
	return best, ok
}

// Stop ends the ETW session and the background goroutines.
func (c *Counter) Stop() {
	if !c.running.CompareAndSwap(true, false) {
		return
	}
	active.Store(nil)
	if c.stop != nil {
		close(c.stop)
	}
	if c.trace != 0 {
		procCloseTrace.Call(uintptr(c.trace)) // makes ProcessTrace return
		c.trace = 0
	}
	c.stopSession()
	if c.done != nil {
		select {
		case <-c.done:
		case <-time.After(3 * time.Second):
		}
	}
}

func (c *Counter) stopSession() {
	if c.session == 0 {
		return
	}
	name16, err := windows.UTF16FromString(sessionName)
	if err != nil {
		return
	}
	buf := make([]byte, unsafe.Sizeof(eventTraceProperties{})+2*128)
	props := (*eventTraceProperties)(unsafe.Pointer(&buf[0]))
	props.Wnode.BufferSize = uint32(len(buf))
	props.LoggerNameOffset = uint32(unsafe.Sizeof(eventTraceProperties{}))
	procControlTraceW.Call(uintptr(c.session), uintptr(unsafe.Pointer(&name16[0])),
		uintptr(unsafe.Pointer(&buf[0])), controlStop)
	c.session = 0
}
