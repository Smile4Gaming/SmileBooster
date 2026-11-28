//go:build windows

package recorder

import (
	"errors"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/proc"
)

var (
	ole32               = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInst    = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree   = ole32.NewProc("CoTaskMemFree")
	procPropVariantClr  = ole32.NewProc("PropVariantClear")
	mmdevapi            = windows.NewLazySystemDLL("mmdevapi.dll")
	procActivateAsync   = mmdevapi.NewProc("ActivateAudioInterfaceAsync")
	kernel32            = windows.NewLazySystemDLL("kernel32.dll")
	procPreciseTime     = kernel32.NewProc("GetSystemTimePreciseAsFileTime")
	procQPC             = kernel32.NewProc("QueryPerformanceCounter")
	procQPF             = kernel32.NewProc("QueryPerformanceFrequency")
	clsidMMDeviceEnum   = guid("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iidIMMDeviceEnum    = guid("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	iidIAudioClient     = guid("{1CB9AD4C-DBFA-4C32-B178-C2F568A703B2}")
	iidIAudioCapture    = guid("{C8ADBD64-E71E-48A0-A4DE-185C395CD317}")
	iidIUnknown         = guid("{00000000-0000-0000-C000-000000000046}")
	iidIAgileObject     = guid("{94EA2B94-E9CC-49E0-C0FF-EE64CA8F5B90}")
	iidActivateHandler  = guid("{41D949AB-9862-444A-80F6-C261334DA5EB}")
	subtypeFloat        = guid("{00000003-0000-0010-8000-00AA00389B71}")
	subtypePCM          = guid("{00000001-0000-0010-8000-00AA00389B71}")
	pkeyFriendlyNameFmt = guid("{A45C254E-DF1C-4EFD-8020-67D146A850E0}")
)

func guid(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

const (
	eRender  = 0
	eCapture = 1
	eConsole = 0

	clsctxAll = 0x17

	streamLoopback      = 0x00020000
	streamEventCallback = 0x00040000
	streamAutoConvert   = 0x80000000
	streamSRCDefault    = 0x08000000

	bufferSilent = 0x2

	audclntEDeviceInvalidated = 0x88890004
)

// ---- precise clocks

// preciseNow is the system time in seconds since 1970 with sub-microsecond
// resolution — the same clock FFmpeg uses to stamp the screen frames.
func preciseNow() float64 {
	var ft windows.Filetime
	procPreciseTime.Call(uintptr(unsafe.Pointer(&ft)))
	return float64(int64(ft.HighDateTime)<<32|int64(ft.LowDateTime)-116444736000000000) / 1e7
}

var qpcFreq = func() float64 {
	var f int64
	procQPF.Call(uintptr(unsafe.Pointer(&f)))
	if f == 0 {
		f = 10_000_000
	}
	return float64(f)
}()

// qpcNow is QueryPerformanceCounter in 100 ns units (the unit WASAPI reports).
func qpcNow() float64 {
	var c int64
	procQPC.Call(uintptr(unsafe.Pointer(&c)))
	return float64(c) / qpcFreq * 1e7
}

// ---- COM on a dedicated thread

// onMTA runs fn on a locked OS thread joined to the multithreaded apartment,
// so COM never touches the UI thread's apartment.
func onMTA(fn func()) {
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		_ = windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
		defer windows.CoUninitialize()
		fn()
		close(done)
	}()
	<-done
}

func newEnumerator() (*comObj, error) {
	var e *comObj
	hr, _, _ := procCoCreateInst.Call(uintptr(unsafe.Pointer(&clsidMMDeviceEnum)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnum)), uintptr(unsafe.Pointer(&e)))
	if failed(uint32(hr)) || e == nil {
		return nil, fmt.Errorf("MMDeviceEnumerator 0x%08X", uint32(hr))
	}
	return e, nil
}

func deviceID(dev *comObj) string {
	var p *uint16
	if failed(dev.call(5, uintptr(unsafe.Pointer(&p)))) || p == nil { // GetId
		return ""
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	return windows.UTF16PtrToString(p)
}

type propertyKey struct {
	Fmt windows.GUID
	PID uint32
}

type propVariant struct {
	VT       uint16
	_, _, _  uint16
	Val      *uint16 // VT_LPWSTR
	Reserved uintptr
}

var _ = [1]struct{}{}[unsafe.Sizeof(propVariant{})-24]

func deviceName(dev *comObj) string {
	var store *comObj
	if failed(dev.call(4, 0, uintptr(unsafe.Pointer(&store)))) || store == nil { // OpenPropertyStore(STGM_READ)
		return ""
	}
	defer store.release()
	key := propertyKey{pkeyFriendlyNameFmt, 14}
	var pv propVariant
	if failed(store.call(5, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&pv)))) { // GetValue
		return ""
	}
	defer procPropVariantClr.Call(uintptr(unsafe.Pointer(&pv)))
	if pv.VT != 31 || pv.Val == nil {
		return ""
	}
	return windows.UTF16PtrToString(pv.Val)
}

// AudioDevice is an output (speakers/headset) or input (microphone) device.
type AudioDevice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Input   bool   `json:"input"`
	Default bool   `json:"default"`
}

// AudioDevices lists the active output and input devices.
func AudioDevices() []AudioDevice {
	var list []AudioDevice
	onMTA(func() {
		e, err := newEnumerator()
		if err != nil {
			return
		}
		defer e.release()
		for _, flow := range []int{eRender, eCapture} {
			def := ""
			var d *comObj
			if !failed(e.call(4, uintptr(flow), eConsole, uintptr(unsafe.Pointer(&d)))) && d != nil { // GetDefaultAudioEndpoint
				def = deviceID(d)
				d.release()
			}
			var coll *comObj
			if failed(e.call(3, uintptr(flow), 1, uintptr(unsafe.Pointer(&coll)))) || coll == nil { // EnumAudioEndpoints(ACTIVE)
				continue
			}
			var n uint32
			coll.call(3, uintptr(unsafe.Pointer(&n)))
			for i := uint32(0); i < n; i++ {
				var dev *comObj
				if failed(coll.call(4, uintptr(i), uintptr(unsafe.Pointer(&dev)))) || dev == nil {
					continue
				}
				id := deviceID(dev)
				list = append(list, AudioDevice{ID: id, Name: deviceName(dev), Input: flow == eCapture, Default: id == def})
				dev.release()
			}
			coll.release()
		}
	})
	return list
}

// ---- process loopback activation (Windows 10 2004+ / Windows 11)

type activationParams struct {
	Type uint32 // AUDIOCLIENT_ACTIVATION_TYPE_PROCESS_LOOPBACK = 1
	PID  uint32
	Mode uint32 // 0 = include the process tree, 1 = exclude it
}

type propVariantBlob struct {
	VT      uint16 // VT_BLOB = 65
	_, _, _ uint16
	Size    uint32
	_       uint32
	Data    *activationParams
}

var _ = [1]struct{}{}[unsafe.Sizeof(propVariantBlob{})-24]

// activateHandler is a tiny COM object (IActivateAudioInterfaceCompletionHandler
// + IAgileObject) implemented in Go; Windows calls it when activation finishes.
type activateHandler struct {
	vtbl *[4]uintptr
	done chan struct{}
	once sync.Once
}

var (
	handlerMu   sync.Mutex
	handlers    = map[uintptr]*activateHandler{}
	handlerVtbl = [4]uintptr{
		syscall.NewCallback(func(this uintptr, riid *windows.GUID, ppv *uintptr) uintptr {
			if *riid == iidIUnknown || *riid == iidActivateHandler || *riid == iidIAgileObject {
				*ppv = this
				return 0
			}
			*ppv = 0
			return 0x80004002 // E_NOINTERFACE
		}),
		syscall.NewCallback(func(this uintptr) uintptr { return 1 }), // AddRef (lifetime is kept by Go)
		syscall.NewCallback(func(this uintptr) uintptr { return 1 }), // Release
		syscall.NewCallback(func(this uintptr, op uintptr) uintptr { // ActivateCompleted
			handlerMu.Lock()
			h := handlers[this]
			handlerMu.Unlock()
			if h != nil {
				h.once.Do(func() { close(h.done) })
			}
			return 0
		}),
	}
)

// activateProcessLoopback returns an IAudioClient that captures what one process
// tree plays (exclude=false) or everything except it (exclude=true).
func activateProcessLoopback(pid uint32, exclude bool) (*comObj, error) {
	if procActivateAsync.Find() != nil {
		return nil, errors.New("per-app capture needs Windows 10 2004 or newer")
	}
	ap := &activationParams{Type: 1, PID: pid}
	if exclude {
		ap.Mode = 1
	}
	pv := &propVariantBlob{VT: 65, Size: uint32(unsafe.Sizeof(*ap)), Data: ap}
	h := &activateHandler{vtbl: &handlerVtbl, done: make(chan struct{})}
	key := uintptr(unsafe.Pointer(h))
	handlerMu.Lock()
	handlers[key] = h
	handlerMu.Unlock()
	answered := false
	defer func() {
		// only forget the handler once Windows has called it: if activation timed
		// out, Windows may still call it later and the object must still exist
		if answered {
			handlerMu.Lock()
			delete(handlers, key)
			handlerMu.Unlock()
		}
	}()

	path, _ := windows.UTF16PtrFromString(`VAD\Process_Loopback`)
	var op *comObj
	hr, _, _ := procActivateAsync.Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&iidIAudioClient)),
		uintptr(unsafe.Pointer(pv)), key, uintptr(unsafe.Pointer(&op)))
	if failed(uint32(hr)) || op == nil {
		return nil, fmt.Errorf("ActivateAudioInterfaceAsync 0x%08X", uint32(hr))
	}
	defer op.release()
	select {
	case <-h.done:
		answered = true
	case <-time.After(5 * time.Second):
		return nil, errors.New("per-app capture did not start")
	}
	var actHR uint32
	var client *comObj
	if hr := op.call(3, uintptr(unsafe.Pointer(&actHR)), uintptr(unsafe.Pointer(&client))); failed(hr) || failed(actHR) || client == nil { // GetActivateResult
		return nil, fmt.Errorf("per-app capture 0x%08X/0x%08X", hr, actHR)
	}
	runtime.KeepAlive(ap)
	runtime.KeepAlive(pv)
	return client, nil
}

// ---- formats

type waveFormatExtensible struct {
	FormatTag      uint16
	Channels       uint16
	SamplesPerSec  uint32
	AvgBytesPerSec uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	Size           uint16
	ValidBits      uint16
	ChannelMask    uint32
	SubFormat      windows.GUID
}

var _ = [1]struct{}{}[unsafe.Sizeof(waveFormatExtensible{})-40]

func wantFormat(float bool) waveFormatExtensible {
	bits := uint16(16)
	sub := subtypePCM
	if float {
		bits, sub = 32, subtypeFloat
	}
	ba := channels * bits / 8
	return waveFormatExtensible{FormatTag: 0xFFFE, Channels: channels, SamplesPerSec: sampleRate,
		AvgBytesPerSec: sampleRate * uint32(ba), BlockAlign: ba, BitsPerSample: bits, Size: 22,
		ValidBits: bits, ChannelMask: 3, SubFormat: sub}
}

// ---- one capture source

// Source captures one sound source and delivers timed float32 stereo packets.
// It keeps retrying in the background (e.g. Discord not started yet, a headset
// unplugged and plugged back), so a track is never lost for the whole recording.
type Source struct {
	Kind, Target string
	deliver      func(sec float64, frames []float32) // sec = capture time, Unix seconds
	stop         chan struct{}
	done         chan struct{}
	mu           sync.Mutex
	status       string
}

// StartSource begins capturing; deliver is called from the capture thread.
func StartSource(kind, target string, deliver func(sec float64, frames []float32)) *Source {
	s := &Source{Kind: kind, Target: target, deliver: deliver, stop: make(chan struct{}), done: make(chan struct{})}
	go s.loop()
	return s
}

// Stop ends the capture and waits for the thread to finish.
func (s *Source) Stop() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
	<-s.done
}

// Status is a short state for the UI ("" when capturing).
func (s *Source) Status() string { s.mu.Lock(); defer s.mu.Unlock(); return s.status }

func (s *Source) setStatus(v string) { s.mu.Lock(); s.status = v; s.mu.Unlock() }

func (s *Source) stopped() bool {
	select {
	case <-s.stop:
		return true
	default:
		return false
	}
}

func (s *Source) loop() {
	defer close(s.done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	_ = windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	defer windows.CoUninitialize()
	for !s.stopped() {
		client, event, pid, err := s.open()
		if err != nil {
			s.setStatus(err.Error())
			select {
			case <-s.stop:
				return
			case <-time.After(2 * time.Second): // e.g. the program is not running yet
			}
			continue
		}
		s.setStatus("")
		err = s.run(client, event, pid)
		client.release()
		if event != 0 {
			windows.CloseHandle(event)
		}
		if err != nil && !s.stopped() {
			s.setStatus(err.Error())
			time.Sleep(500 * time.Millisecond)
		}
	}
}

// open activates and initializes the audio client for this source. For the
// per-app kinds pid is the process tree used (0 = everything, nothing excluded).
func (s *Source) open() (client *comObj, event windows.Handle, pid uint32, err error) {
	switch s.Kind {
	case "app", "allbut":
		exclude := s.Kind == "allbut"
		pid = rootPID(s.Target)
		target := pid
		if pid == 0 {
			if !exclude {
				return nil, 0, 0, fmt.Errorf("%s not running", s.Target)
			}
			target = uint32(windows.GetCurrentProcessId()) // nothing to leave out: capture everything
		}
		if client, err = activateProcessLoopback(target, exclude); err != nil {
			return nil, 0, 0, err
		}
		event, _ = windows.CreateEvent(nil, 0, 0, nil)
		if err = initClient(client, streamLoopback|streamEventCallback, event); err != nil {
			client.release()
			windows.CloseHandle(event)
			return nil, 0, 0, err
		}
		return client, event, pid, nil
	case "output", "input":
		flow, flags := uint32(eRender), uint32(streamLoopback)
		if s.Kind == "input" {
			flow, flags = eCapture, 0
		}
		e, err := newEnumerator()
		if err != nil {
			return nil, 0, 0, err
		}
		defer e.release()
		var dev *comObj
		if s.Target == "" {
			if hr := e.call(4, uintptr(flow), eConsole, uintptr(unsafe.Pointer(&dev))); failed(hr) || dev == nil {
				return nil, 0, 0, fmt.Errorf("no default device (0x%08X)", hr)
			}
		} else {
			id, _ := windows.UTF16PtrFromString(s.Target)
			if hr := e.call(5, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&dev))); failed(hr) || dev == nil {
				return nil, 0, 0, fmt.Errorf("device not found (0x%08X)", hr)
			}
		}
		defer dev.release()
		if hr := dev.call(3, uintptr(unsafe.Pointer(&iidIAudioClient)), clsctxAll, 0, uintptr(unsafe.Pointer(&client))); failed(hr) || client == nil { // Activate
			return nil, 0, 0, fmt.Errorf("Activate 0x%08X", hr)
		}
		if err = initClient(client, flags, 0); err != nil {
			client.release()
			return nil, 0, 0, err
		}
		return client, 0, 0, nil
	}
	return nil, 0, 0, fmt.Errorf("unknown source %q", s.Kind)
}

// initClient asks Windows to convert the device's format to float32 stereo
// 48 kHz for us (16-bit as a fallback), so nothing here ever resamples.
func initClient(client *comObj, flags uint32, event windows.Handle) error {
	var last uint32
	for _, extra := range []uint32{streamAutoConvert | streamSRCDefault, streamAutoConvert} {
		for _, float := range []bool{true, false} {
			for _, extensible := range []bool{true, false} {
				wf := wantFormat(float)
				if !extensible { // plain WAVEFORMATEX: Windows reads only the first 18 bytes
					wf.FormatTag, wf.Size = 1, 0
					if float {
						wf.FormatTag = 3
					}
				}
				hr := client.call(3, 0, uintptr(flags|extra), 2_000_000, 0, // Initialize(shared, 200 ms buffer)
					uintptr(unsafe.Pointer(&wf)), 0)
				if failed(hr) {
					last = hr
					continue
				}
				if event != 0 {
					if hr := client.call(13, uintptr(event)); failed(hr) { // SetEventHandle
						return fmt.Errorf("SetEventHandle 0x%08X", hr)
					}
				}
				if !float {
					clientFormats.Store(client, false)
				}
				return nil
			}
		}
	}
	return fmt.Errorf("Initialize 0x%08X", last)
}

// clientFormats remembers the clients that fell back to 16-bit samples.
var clientFormats sync.Map

func (s *Source) run(client *comObj, event windows.Handle, pid uint32) error {
	var cap *comObj
	if hr := client.call(14, uintptr(unsafe.Pointer(&iidIAudioCapture)), uintptr(unsafe.Pointer(&cap))); failed(hr) || cap == nil { // GetService
		return fmt.Errorf("GetService 0x%08X", hr)
	}
	defer cap.release()
	isFloat := true
	if v, ok := clientFormats.Load(client); ok {
		isFloat = v.(bool)
		clientFormats.Delete(client)
	}
	bpf := uintptr(frameBytes)
	if !isFloat {
		bpf = channels * 2
	}
	if hr := client.call(10); failed(hr) { // Start
		return fmt.Errorf("Start 0x%08X", hr)
	}
	defer client.call(11) // Stop
	var samples []float32
	nextCheck := time.Now().Add(3 * time.Second)
	for !s.stopped() {
		if (s.Kind == "app" || s.Kind == "allbut") && time.Now().After(nextCheck) {
			nextCheck = time.Now().Add(3 * time.Second)
			if rootPID(s.Target) != pid { // the program started, restarted or closed
				return nil
			}
		}
		if event != 0 {
			windows.WaitForSingleObject(event, 20)
		} else {
			time.Sleep(10 * time.Millisecond)
		}
		for {
			var n uint32
			if hr := cap.call(5, uintptr(unsafe.Pointer(&n))); failed(hr) { // GetNextPacketSize
				if hr == audclntEDeviceInvalidated {
					return errors.New("device removed")
				}
				return fmt.Errorf("GetNextPacketSize 0x%08X", hr)
			}
			if n == 0 {
				break
			}
			var data *byte
			var frames, flags uint32
			var devPos, qpcPos uint64
			if hr := cap.call(3, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&frames)), uintptr(unsafe.Pointer(&flags)),
				uintptr(unsafe.Pointer(&devPos)), uintptr(unsafe.Pointer(&qpcPos))); failed(hr) { // GetBuffer
				return fmt.Errorf("GetBuffer 0x%08X", hr)
			}
			nowSys, nowQPC := preciseNow(), qpcNow()
			if flags&bufferSilent != 0 || data == nil {
				samples = append(samples[:0], make([]float32, int(frames)*channels)...)
			} else {
				raw := unsafe.Slice(data, uintptr(frames)*bpf)
				if isFloat {
					samples = BytesToFloat(raw, samples)
				} else {
					samples = PCM16ToFloat(raw, samples)
				}
			}
			cap.call(4, uintptr(frames)) // ReleaseBuffer
			// capture time of the first frame, on the system clock
			at := nowSys - float64(frames)/sampleRate - 0.010
			if qpcPos != 0 {
				at = nowSys - (nowQPC-float64(qpcPos))/1e7
			}
			s.deliver(at, samples)
		}
	}
	return nil
}

// rootPID finds the top process of a program (e.g. Discord's main process,
// whose children play the sound), or 0 if it is not running.
func rootPID(exe string) uint32 {
	exe = strings.ToLower(exe)
	snap := proc.List()
	byPID := snap.ByPID()
	var cands []proc.Info
	for _, p := range snap {
		if p.Name != exe {
			continue
		}
		if parent, ok := byPID[p.PPID]; ok && parent.Name == exe {
			continue // a child of the same program
		}
		cands = append(cands, p)
	}
	if len(cands) == 0 {
		return 0
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].CreateTime < cands[j].CreateTime })
	return cands[0].PID
}
