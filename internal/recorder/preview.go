package recorder

import (
	"bytes"
	"fmt"
)

// The live preview on the Recording page: a small moving picture of the
// recorded screen, captured the same way as the recording (ddagrab), with the
// webcam laid on top where the recording puts it.
const (
	PreviewWidth = 960
	PreviewFPS   = 30 // at least; 60 when the recording is 60 or more
)

// PreviewRate is the preview's pictures per second for a recording at fps.
func PreviewRate(fps int) int {
	if fps >= 60 {
		return 60
	}
	return PreviewFPS
}

// PreviewSize is the preview picture for a w x h screen: PreviewWidth wide
// (or the screen's width if smaller), same shape, even numbers.
func PreviewSize(w, h int) (pw, ph int) {
	if w <= 0 || h <= 0 {
		return PreviewWidth, PreviewWidth * 9 / 16
	}
	pw = min(PreviewWidth, w) &^ 1
	ph = (pw * h / w) &^ 1
	return max(pw, 2), max(ph, 2)
}

// PreviewArgs builds the FFmpeg command for the live preview: JPEG pictures,
// one after another, on standard output, fps a second at most. cam (if any)
// is placed in preview coordinates (see CamRect with the PreviewSize).
func PreviewArgs(output, srcW, srcH, fps int, cursor bool, cam *CamIn) []string {
	w, h := PreviewSize(srcW, srcH)
	mouse := "0"
	if cursor {
		mouse = "1"
	}
	// without a camera, a still screen sends no new pictures (no work);
	// with one, pictures keep coming so the camera moves
	dup := "0"
	if cam != nil {
		dup = "1"
	}
	// two threads for the scaling: a 1440p or 4K screen made small 60 times a second
	a := []string{"-hide_banner", "-loglevel", "error", "-nostats", "-nostdin", "-filter_complex_threads", "2",
		"-use_wallclock_as_timestamps", "1", "-thread_queue_size", "8", "-f", "lavfi", "-i",
		fmt.Sprintf("ddagrab=output_idx=%d:framerate=%d:draw_mouse=%s:dup_frames=%s", output, fps, mouse, dup)}
	screen := fmt.Sprintf("[0:v]hwdownload,format=bgra,scale=%d:%d:flags=bilinear", w, h)
	graph := screen + ",format=yuvj420p[v]"
	if cam != nil {
		// both inputs on the wall clock, like the recording, so they stay together
		a = append(a, "-use_wallclock_as_timestamps", "1", "-thread_queue_size", "8",
			"-f", "dshow", "-rtbufsize", "64M", "-i", "video="+cam.Device)
		graph = screen + "[s];" +
			fmt.Sprintf("[1:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d[c];", cam.W, cam.H, cam.W, cam.H) +
			fmt.Sprintf("[s][c]overlay=%d:%d:eof_action=pass:repeatlast=1,format=yuvj420p[v]", cam.X, cam.Y)
	}
	// vfr: each picture goes out as it comes, never doubled; one that arrives
	// with the same time as the one before is dropped (not an error)
	return append(a, "-filter_complex", graph, "-map", "[v]", "-an", "-fps_mode", "vfr",
		"-c:v", "mjpeg", "-q:v", "4", "-flush_packets", "1", "-f", "image2pipe", "pipe:1")
}

// ShotArgs builds the FFmpeg command for one picture of the screen. The third
// frame is taken: the first ones can come before the screen is read whole.
func ShotArgs(output int, cursor bool, out string) []string {
	mouse := "0"
	if cursor {
		mouse = "1"
	}
	return []string{"-hide_banner", "-loglevel", "error", "-nostats", "-nostdin", "-y", "-f", "lavfi", "-i",
		fmt.Sprintf("ddagrab=output_idx=%d:framerate=60:draw_mouse=%s", output, mouse),
		"-vf", `hwdownload,format=bgra,select=gte(n\,2),format=rgb24`, "-frames:v", "1", "-update", "1", out}
}

// jpegSplitter cuts a stream of JPEG pictures written back to back into
// whole pictures. It reads the JPEG structure (segment lengths, then the
// compressed data up to the end marker), so bytes inside the picture data
// can't be mistaken for its end.
type jpegSplitter struct {
	buf     []byte
	onFrame func([]byte)
}

// maxJPEG is the most a preview picture may take; more means the stream is
// broken, and it is dropped.
const maxJPEG = 8 << 20

func (s *jpegSplitter) Write(p []byte) (int, error) {
	s.buf = append(s.buf, p...)
	for {
		frame, rest, ok := nextJPEG(s.buf)
		if !ok {
			s.buf = rest
			if len(s.buf) > maxJPEG {
				s.buf = s.buf[:0]
			}
			return len(p), nil
		}
		s.onFrame(frame)
		// keep the unread rest at the start, so the buffer doesn't grow forever
		s.buf = append(s.buf[:0], rest...)
	}
}

// nextJPEG finds the first whole JPEG in b. frame is a copy; rest is what
// follows it (or, when no whole picture is there yet, what must be kept).
func nextJPEG(b []byte) (frame, rest []byte, ok bool) {
	i := bytes.Index(b, []byte{0xFF, 0xD8})
	if i < 0 {
		if n := len(b); n > 0 && b[n-1] == 0xFF {
			return nil, b[n-1:], false // maybe the start of the next picture
		}
		return nil, b[:0], false
	}
	b = b[i:]
	pos := 2
	for {
		// a marker: 0xFF (fill bytes may repeat it), then its code
		if pos >= len(b) {
			return nil, b, false
		}
		if b[pos] != 0xFF {
			// not a marker where one must be: skip this start and look again
			return nextJPEG(b[2:])
		}
		for pos < len(b) && b[pos] == 0xFF {
			pos++
		}
		if pos >= len(b) {
			return nil, b, false
		}
		m := b[pos]
		pos++
		switch {
		case m == 0xD9: // end of picture
			return append([]byte(nil), b[:pos]...), b[pos:], true
		case m == 0x01 || (m >= 0xD0 && m <= 0xD7): // markers without a length
			continue
		}
		if pos+2 > len(b) {
			return nil, b, false
		}
		l := int(b[pos])<<8 | int(b[pos+1])
		if l < 2 {
			return nextJPEG(b[2:])
		}
		pos += l
		if pos > len(b) {
			return nil, b, false
		}
		if m != 0xDA { // not the start of the picture data
			continue
		}
		// the compressed data: 0xFF is followed by 0x00 (a real 0xFF byte) or a
		// restart marker; anything else is the next marker
		for {
			j := bytes.IndexByte(b[pos:], 0xFF)
			if j < 0 || pos+j+1 >= len(b) {
				return nil, b, false
			}
			n := b[pos+j+1]
			if n == 0x00 || (n >= 0xD0 && n <= 0xD7) {
				pos += j + 2
				continue
			}
			pos += j
			break
		}
	}
}
