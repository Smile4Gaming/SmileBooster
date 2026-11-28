//go:build e2e && !windows

// End-to-end sync test against a real FFmpeg (Linux build of the same version
// the app ships). It runs the exact command the recorder builds, with only the
// screen source swapped for a raw-video pipe: a program writes a white flash
// and a beep at the same wall-clock instants (video like ddagrab: stamped by
// FFmpeg on arrival; audio like WASAPI: timed packets through Timeline), then
// measures the flash/beep offsets in the finished file.
//
//	FFMPEG=/path/to/ffmpeg go test -tags e2e -run TestE2ESync -v ./internal/recorder/
package recorder

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const vw, vh, vfps = 160, 120, 60

func wall() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// fifoSink buffers the stream until FFmpeg opens the pipe, like pipeSink on Windows.
type fifoSink struct {
	mu   sync.Mutex
	cond *sync.Cond
	buf  []byte
	done bool
}

func newFifoSink(path string) *fifoSink {
	s := &fifoSink{buf: WAVHeader()}
	s.cond = sync.NewCond(&s.mu)
	go func() {
		f, err := os.OpenFile(path, os.O_WRONLY, 0) // blocks until FFmpeg opens it
		if err != nil {
			return
		}
		defer f.Close()
		for {
			s.mu.Lock()
			for len(s.buf) == 0 && !s.done {
				s.cond.Wait()
			}
			b := s.buf
			s.buf = nil
			done := s.done
			s.mu.Unlock()
			if len(b) > 0 {
				if _, err := f.Write(b); err != nil {
					return
				}
			}
			if done {
				return
			}
		}
	}()
	return s
}

func (s *fifoSink) write(b []byte) {
	s.mu.Lock()
	s.buf = append(s.buf, b...)
	s.mu.Unlock()
	s.cond.Signal()
}

func (s *fifoSink) close() { s.mu.Lock(); s.done = true; s.mu.Unlock(); s.cond.Signal() }

func TestE2ESync(t *testing.T) {
	ff := os.Getenv("FFMPEG")
	if ff == "" {
		t.Skip("set FFMPEG")
	}
	dir := t.TempDir()
	vpipe := filepath.Join(dir, "v")
	apipes := []string{filepath.Join(dir, "a1"), filepath.Join(dir, "a2"), filepath.Join(dir, "a3")}
	for _, p := range append([]string{vpipe}, apipes...) {
		if err := syscall.Mkfifo(p, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out.mkv")
	flashes := []float64{2.0, 3.0, 4.5} // seconds after T0
	if os.Getenv("E2E_SECS") != "" {
		flashes = []float64{2.0, 9.0, 17.5, 26.0}
	}
	const lead = 1.0
	t0 := wall()
	p := Plan{T0: t0, LeadIn: lead, SrcW: vw, SrcH: vh, FPS: vfps, Encoder: "hevc_nvenc", Quality: "balanced", Mix: true,
		Out: out, Audio: []AudioIn{{apipes[0], "Game"}, {apipes[1], "Mic"}, {apipes[2], "Discord"}}}
	args := p.Args()
	// swap the screen source and the GPU encoder for test equivalents
	for i := range args {
		if args[i] == "lavfi" && strings.HasPrefix(args[i+2], "ddagrab=") {
			args = append(args[:i-1], append([]string{"-f", "rawvideo", "-pixel_format", "gray", "-video_size", "160x120",
				"-framerate", "60", "-i", vpipe}, args[i+3:]...)...)
			break
		}
	}
	venc := VideoArgs("hevc_nvenc", "balanced", vfps, vh, false)
	for i := range args {
		if args[i] == "-c:v" {
			args = append(args[:i], append([]string{"-c:v", "ffv1"}, args[i+len(venc):]...)...)
			break
		}
	}
	cmd := exec.Command(ff, args...)
	stdin, _ := cmd.StdinPipe()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	cmd.Stdout = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	// --- video: frames on a real-time schedule, white during a flash
	vOpen := make(chan *os.File, 1)
	go func() { f, _ := os.OpenFile(vpipe, os.O_WRONLY, 0); vOpen <- f }()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		f := <-vOpen
		defer f.Close()
		frame := make([]byte, vw*vh)
		for k := 0; ; k++ {
			at := t0 + 0.2 + float64(k)/vfps
			if d := at - wall(); d > 0 {
				time.Sleep(time.Duration(d * 1e9))
			}
			select {
			case <-stop:
				return
			default:
			}
			now := wall() - t0
			v := byte(0)
			for _, fl := range flashes {
				if now >= fl && now < fl+0.050 {
					v = 255
				}
			}
			for i := range frame {
				frame[i] = v
			}
			w0 := wall()
			if _, err := f.Write(frame); err != nil {
				return
			}
			if d := wall() - w0; d > 0.03 {
				t.Logf("video write %d blocked %.0f ms at %.2fs", k, d*1000, w0-t0)
			}
		}
	}()

	// --- audio: like WASAPI, 10 ms packets stamped with their capture time.
	// track 0: continuous (game), beeps; track 1: continuous mic, beeps, clock +150 ppm;
	// track 2: only sends packets around the beeps (discord: silence in between)
	sinks := make([]*fifoSink, 3)
	tls := make([]*Timeline, 3)
	for i := range sinks {
		sinks[i] = newFifoSink(apipes[i])
		s := sinks[i]
		tls[i] = NewTimeline(s.write)
	}
	beepAt := func(sec float64) bool {
		for _, fl := range flashes {
			if sec >= fl && sec < fl+0.050 {
				return true
			}
		}
		return false
	}
	makePacket := func(start float64, clock float64) []float32 {
		f := make([]float32, 480*2)
		for i := 0; i < 480; i++ {
			s := start + float64(i)/(sampleRate*clock)
			v := float32(0.02 * math.Sin(2*math.Pi*200*s)) // quiet hum
			if beepAt(s) {
				v = 0.9 * float32(math.Sin(2*math.Pi*1000*s))
			}
			f[2*i], f[2*i+1] = v, v
		}
		return f
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		clocks := []float64{1, 1.00015, 1}
		pos := []float64{0.05, 0.05, 0.05}
		for {
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
			now := wall() - t0
			for i := range tls {
				for pos[i]+0.010 <= now-0.008 { // packets become available ~8 ms after capture
					pk := makePacket(pos[i], clocks[i])
					if i == 2 { // discord only plays near the beeps
						near := false
						for _, fl := range flashes {
							if pos[i] > fl-0.3 && pos[i] < fl+0.3 {
								near = true
							}
						}
						if !near {
							pos[i] += 0.010
							continue
						}
					}
					tls[i].Push(pos[i], pk)
					pos[i] += 0.010 / clocks[i] * 1 // device clock: 480 frames take 10ms/clock of wall time
				}
				tls[i].Tick(now, 0.03)
			}
		}
	}()

	secs := 5.6
	if v := os.Getenv("E2E_SECS"); v != "" {
		fmt.Sscanf(v, "%g", &secs)
	}
	time.Sleep(time.Until(time.Unix(0, int64((t0+secs)*1e9))))
	_, _ = stdin.Write([]byte("q"))
	time.Sleep(700 * time.Millisecond)
	close(stop)
	for _, s := range sinks {
		s.close()
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ffmpeg: %v\n%s", err, stderr.String())
		}
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("ffmpeg did not stop\n%s", stderr.String())
	}
	wg.Wait()
	if s := strings.TrimSpace(stderr.String()); s != "" {
		t.Logf("ffmpeg said:\n%s", s)
	}

	// --- measure: flash frames
	vraw, err := exec.Command(ff, "-v", "error", "-i", out, "-map", "0:v", "-f", "rawvideo", "-pix_fmt", "gray", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	var vt []float64
	for k := 0; (k+1)*vw*vh <= len(vraw); k++ {
		if vraw[k*vw*vh+vw*vh/2] > 128 && (len(vt) == 0 || float64(k)/vfps-vt[len(vt)-1] > 0.3) {
			vt = append(vt, float64(k)/vfps) // first white frame of each flash
		}
	}
	t.Logf("video frames: %d (%.2fs)", len(vraw)/(vw*vh), float64(len(vraw)/(vw*vh))/vfps)
	hist := map[byte]int{}
	for k := 0; (k+1)*vw*vh <= len(vraw); k++ {
		hist[vraw[k*vw*vh+vw*vh/2]]++
	}
	t.Logf("center pixel values: %v", hist)
	t.Logf("flash frames at %v (expected %v)", vt, []float64{flashes[0] - lead, flashes[1] - lead, flashes[2] - lead})
	if len(vt) != len(flashes) {
		t.Fatalf("found %d flashes, want %d", len(vt), len(flashes))
	}
	for track := 0; track < 4; track++ { // mix, game, mic, discord
		araw, err := exec.Command(ff, "-v", "error", "-i", out, "-map", "0:a:"+string(rune('0'+track)), "-f", "f32le", "-ac", "1", "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		samples := make([]float32, len(araw)/4)
		for i := range samples {
			samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(araw[4*i:]))
		}
		var at []float64
		for i := 0; i < len(samples); i++ {
			if math.Abs(float64(samples[i])) > 0.4 {
				at = append(at, float64(i)/sampleRate)
				i += sampleRate / 4
			}
		}
		if len(at) != len(flashes) {
			t.Fatalf("track %d: found %d beeps, want %d (%v)", track, len(at), len(flashes), at)
		}
		for j := range at {
			off := (vt[j] - at[j]) * 1000
			t.Logf("track %d beep %d: audio %.3fs video %.3fs -> video-audio %+.1f ms", track, j, at[j], vt[j], off)
			if math.Abs(off) > 25 {
				t.Errorf("track %d beep %d out of sync by %+.1f ms", track, j, off)
			}
		}
	}
	// --- finishing: remux to MP4 with markers as chapters, and join two parts
	probe := filepath.Join(filepath.Dir(ff), "ffprobe")
	ch := filepath.Join(dir, "ch.txt")
	_ = os.WriteFile(ch, []byte(ChaptersFile([]float64{1.0, 2.0}, 4.0)), 0o644)
	mp4 := filepath.Join(dir, "final.mp4")
	if out, err := exec.Command(ff, FinishArgs(out, true, ch, mp4, false, p.TrackTitles())...).CombinedOutput(); err != nil {
		t.Fatalf("remux: %v\n%s", err, out)
	}
	info, _ := exec.Command(probe, "-v", "error", "-show_entries", "stream=index,codec_type:stream_tags=title,handler_name:chapter=start_time,end_time:chapter_tags=title:format=duration", "-of", "compact", mp4).Output()
	t.Logf("final.mp4:\n%s", info)
	if !strings.Contains(string(info), "title=Marker 2") || !strings.Contains(string(info), "handler_name=Discord") {
		t.Error("chapters or track names missing in the MP4")
	}
	list := filepath.Join(dir, "parts.txt")
	_ = os.WriteFile(list, []byte(ConcatList([]string{out, out})), 0o644)
	joined := filepath.Join(dir, "joined.mp4")
	if out2, err := exec.Command(ff, FinishArgs(list, false, "", joined, false, p.TrackTitles())...).CombinedOutput(); err != nil {
		t.Fatalf("join: %v\n%s", err, out2)
	}
	d1, _ := exec.Command(probe, "-v", "error", "-show_entries", "format=duration", "-of", "default=nk=1:nw=1", mp4).Output()
	d2, _ := exec.Command(probe, "-v", "error", "-show_entries", "format=duration", "-of", "default=nk=1:nw=1", joined).Output()
	var f1, f2 float64
	fmt.Sscanf(strings.TrimSpace(string(d1)), "%g", &f1)
	fmt.Sscanf(strings.TrimSpace(string(d2)), "%g", &f2)
	t.Logf("single %.2fs, two parts joined %.2fs", f1, f2)
	if f2 < 2*f1-0.2 || f2 > 2*f1+0.2 {
		t.Errorf("joined length %.2f, want about %.2f", f2, 2*f1)
	}
	streams, _ := exec.Command(probe, "-v", "error", "-show_entries", "stream=codec_type", "-of", "csv=p=0", joined).Output()
	if strings.Count(string(streams), "audio") != 4 {
		t.Errorf("joined file should keep all 4 audio tracks: %q", streams)
	}

	dur, _ := exec.Command(filepath.Join(filepath.Dir(ff), "ffprobe"), "-v", "error", "-show_entries", "stream=index,codec_type,start_time:stream_tags=title", "-of", "compact", out).Output()
	sc := bufio.NewScanner(strings.NewReader(string(dur)))
	for sc.Scan() {
		t.Log(sc.Text())
	}
}
