//go:build windows

package recorder

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"gamebooster/internal/i18n"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamebooster/internal/config"
)

// Errors the UI turns into a clear message.
var (
	ErrNoEngine  = errors.New("no_engine")  // ffmpeg.exe missing: reinstall
	ErrNoFolder  = errors.New("no_folder")  // ask the user where to save
	ErrNoScreen  = errors.New("no_screen")  // no screen on the main graphics card
	ErrNoEncoder = errors.New("no_encoder") // no working video encoder
	ErrTooShort  = errors.New("too_short")  // stopped before anything was recorded
)

const (
	leadIn          = 1.0 // seconds every stream is trimmed at, so all start together
	createNoWindow  = 0x08000000
	aboveNormalPrio = 0x00008000
)

// FFmpegPath is ffmpeg.exe next to SmileBooster.exe (the installer puts it there).
func FFmpegPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "ffmpeg.exe"
	}
	return filepath.Join(filepath.Dir(exe), "ffmpeg.exe")
}

// EngineReady reports whether the recording engine is installed.
func EngineReady() bool {
	st, err := os.Stat(FFmpegPath())
	return err == nil && st.Size() > 1<<20
}

func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return c
}

// killOnExit is a job object that closes with this process: every FFmpeg we
// start is put in it, so a crash of the app can never leave a recording engine
// running in the background (the unfinished file is repaired on the next start).
var killOnExit = func() windows.Handle {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0
	}
	return job
}()

func startTied(c *exec.Cmd) error {
	if err := c.Start(); err != nil {
		return err
	}
	if killOnExit != 0 {
		if h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(c.Process.Pid)); err == nil {
			_ = windows.AssignProcessToJobObject(killOnExit, h)
			windows.CloseHandle(h)
		}
	}
	return nil
}

// tail keeps the first and the last few KB of FFmpeg's error output: the first
// error is usually the cause, the last lines show how it ended.
type tail struct {
	mu   sync.Mutex
	head []byte
	buf  []byte
	cut  bool
}

func (t *tail) Write(p []byte) (int, error) {
	n0 := len(p) // all of it is taken: saying less makes the engine look failed ("short write")
	t.mu.Lock()
	if room := 6144 - len(t.head); room > 0 {
		n := min(room, len(p))
		t.head = append(t.head, p[:n]...)
		p = p[n:]
	}
	t.buf = append(t.buf, p...)
	if len(t.buf) > 8192 {
		t.buf, t.cut = t.buf[len(t.buf)-8192:], true
	}
	t.mu.Unlock()
	return n0, nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := string(t.head)
	if t.cut {
		s += "\n...\n"
	}
	return CleanLog(s + string(t.buf))
}

// ---- encoder choice (tested once on this PC, then remembered)

type encChoice struct {
	name string
	noB  bool
}

var (
	encMu    sync.Mutex
	encCache = map[string]encChoice{}
)

func tryEncoder(enc string, noB bool) bool {
	c := hiddenCmd(FFmpegPath(), ProbeArgs(enc, noB)...)
	done := make(chan error, 1)
	if err := startTied(c); err != nil {
		return false
	}
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		return err == nil
	case <-time.After(20 * time.Second):
		_ = c.Process.Kill()
		return false
	}
}

// PickEncoder returns the best working encoder for "hevc" or "h264" (HEVC falls
// back to H.264 when the graphics card can't do it).
func PickEncoder(codec string) (name string, noB bool, err error) {
	encMu.Lock()
	defer encMu.Unlock()
	if c, ok := encCache[codec]; ok {
		return c.name, c.noB, nil
	}
	if !EngineReady() {
		return "", false, ErrNoEngine
	}
	order := encoderOrder[codec]
	if codec == "hevc" {
		order = append(append([]string{}, order[:len(order)-1]...), encoderOrder["h264"]...)
	}
	if codec == "av1" { // a hardware AV1 encoder, else on the processor
		order = append([]string{}, order...)
	}
	for _, enc := range order {
		if tryEncoder(enc, false) {
			encCache[codec] = encChoice{enc, false}
			return enc, false, nil
		}
		if strings.HasSuffix(enc, "_nvenc") && tryEncoder(enc, true) { // older GPUs: no B-frames
			encCache[codec] = encChoice{enc, true}
			return enc, true, nil
		}
	}
	return "", false, ErrNoEncoder
}

// ---- the recorder

type segment struct {
	n       int
	t0      float64
	file    string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	pipes   []*pipeSink
	tls     []*Timeline
	lat     []float64 // per track: recent worst capture latency (seconds)
	tlMu    sync.Mutex
	outTime float64
	size    int64
	started time.Time
	exited  chan struct{}
	stderr  *tail
}

// Recorder records the screen and the chosen sound sources.
type Recorder struct {
	lib      *Library
	OnStatus func(Status)
	OnDone   func(Clip, error)
	// Listen hears every sound track as it comes in (kind as in the settings:
	// input | allbut | app | output), to find strong moments. It must be quick.
	Listen func(kind string, frames []float32)

	mu        sync.Mutex
	active    bool
	starting  bool
	saving    bool
	cfg       config.RecSettings
	plan      Plan
	monitor   Monitor
	srcs      []*Source
	chains    []*Chain // per track: volume, ducking and level
	seg       *segment
	parts     []string
	partDur   []float64
	partSize  int64
	markers   []float64
	base      string
	game      string
	began     time.Time
	restarts  int
	quickFail int
	stopTick  chan struct{}
	replay    *replayCfg   // set for the instant-replay recorder
	trail     *CursorTrail // where the mouse is during the recording
}

// replayCfg is the instant-replay buffer: pieces kept in a temporary folder.
type replayCfg struct {
	seconds int
	dir     string
	saveMu  sync.Mutex
}

// New creates a recorder that keeps its clip list in dataDir.
func New(dataDir string) *Recorder { return &Recorder{lib: NewLibrary(dataDir)} }

// NewReplay creates the instant-replay recorder. It always captures into a
// rolling buffer in dir and adds saved replays to the shared clip list.
func NewReplay(lib *Library, dir string) *Recorder {
	return &Recorder{lib: lib, replay: &replayCfg{dir: dir, seconds: 60}}
}

// StartReplay starts the rolling buffer that keeps the last seconds.
func (r *Recorder) StartReplay(cfg config.RecSettings, seconds int, game string) error {
	if r.replay == nil {
		return errors.New("not a replay recorder")
	}
	_ = os.RemoveAll(r.replay.dir)
	if err := os.MkdirAll(r.replay.dir, 0o755); err != nil {
		return err
	}
	r.mu.Lock()
	r.replay.seconds = max(seconds, 10)
	r.mu.Unlock()
	// a real webcam opens for one program at a time: the buffer only uses a
	// virtual one (OBS Virtual Camera), which many programs can share
	if !strings.Contains(strings.ToLower(cfg.Cam.Device), "virtual") {
		cfg.Cam.Device = ""
	}
	return r.Start(cfg, game)
}

// ErrReplayEmpty means the buffer has nothing to save yet.
var ErrReplayEmpty = errors.New("replay buffer is empty")

// SaveReplay saves the last secs seconds of the buffer as a clip (no more than
// it holds), while the buffer keeps running. more, if any, fills in the clip
// before it goes on the list.
func (r *Recorder) SaveReplay(secs int, more func(*Clip)) (Clip, error) {
	if r.replay == nil {
		return Clip{}, errors.New("not a replay recorder")
	}
	r.replay.saveMu.Lock()
	defer r.replay.saveMu.Unlock()
	r.mu.Lock()
	active, cfg, plan, game, dir := r.active, r.cfg, r.plan, r.game, r.replay.dir
	if secs <= 0 || secs > r.replay.seconds {
		secs = r.replay.seconds
	}
	var trail CursorTrail
	kinds := TrackKinds(plan, cfg.Tracks)
	if r.trail != nil {
		now := r.elapsedLocked()
		trail = r.trail.Window(now-float64(secs), now)
	}
	r.mu.Unlock()
	if !active {
		return Clip{}, ErrReplayEmpty
	}
	files, _ := filepath.Glob(filepath.Join(dir, "rp*_*.mkv"))
	type fileAt struct {
		path string
		at   time.Time
		size int64
	}
	var list []fileAt
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && st.Size() > 0 {
			list = append(list, fileAt{f, st.ModTime(), st.Size()})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].at.Before(list[j].at) })
	need := secs/ReplaySegment + 2
	if len(list) > need {
		list = list[len(list)-need:]
	}
	if len(list) == 0 {
		return Clip{}, ErrReplayEmpty
	}
	var paths []string
	for _, f := range list {
		paths = append(paths, f.path)
	}
	stamp := time.Now()
	listFile := filepath.Join(dir, "save.txt")
	joined := filepath.Join(dir, "save.mkv")
	_ = os.WriteFile(listFile, []byte(ConcatList(paths)), 0o644)
	defer os.Remove(listFile)
	defer os.Remove(joined)
	if err := runFinish([]string{"-hide_banner", "-loglevel", "error", "-y", "-f", "concat", "-safe", "0", "-i", listFile, "-map", "0", "-c", "copy", joined}); err != nil {
		return Clip{}, fmt.Errorf("replay join: %w", err)
	}
	folder := SaveDir(cfg.Folder, game, cfg.ByGame)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return Clip{}, ErrNoFolder
	}
	base := filepath.Join(folder, BaseName(game, stamp)+" Replay")
	out := UniquePath(base + ".mp4")
	hevc := strings.HasPrefix(plan.Encoder, "hevc")
	titles := plan.TrackTitles()
	if err := finishTo(ReplayCutArgs(joined, secs, savingPath(base), hevc, titles), base, out); err != nil {
		return Clip{}, fmt.Errorf("replay cut: %w", err)
	}
	w, h, _ := plan.outSize()
	codec := clipCodec(plan.Encoder)
	clip := Clip{File: out, Title: strings.TrimSuffix(filepath.Base(out), ".mp4"), Game: GameLabel(game), Replay: true,
		Date: stamp.Format("2006-01-02 15:04"), Duration: float64(min(secs, len(list)*ReplaySegment)), Tracks: titles, Codec: codec, Width: w, Height: h,
		Kinds: kinds, FPS: plan.FPS, Cam: plan.camRect()}
	if st, err := os.Stat(out); err == nil {
		clip.Size = st.Size()
	}
	if got := float64(min(secs, len(list)*ReplaySegment)); got < float64(secs) { // a short buffer: the trail starts later
		trail = trail.Window(float64(secs)-got, float64(secs))
	}
	if !trail.Empty() {
		if p := CursorFile(r.lib.Dir(), out); trail.Save(p) == nil {
			clip.Cursor = p
		}
	}
	if more != nil {
		more(&clip)
	}
	r.lib.Add(clip)
	config.Logf(i18n.T("انحفظت الإعادة الفورية: %s"), out)
	return clip, nil
}

// Library is the clip list.
func (r *Recorder) Library() *Library { return r.lib }

// Active reports whether a recording is running (or being started/saved).
func (r *Recorder) Active() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active || r.starting || r.saving
}

// Status is the current state for the UI.
func (r *Recorder) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.statusLocked()
}

func (r *Recorder) statusLocked() Status {
	st := Status{State: "idle", Encoder: r.plan.Encoder, Monitor: r.monitor.Name, Markers: len(r.markers), Restarts: r.restarts}
	switch {
	case r.saving:
		st.State = "saving"
	case r.starting:
		st.State = "starting"
	case r.active:
		st.State = "recording"
		st.Elapsed = r.elapsedLocked()
		if st.Elapsed <= 0 {
			st.State = "starting"
		}
		st.Size = r.partSize
		if r.seg != nil {
			st.Size += r.seg.size
		}
	}
	for _, s := range r.srcs {
		st.Sources = append(st.Sources, s.Status())
	}
	if r.base != "" {
		st.File = r.base + ".mp4"
	}
	return st
}

func (r *Recorder) elapsedLocked() float64 {
	e := 0.0
	for _, d := range r.partDur {
		e += d
	}
	if r.seg != nil {
		cur := preciseNow() - r.seg.t0 - leadIn
		if cur > 0 {
			e += cur
		}
	}
	return e
}

func (r *Recorder) emit() {
	if f := r.OnStatus; f != nil {
		f(r.Status())
	}
}

// Start begins a recording; game is the running game's exe (for the file name).
// It returns quickly; problems found later are reported through OnDone.
func (r *Recorder) Start(cfg config.RecSettings, game string) error {
	r.mu.Lock()
	if r.active || r.starting || r.saving {
		r.mu.Unlock()
		return nil
	}
	r.starting = true
	r.mu.Unlock()
	r.emit()
	err := r.start(cfg, game)
	r.mu.Lock()
	r.starting = false
	r.mu.Unlock()
	if err != nil {
		r.cleanupSources()
	}
	r.emit()
	return err
}

func (r *Recorder) start(cfg config.RecSettings, game string) error {
	if !EngineReady() {
		return ErrNoEngine
	}
	if cfg.Folder == "" {
		return ErrNoFolder
	}
	folder := SaveDir(cfg.Folder, game, cfg.ByGame)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return ErrNoFolder
	}
	mon, ok := PickMonitor(Monitors(), cfg.Monitor)
	if !ok {
		return ErrNoScreen
	}
	enc, noB, err := PickEncoder(cfg.Codec)
	if err != nil {
		return err
	}
	plan := Plan{LeadIn: leadIn, Output: mon.Output, SrcW: mon.W, SrcH: mon.H, Height: cfg.Height, FPS: cfg.FPS,
		Encoder: enc, NoBFrame: noB, Quality: cfg.Quality, Cursor: cfg.Cursor, Mix: cfg.Mix}
	plan.SoftScale = plan.NeedsSoftScale()
	if cfg.Cam.Device != "" {
		beforeCamera() // the live preview lets go of the camera first
		if err := CameraOK(cfg.Cam.Device); err == nil {
			w, h, _ := plan.outSize()
			x, y, cw, ch := CamRect(cfg.Cam.Pos, cfg.Cam.Size, w, h)
			plan.Cam = &CamIn{Device: cfg.Cam.Device, X: x, Y: y, W: cw, H: ch}
		} else {
			config.Logf(i18n.T("الكاميرا «%s» ما اشتغلت (يمكن برنامج ثاني ماخذها)، فبيتصوّر بدونها"), cfg.Cam.Device)
		}
	}
	for _, t := range cfg.Tracks {
		plan.Audio = append(plan.Audio, AudioIn{Title: t.Name})
	}
	r.mu.Lock()
	r.cfg, r.plan, r.monitor, r.game = cfg, plan, mon, game
	r.base = filepath.Join(folder, BaseName(game, time.Now()))
	if r.replay != nil {
		r.base = filepath.Join(r.replay.dir, "rp")
	}
	r.parts, r.partDur, r.partSize, r.markers = nil, nil, 0, nil
	r.restarts, r.quickFail = 0, 0
	r.began = time.Now()
	r.srcs = nil
	r.chains = NewChains(cfg.Tracks, cfg.Duck)
	r.trail = &CursorTrail{W: mon.W, H: mon.H}
	for i, t := range cfg.Tracks {
		idx := i
		r.srcs = append(r.srcs, StartSource(t.Kind, t.Target, func(at float64, f []float32) { r.deliver(idx, at, f) }))
	}
	r.active = true
	r.stopTick = make(chan struct{})
	r.mu.Unlock()
	if err := r.startSegment(); err != nil {
		r.mu.Lock()
		r.active = false
		close(r.stopTick)
		r.mu.Unlock()
		return err
	}
	go r.ticker()
	if r.replay != nil {
		config.Logf(i18n.T("الإعادة الفورية شغّالة: تحفظ آخر %d ثانية (%s)"), r.replay.seconds, enc)
		return nil
	}
	config.Logf(i18n.T("بدأ التسجيل: %s (%s، %dx%d، %d fps)"), filepath.Base(r.base), enc, mon.W, mon.H, cfg.FPS)
	return nil
}

func (r *Recorder) cleanupSources() {
	r.mu.Lock()
	srcs := r.srcs
	r.srcs = nil
	r.mu.Unlock()
	for _, s := range srcs {
		s.Stop()
	}
}

// deliver places one captured packet on the current segment's timeline.
func (r *Recorder) deliver(idx int, at float64, frames []float32) {
	r.mu.Lock()
	seg := r.seg
	var c *Chain
	if idx < len(r.chains) {
		c = r.chains[idx]
	}
	r.mu.Unlock()
	if c != nil {
		c.Process(frames, time.Now()) // the track's volume, ducking, and its level for the meter
	}
	if r.Listen != nil {
		r.mu.Lock()
		kind := ""
		if idx < len(r.cfg.Tracks) {
			kind = r.cfg.Tracks[idx].Kind
		}
		r.mu.Unlock()
		r.Listen(kind, frames)
	}
	if seg == nil || idx >= len(seg.tls) {
		return
	}
	lat := preciseNow() - (at + float64(len(frames)/channels)/sampleRate)
	seg.tlMu.Lock()
	seg.tls[idx].Push(at-seg.t0, frames)
	if lat > seg.lat[idx] {
		seg.lat[idx] = lat
	}
	seg.tlMu.Unlock()
}

// Levels returns each track's loudest sample since the last call (0..1).
func (r *Recorder) Levels() []float32 {
	r.mu.Lock()
	cs := r.chains
	active := r.active
	r.mu.Unlock()
	if !active {
		return nil
	}
	return Peaks(Meters(cs))
}

// SetGain changes one track's volume while recording.
func (r *Recorder) SetGain(idx int, g float32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if idx >= 0 && idx < len(r.chains) {
		r.chains[idx].Meter.SetGain(g)
	}
}

// LevelMonitor listens to the tracks without recording, so the Recording page
// can show their levels before a recording starts.
type LevelMonitor struct {
	srcs   []*Source
	chains []*Chain
}

// StartMonitor opens every track's sound source for the level bars.
func StartMonitor(tracks []config.RecTrack, duckPercent int) *LevelMonitor {
	m := &LevelMonitor{chains: NewChains(tracks, duckPercent)}
	for i, t := range tracks {
		c := m.chains[i]
		m.srcs = append(m.srcs, StartSource(t.Kind, t.Target, func(_ float64, f []float32) { c.Process(f, time.Now()) }))
	}
	return m
}

// Levels returns each track's loudest sample since the last call.
func (m *LevelMonitor) Levels() []float32 { return Peaks(Meters(m.chains)) }

// SetGain changes one track's volume on the meter.
func (m *LevelMonitor) SetGain(idx int, g float32) {
	if idx >= 0 && idx < len(m.chains) {
		m.chains[idx].Meter.SetGain(g)
	}
}

// Stop closes the sound sources.
func (m *LevelMonitor) Stop() {
	for _, s := range m.srcs {
		s.Stop()
	}
}

// ticker keeps quiet sources moving (silence) and reports the status.
func (r *Recorder) ticker() {
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	n := 0
	for {
		select {
		case <-r.stopTick:
			return
		case <-t.C:
		}
		r.mu.Lock()
		seg := r.seg
		r.mu.Unlock()
		if seg != nil {
			now := preciseNow() - seg.t0
			seg.tlMu.Lock()
			for i, tl := range seg.tls {
				// fill silence only behind the slowest real packet seen lately,
				// and never more than 90 ms behind: FFmpeg pauses inputs that
				// fall 100 ms behind the others
				lag := min(max(seg.lat[i]+0.012, 0.030), 0.090)
				tl.Tick(now, lag)
				seg.lat[i] *= 0.995 // forget old spikes over a few seconds
			}
			seg.tlMu.Unlock()
		}
		if n%2 == 0 { // the mouse, 25 times a second
			r.sampleCursor()
		}
		if n++; n%25 == 0 { // twice a second
			r.emit()
		}
	}
}

var procGetCursorInfo = user32.NewProc("GetCursorInfo")

type cursorInfo struct {
	Size   uint32
	Flags  uint32
	Cursor uintptr
	X, Y   int32
}

// sampleCursor notes where the mouse is (-1 when hidden, as in most shooters).
func (r *Recorder) sampleCursor() {
	ci := cursorInfo{Size: uint32(unsafe.Sizeof(cursorInfo{}))}
	x, y := -1, -1
	if ok, _, _ := procGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); ok != 0 && ci.Flags&1 != 0 {
		x, y = int(ci.X), int(ci.Y)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.trail == nil || r.seg == nil {
		return
	}
	t := r.elapsedLocked()
	if x >= 0 {
		x, y = x-r.monitor.X, y-r.monitor.Y
	}
	r.trail.Add(t, x, y)
	if r.replay != nil && len(r.trail.T)%500 == 0 {
		r.trail.DropBefore(t - float64(r.replay.seconds) - 30)
	}
}

func (r *Recorder) startSegment() error {
	r.mu.Lock()
	n := len(r.parts) + 1
	if r.seg != nil {
		n = r.seg.n + 1
	}
	plan := r.plan
	plan.Audio = append([]AudioIn(nil), r.plan.Audio...) // each part gets its own pipe names
	base := r.base
	r.mu.Unlock()

	seg := &segment{n: n, file: PartPath(base, n), stderr: &tail{}, exited: make(chan struct{})}
	r.mu.Lock()
	if r.replay != nil { // a rolling set of short pieces instead of one file
		seg.file = fmt.Sprintf("%s%d_%%03d.mkv", base, n)
		plan.Segment, plan.Wrap = ReplaySegment, ReplayWrap(r.replay.seconds)
	}
	r.mu.Unlock()
	stamp := time.Now().UnixNano()
	for i := range plan.Audio {
		name := fmt.Sprintf(`\\.\pipe\SmileBooster-rec-%d-%d-%d`, os.Getpid(), stamp, i)
		p, err := newPipeSink(name)
		if err != nil {
			for _, q := range seg.pipes {
				q.Close()
			}
			return fmt.Errorf("pipe: %w", err)
		}
		plan.Audio[i].Pipe = name
		seg.pipes = append(seg.pipes, p)
		sink := p
		seg.tls = append(seg.tls, NewTimeline(sink.Write))
		seg.lat = append(seg.lat, 0.03)
	}
	plan.Out = seg.file
	seg.t0 = preciseNow() // the shared clock origin; FFmpeg is started right now
	plan.T0 = seg.t0
	cmd := hiddenCmd(FFmpegPath(), plan.Args()...)
	cmd.SysProcAttr.CreationFlags |= aboveNormalPrio // capture timing matters more than background apps
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	cmd.Stderr = seg.stderr
	seg.cmd, seg.stdin = cmd, stdin
	r.mu.Lock()
	r.seg = seg
	r.mu.Unlock()
	seg.started = time.Now()
	if err := startTied(cmd); err != nil {
		r.mu.Lock()
		r.seg = nil
		r.mu.Unlock()
		for _, p := range seg.pipes {
			p.Close()
		}
		close(seg.exited) // nobody may wait for a process that never started
		return fmt.Errorf("ffmpeg: %w", err)
	}
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			r.mu.Lock()
			ParseProgress(sc.Text(), &seg.outTime, &seg.size)
			r.mu.Unlock()
		}
	}()
	go func() {
		_ = cmd.Wait()
		restart := r.partEnded(seg) // the part is on the list before anyone waiting sees "exited"
		close(seg.exited)
		if restart {
			r.restartAfter(seg)
		}
	}()
	return nil
}

// partEnded runs when an FFmpeg process exits: the part is kept, and it
// reports whether the exit was unexpected (the recording is still running).
func (r *Recorder) partEnded(seg *segment) bool {
	for _, p := range seg.pipes {
		p.Close()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seg != seg {
		return false
	}
	r.addPartLocked(seg)
	if !r.active {
		return false
	}
	r.seg = nil
	return true
}

// restartAfter starts a new part after FFmpeg stopped on its own (e.g. a game
// switched the screen mode and Windows reset the screen capture). The parts
// are joined into one file at the end.
func (r *Recorder) restartAfter(seg *segment) {
	r.mu.Lock()
	if time.Since(seg.started) < 4*time.Second {
		r.quickFail++
	} else {
		r.quickFail = 0
	}
	fatal := r.quickFail >= 3 || r.restarts >= 100
	// a path that keeps failing in the first seconds: try the simpler one (frames
	// scaled on the CPU) before giving up
	softNow := false
	if r.quickFail >= 2 && !r.plan.SoftScale {
		r.plan.SoftScale, r.quickFail, fatal, softNow = true, 0, false, true
	}
	r.restarts++
	r.mu.Unlock()
	log := seg.stderr.String()
	config.Logf(i18n.T("محرّك التصوير وقف (جزء %d): %s"), seg.n, ErrorSummary(log))
	if softNow {
		config.Logf("%s", i18n.T("التصوير يجرّب طريقة أبسط: الصورة تتجهز بالمعالج بدل كرت الشاشة"))
	}
	if fatal {
		r.finish(fmt.Errorf("engine: %s", lastLines(log, 3)))
		return
	}
	time.Sleep(300 * time.Millisecond)
	r.mu.Lock()
	still := r.active
	r.mu.Unlock()
	if !still {
		return
	}
	if err := r.startSegment(); err != nil {
		r.finish(err)
	}
}

func (r *Recorder) addPartLocked(seg *segment) {
	if st, err := os.Stat(seg.file); err == nil && st.Size() > 4096 && seg.outTime > 0 {
		r.parts = append(r.parts, seg.file)
		r.partDur = append(r.partDur, seg.outTime)
		r.partSize += st.Size()
	} else {
		_ = os.Remove(seg.file)
	}
}

func lastLines(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, " | ")
}

// Marker remembers the current moment (shown as a chapter and in the clip list).
func (r *Recorder) Marker() bool {
	r.mu.Lock()
	if !r.active || r.seg == nil {
		r.mu.Unlock()
		return false
	}
	e := r.elapsedLocked()
	r.markers = append(r.markers, e)
	r.mu.Unlock()
	r.emit()
	return true
}

// MarkerAgo marks a moment that was some seconds ago.
func (r *Recorder) MarkerAgo(sec float64) bool {
	r.mu.Lock()
	if !r.active || r.seg == nil {
		r.mu.Unlock()
		return false
	}
	e := max(0, r.elapsedLocked()-sec)
	for _, m := range r.markers { // the user marked it already
		if m > e-8 && m < e+15 {
			r.mu.Unlock()
			return false
		}
	}
	r.markers = append(r.markers, e)
	sort.Float64s(r.markers)
	r.mu.Unlock()
	r.emit()
	return true
}

// Screenshot saves the recorded screen as it is now, as a PNG, and puts it on
// the clip list.
func Screenshot(lib *Library, cfg config.RecSettings, game string) (Clip, error) {
	if !EngineReady() {
		return Clip{}, ErrNoEngine
	}
	if cfg.Folder == "" {
		return Clip{}, ErrNoFolder
	}
	mon, ok := PickMonitor(Monitors(), cfg.Monitor)
	if !ok {
		return Clip{}, ErrNoScreen
	}
	folder := SaveDir(cfg.Folder, game, cfg.ByGame)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return Clip{}, ErrNoFolder
	}
	now := time.Now()
	out := UniquePath(filepath.Join(folder, BaseName(game, now)+".png"))
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	defer stop()
	if _, err := RunFFmpeg(ctx, ShotArgs(mon.Output, cfg.Cursor, out), nil); err != nil {
		_ = os.Remove(out)
		return Clip{}, err
	}
	st, err := os.Stat(out)
	if err != nil || st.Size() == 0 {
		return Clip{}, errors.New("no picture")
	}
	c := Clip{File: out, Title: strings.TrimSuffix(filepath.Base(out), ".png"), Game: GameLabel(game), Shot: true,
		Date: now.Format("2006-01-02 15:04"), Size: st.Size(), Width: mon.W, Height: mon.H}
	lib.Add(c)
	return c, nil
}

// Stop ends the recording and saves the MP4 (in the background).
func (r *Recorder) Stop() {
	r.mu.Lock()
	if !r.active {
		r.mu.Unlock()
		return
	}
	r.mu.Unlock()
	go r.finish(nil)
}

// finish stops everything and turns the parts into the final file.
func (r *Recorder) finish(cause error) {
	r.mu.Lock()
	if !r.active {
		r.mu.Unlock()
		return
	}
	r.active = false
	r.saving = true
	seg := r.seg
	close(r.stopTick)
	r.mu.Unlock()
	r.emit()

	if seg != nil {
		_, _ = seg.stdin.Write([]byte("q")) // FFmpeg finishes the file cleanly
		select {
		case <-seg.exited:
		case <-time.After(1500 * time.Millisecond):
			for _, p := range seg.pipes { // let FFmpeg see the end of the audio
				p.Close()
			}
			select {
			case <-seg.exited:
			case <-time.After(10 * time.Second):
				if seg.cmd.Process != nil {
					_ = seg.cmd.Process.Kill()
				}
				<-seg.exited
			}
		}
	}
	r.cleanupSources()

	r.mu.Lock()
	parts, durs := r.parts, r.partDur
	markers := append([]float64(nil), r.markers...)
	base, plan, game, mon := r.base, r.plan, r.game, r.monitor
	trail := r.trail
	kinds := TrackKinds(plan, r.cfg.Tracks)
	r.seg, r.trail = nil, nil
	r.mu.Unlock()

	if r.replay != nil { // stopping the buffer throws it away; saves happen while it runs
		r.mu.Lock()
		r.saving = false
		r.mu.Unlock()
		_ = os.RemoveAll(r.replay.dir)
		r.emit()
		return
	}
	clip, err := r.finalize(base, parts, durs, markers, plan, game, mon, trail, kinds)
	if cause != nil && (err == nil || errors.Is(err, ErrTooShort)) {
		err = cause // say why it stopped (what was recorded is saved)
	}
	r.mu.Lock()
	r.saving = false
	r.mu.Unlock()
	r.emit()
	if f := r.OnDone; f != nil {
		f(clip, err)
	}
}

func (r *Recorder) finalize(base string, parts []string, durs []float64, markers []float64, plan Plan, game string, mon Monitor, trail *CursorTrail, kinds []string) (Clip, error) {
	total := 0.0
	for _, d := range durs {
		total += d
	}
	if len(parts) == 0 || total < 0.5 {
		for _, p := range parts {
			_ = os.Remove(p)
		}
		return Clip{}, ErrTooShort
	}
	out := UniquePath(base + ".mp4")
	list, single := parts[0], len(parts) == 1
	var tmp []string
	if !single {
		list = base + ".parts.txt"
		_ = os.WriteFile(list, []byte(ConcatList(parts)), 0o644)
		tmp = append(tmp, list)
	}
	// Markers stay in the clip list (and the trimmer), not in the MP4: chapters
	// add a text track to MP4 files that editing apps such as CapCut can trip over.
	chapters := ""
	defer func() {
		for _, f := range tmp {
			_ = os.Remove(f)
		}
	}()
	hevc := strings.HasPrefix(plan.Encoder, "hevc")
	titles := plan.TrackTitles()
	if err := finishTo(FinishArgs(list, single, chapters, savingPath(base), hevc, titles), base, out); err != nil {
		config.Logf(i18n.T("ما قدرنا نجهّز ملف MP4، الأجزاء محفوظة: %s"), strings.Join(parts, ", "))
		return Clip{}, fmt.Errorf("finish: %w", err)
	}
	for _, p := range parts {
		_ = os.Remove(p)
	}
	w, h, _ := plan.outSize()
	codec := clipCodec(plan.Encoder)
	st, _ := os.Stat(out)
	clip := Clip{File: out, Title: strings.TrimSuffix(filepath.Base(out), ".mp4"), Game: GameLabel(game),
		Date: time.Now().Format("2006-01-02 15:04"), Duration: total, Markers: markers, Tracks: titles,
		Codec: codec, Width: w, Height: h, Kinds: kinds, FPS: plan.FPS, Cam: plan.camRect()}
	if st != nil {
		clip.Size = st.Size()
	}
	if trail != nil && !trail.Empty() {
		if p := CursorFile(r.lib.Dir(), out); trail.Save(p) == nil {
			clip.Cursor = p
		}
	}
	r.lib.Add(clip)
	config.Logf(i18n.T("انحفظ التسجيل: %s (%.0f ثانية)"), out, total)
	return clip, nil
}

// camRect is where the webcam sits in the recording (nil without one).
func (p Plan) camRect() *Rect {
	if p.Cam == nil {
		return nil
	}
	return &Rect{X: p.Cam.X, Y: p.Cam.Y, W: p.Cam.W, H: p.Cam.H}
}

var (
	camMu sync.Mutex
	camAt = map[string]time.Time{} // when each camera last opened fine
	reCam = regexp.MustCompile(`"([^"]+)"\s*\(video\)`)
)

// Cameras lists the webcams Windows offers (DirectShow names), including
// virtual ones such as "OBS Virtual Camera".
func Cameras() []string {
	if !EngineReady() {
		return nil
	}
	log, _ := RunFFmpeg(context.Background(), []string{"-hide_banner", "-list_devices", "true", "-f", "dshow", "-i", "dummy"}, nil)
	var out []string
	seen := map[string]bool{}
	for _, m := range reCam.FindAllStringSubmatch(log, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// CameraOK opens the camera for one frame (a camera another program holds
// can't be opened). A camera that worked in the last two minutes isn't tried again.
func CameraOK(name string) error {
	camMu.Lock()
	ok := time.Since(camAt[name]) < 2*time.Minute
	camMu.Unlock()
	if ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := RunFFmpeg(ctx, []string{"-hide_banner", "-loglevel", "error", "-f", "dshow", "-i", "video=" + name, "-frames:v", "1", "-f", "null", "-"}, nil); err != nil {
		return err
	}
	camMu.Lock()
	camAt[name] = time.Now()
	camMu.Unlock()
	return nil
}

// TrackKinds says what each audio track of a recording holds, in file order.
func TrackKinds(plan Plan, tracks []config.RecTrack) []string {
	var k []string
	if plan.Mix && len(plan.Audio) > 1 {
		k = append(k, "mix")
	}
	for i := range plan.Audio {
		if i < len(tracks) {
			k = append(k, tracks[i].Kind)
		} else {
			k = append(k, "")
		}
	}
	return k
}

// RunFFmpeg runs the engine hidden and tied to this program (it can't outlive
// it). onLine gets each line printed on standard output (the -progress
// report). It returns what the engine printed on standard error (the end of
// it when it is long), which analysis filters write their findings to.
func RunFFmpeg(ctx context.Context, args []string, onLine func(string)) (string, error) {
	return runFFmpeg(ctx, hiddenCmd(FFmpegPath(), args...), onLine)
}

// RunFFmpegLow is RunFFmpeg for work that can wait: everything else on the PC
// gets the processor first.
func RunFFmpegLow(ctx context.Context, args []string, onLine func(string)) (string, error) {
	c := hiddenCmd(FFmpegPath(), args...)
	c.SysProcAttr.CreationFlags |= windows.BELOW_NORMAL_PRIORITY_CLASS
	return runFFmpeg(ctx, c, onLine)
}

func runFFmpeg(ctx context.Context, c *exec.Cmd, onLine func(string)) (string, error) {
	var errBuf capBuf
	c.Stderr = &errBuf
	out, err := c.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := startTied(c); err != nil {
		return "", err
	}
	done := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			if onLine != nil {
				onLine(sc.Text())
			}
		}
		close(done)
	}()
	stop := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = c.Process.Kill()
		case <-stop:
		}
	}()
	<-done
	err = c.Wait()
	close(stop)
	if ctx.Err() != nil {
		return errBuf.String(), ctx.Err()
	}
	if err != nil {
		return errBuf.String(), fmt.Errorf("%v: %s", err, lastLines(errBuf.String(), 3))
	}
	return errBuf.String(), nil
}

// capBuf keeps what a program prints, up to 8 MB (the rest is dropped).
type capBuf struct {
	mu sync.Mutex
	b  []byte
}

func (c *capBuf) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if room := 8<<20 - len(c.b); room > 0 {
		c.b = append(c.b, p[:min(len(p), room)]...)
	}
	return len(p), nil
}

func (c *capBuf) String() string { c.mu.Lock(); defer c.mu.Unlock(); return string(c.b) }

// clipCodec names the video format for the clip list.
func clipCodec(enc string) string {
	switch {
	case strings.HasPrefix(enc, "hevc"):
		return "hevc"
	case strings.HasPrefix(enc, "av1") || enc == "libsvtav1":
		return "av1"
	}
	return "h264"
}

func init() {
	// the clip list is shared with the studio, which runs as its own process
	name, _ := windows.UTF16PtrFromString(`Local\SmileBoosterClipList`)
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		return
	}
	crossLock = func() func() {
		if r, _ := windows.WaitForSingleObject(h, 5000); r == windows.WAIT_OBJECT_0 || r == windows.WAIT_ABANDONED {
			return func() { _ = windows.ReleaseMutex(h) }
		}
		return func() {}
	}
}

// Thumb saves one frame of a clip (at seconds) as a small JPEG.
func Thumb(file string, at float64, width int, out string) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	c := hiddenCmd(FFmpegPath(), "-hide_banner", "-loglevel", "error", "-y", "-ss", fmt.Sprintf("%.2f", at), "-i", file,
		"-frames:v", "1", "-vf", fmt.Sprintf("scale=%d:-2", width), "-q:v", "4", out)
	t := &tail{}
	c.Stderr = t
	if err := startTied(c); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("%v: %s", err, lastLines(t.String(), 2))
		}
		return nil
	case <-time.After(20 * time.Second):
		_ = c.Process.Kill()
		return errors.New("timeout")
	}
}

// savingPath is where the MP4 is written until it is complete.
func savingPath(base string) string { return base + ".saving.mp4" }

// finishTo runs the remux into the temporary file and renames it when done, so
// a half-written MP4 never looks like a finished recording.
func finishTo(args []string, base, out string) error {
	tmp := savingPath(base)
	if err := runFinish(args); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, out)
}

func runFinish(args []string) error {
	c := hiddenCmd(FFmpegPath(), args...)
	t := &tail{}
	c.Stderr = t
	if err := startTied(c); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("%v: %s", err, lastLines(t.String(), 3))
		}
		return nil
	case <-time.After(30 * time.Minute):
		_ = c.Process.Kill()
		return errors.New("timeout")
	}
}

// Recover turns recordings left unfinished (crash, power cut) into MP4 files.
func (r *Recorder) Recover(folder string) []Clip {
	if folder == "" || !EngineReady() {
		return nil
	}
	r.mu.Lock()
	current := r.base
	r.mu.Unlock()
	var out []Clip
	for base, parts := range LeftoverParts(folder) {
		if strings.EqualFold(base, current) {
			continue
		}
		mp4 := UniquePath(base + ".mp4")
		list, single := parts[0], len(parts) == 1
		if !single {
			list = base + ".parts.txt"
			_ = os.WriteFile(list, []byte(ConcatList(parts)), 0o644)
		}
		err := finishTo(FinishArgs(list, single, "", savingPath(base), false, nil), base, mp4)
		if !single {
			_ = os.Remove(list)
		}
		if err != nil {
			config.Logf(i18n.T("ما قدرنا نصلّح التسجيل الناقص %s: %v"), base, err)
			continue
		}
		for _, p := range parts {
			_ = os.Remove(p)
		}
		st, _ := os.Stat(mp4)
		c := Clip{File: mp4, Title: strings.TrimSuffix(filepath.Base(mp4), ".mp4"), Date: time.Now().Format("2006-01-02 15:04")}
		if st != nil {
			c.Size = st.Size()
		}
		r.lib.Add(c)
		out = append(out, c)
		config.Logf(i18n.T("تم إصلاح تسجيل ما اكتمل: %s"), mp4)
	}
	return out
}
