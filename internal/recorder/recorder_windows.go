//go:build windows

package recorder

import (
	"bufio"
	"errors"
	"fmt"
	"gamebooster/internal/i18n"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
	return len(p), nil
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

	mu        sync.Mutex
	active    bool
	starting  bool
	saving    bool
	cfg       config.RecSettings
	plan      Plan
	monitor   Monitor
	srcs      []*Source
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
}

// New creates a recorder that keeps its clip list in dataDir.
func New(dataDir string) *Recorder { return &Recorder{lib: NewLibrary(dataDir)} }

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
	if err := os.MkdirAll(cfg.Folder, 0o755); err != nil {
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
	for _, t := range cfg.Tracks {
		plan.Audio = append(plan.Audio, AudioIn{Title: t.Name})
	}
	r.mu.Lock()
	r.cfg, r.plan, r.monitor, r.game = cfg, plan, mon, game
	r.base = filepath.Join(cfg.Folder, BaseName(game, time.Now()))
	r.parts, r.partDur, r.partSize, r.markers = nil, nil, 0, nil
	r.restarts, r.quickFail = 0, 0
	r.began = time.Now()
	r.srcs = nil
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
	r.mu.Unlock()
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
		if n++; n%25 == 0 { // twice a second
			r.emit()
		}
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
	r.seg = nil
	r.mu.Unlock()

	clip, err := r.finalize(base, parts, durs, markers, plan, game, mon)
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

func (r *Recorder) finalize(base string, parts []string, durs []float64, markers []float64, plan Plan, game string, mon Monitor) (Clip, error) {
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
	codec := "h264"
	if hevc {
		codec = "hevc"
	}
	st, _ := os.Stat(out)
	clip := Clip{File: out, Title: strings.TrimSuffix(filepath.Base(out), ".mp4"), Game: GameLabel(game),
		Date: time.Now().Format("2006-01-02 15:04"), Duration: total, Markers: markers, Tracks: titles,
		Codec: codec, Width: w, Height: h}
	if st != nil {
		clip.Size = st.Size()
	}
	r.lib.Add(clip)
	config.Logf(i18n.T("انحفظ التسجيل: %s (%.0f ثانية)"), out, total)
	return clip, nil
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
