// Package recorder records the screen with the GPU encoder (through FFmpeg's
// Desktop Duplication source) and every chosen sound source on its own track.
//
// Sync model: every input is placed on one clock — the precise Windows system
// time, counted from T0 (the moment the recording segment starts).
//   - Video: FFmpeg stamps each captured frame with the system time
//     (-use_wallclock_as_timestamps) and -itsoffset -T0 moves it onto the
//     shared timeline (with -copyts so FFmpeg keeps the offsets as given).
//   - Audio: each source is captured here with WASAPI. A Timeline places every
//     packet at its capture time, fills silence where a source played nothing,
//     and nudges the stream by single frames when the sound card's clock drifts
//     from the system clock. So sample n of every track is exactly T0 + n/48000.
//
// All streams are then trimmed at the same moment (T0 + lead-in) and start at
// zero together, so the file needs no edit lists and stays in sync in Premiere,
// DaVinci Resolve and CapCut.
package recorder

import (
	"encoding/binary"
	"math"
)

const (
	sampleRate   = 48000
	channels     = 2
	frameBytes   = channels * 4     // float32 stereo
	packetFrames = sampleRate / 100 // 10 ms
)

// WAVHeader is the header for an endless float32 stereo 48 kHz WAV stream:
// WAVE_FORMAT_EXTENSIBLE with an explicit stereo channel mask, and size fields
// of 0 meaning "until the pipe closes".
func WAVHeader() []byte {
	h := make([]byte, 68)
	copy(h[0:], "RIFF")
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 40)
	binary.LittleEndian.PutUint16(h[20:], 0xFFFE) // WAVE_FORMAT_EXTENSIBLE
	binary.LittleEndian.PutUint16(h[22:], channels)
	binary.LittleEndian.PutUint32(h[24:], sampleRate)
	binary.LittleEndian.PutUint32(h[28:], sampleRate*frameBytes)
	binary.LittleEndian.PutUint16(h[32:], frameBytes)
	binary.LittleEndian.PutUint16(h[34:], 32)
	binary.LittleEndian.PutUint16(h[36:], 22)                           // cbSize
	binary.LittleEndian.PutUint16(h[38:], 32)                           // valid bits
	binary.LittleEndian.PutUint32(h[40:], 3)                            // front left | front right
	copy(h[44:], []byte{0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x10, 0x00, // KSDATAFORMAT_SUBTYPE_IEEE_FLOAT
		0x80, 0x00, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71})
	copy(h[60:], "data")
	return h
}

// Timeline turns timed audio packets into one gap-free float32 stereo stream.
type Timeline struct {
	out     func([]byte) // receives the finished stream, in order
	written int64        // frames written so far

	// tuning (frames)
	padGap  int64 // a gap bigger than this is filled with silence at once
	tol     int64 // drift tolerated before slow correction starts
	corrGap int   // frames between single-frame corrections (0.1% speed change)

	sinceCorr int
	buf       []byte
	last      [channels]float32 // last frame written, for duplicating
}

// NewTimeline creates a timeline that hands the stream to out.
func NewTimeline(out func([]byte)) *Timeline {
	return &Timeline{
		out:     out,
		padGap:  sampleRate / 125, // 8 ms: real gaps/overlaps; drift alone never gets this far
		tol:     sampleRate / 500, // 2 ms
		corrGap: 1000,             // one frame per 1000 = 0.1%, inaudible
	}
}

// Written is the number of frames written so far.
func (t *Timeline) Written() int64 { return t.written }

// Push adds interleaved stereo frames whose first frame was captured at sec
// seconds after T0. Packets must come in capture order.
func (t *Timeline) Push(sec float64, frames []float32) {
	n := int64(len(frames) / channels)
	if n == 0 {
		return
	}
	expected := int64(math.Round(sec * sampleRate))
	diff := expected - t.written // >0: the packet starts after what we wrote
	switch {
	case diff > t.padGap:
		t.silence(diff)
	case diff < -t.padGap:
		// the start of this packet is already covered (silence was filled
		// ahead of it): keep only the part that is new
		skip := -diff
		if skip >= n {
			return
		}
		frames = frames[skip*channels:]
		diff = 0
	}
	t.write(frames, diff)
}

// Tick fills silence up to lag seconds before now (seconds after T0), so a
// source that plays nothing still advances; real packets arrive well within lag.
func (t *Timeline) Tick(now, lag float64) {
	target := int64(math.Floor((now - lag) * sampleRate))
	if target > t.written {
		t.silence(target - t.written)
	}
}

func (t *Timeline) silence(n int64) {
	if n <= 0 {
		return
	}
	const chunk = 4800 // 100 ms
	zero := make([]byte, chunk*frameBytes)
	for n > 0 {
		k := min(n, chunk)
		t.out(zero[:k*frameBytes])
		t.written += k
		n -= k
	}
	t.last = [channels]float32{}
}

// write emits frames, duplicating or dropping a single frame every corrGap
// frames while the stream is more than tol frames early or late.
func (t *Timeline) write(frames []float32, drift int64) {
	t.buf = t.buf[:0]
	n := len(frames) / channels
	for i := 0; i < n; i++ {
		f := frames[i*channels : i*channels+channels]
		t.sinceCorr++
		if t.sinceCorr >= t.corrGap {
			if drift > t.tol { // behind: repeat this frame once
				t.sinceCorr = 0
				t.appendFrame(f)
				t.written++
				drift--
			} else if drift < -t.tol { // ahead: drop this frame
				t.sinceCorr = 0
				drift++
				continue
			}
		}
		t.appendFrame(f)
		t.written++
	}
	if len(t.buf) > 0 {
		t.out(t.buf)
	}
}

func (t *Timeline) appendFrame(f []float32) {
	for c := 0; c < channels; c++ {
		t.buf = binary.LittleEndian.AppendUint32(t.buf, math.Float32bits(f[c]))
		t.last[c] = f[c]
	}
}

// PCM16ToFloat converts interleaved 16-bit stereo samples to float32.
func PCM16ToFloat(b []byte, dst []float32) []float32 {
	dst = dst[:0]
	for i := 0; i+1 < len(b); i += 2 {
		dst = append(dst, float32(int16(binary.LittleEndian.Uint16(b[i:])))/32768)
	}
	return dst
}

// BytesToFloat reinterprets little-endian float32 bytes.
func BytesToFloat(b []byte, dst []float32) []float32 {
	dst = dst[:0]
	for i := 0; i+3 < len(b); i += 4 {
		dst = append(dst, math.Float32frombits(binary.LittleEndian.Uint32(b[i:])))
	}
	return dst
}
