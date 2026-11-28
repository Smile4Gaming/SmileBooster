//go:build windows

package recorder

import (
	"sync"

	"golang.org/x/sys/windows"
)

// pipeSink is a named pipe that FFmpeg reads one audio track from. Writes
// never block the capture thread: data is buffered in memory until FFmpeg
// connects and then streamed by a writer goroutine.
type pipeSink struct {
	name string
	h    windows.Handle

	mu        sync.Mutex
	cond      *sync.Cond
	buf       []byte
	closed    bool
	connected bool
	broken    bool
	done      chan struct{}
}

const pipeMaxBuffer = 64 << 20 // ~3 minutes of audio; only reached if FFmpeg stalls

func newPipeSink(name string) (*pipeSink, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	const pipeRejectRemote = 0x8
	h, err := windows.CreateNamedPipe(n, windows.PIPE_ACCESS_OUTBOUND,
		windows.PIPE_TYPE_BYTE|windows.PIPE_WAIT|pipeRejectRemote, 1, 1<<20, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	s := &pipeSink{name: name, h: h, buf: WAVHeader(), done: make(chan struct{})}
	s.cond = sync.NewCond(&s.mu)
	go s.loop()
	return s, nil
}

func (s *pipeSink) loop() {
	defer close(s.done)
	defer windows.CloseHandle(s.h)
	if err := windows.ConnectNamedPipe(s.h, nil); err != nil && err != windows.ERROR_PIPE_CONNECTED {
		s.mu.Lock()
		s.broken = true
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	s.connected = true
	s.mu.Unlock()
	for {
		s.mu.Lock()
		for len(s.buf) == 0 && !s.closed {
			s.cond.Wait()
		}
		b, closed := s.buf, s.closed
		s.buf = nil
		s.mu.Unlock()
		for len(b) > 0 {
			var n uint32
			if err := windows.WriteFile(s.h, b, &n, nil); err != nil { // FFmpeg went away
				s.mu.Lock()
				s.broken = true
				s.mu.Unlock()
				return
			}
			b = b[n:]
		}
		if closed {
			_ = windows.FlushFileBuffers(s.h)
			_ = windows.DisconnectNamedPipe(s.h)
			return
		}
	}
}

// Write queues audio for FFmpeg.
func (s *pipeSink) Write(b []byte) {
	s.mu.Lock()
	if !s.closed && !s.broken && len(s.buf)+len(b) <= pipeMaxBuffer {
		s.buf = append(s.buf, b...)
	}
	s.mu.Unlock()
	s.cond.Signal()
}

// Close sends what is left and ends the stream (FFmpeg sees the end of the
// track). If FFmpeg never connected, a dummy client unblocks the pipe.
func (s *pipeSink) Close() {
	s.mu.Lock()
	s.closed = true
	connected := s.connected
	s.mu.Unlock()
	s.cond.Signal()
	if !connected {
		if n, err := windows.UTF16PtrFromString(s.name); err == nil {
			if h, err := windows.CreateFile(n, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0); err == nil {
				windows.CloseHandle(h)
			}
		}
	}
}

// Wait blocks until the writer has finished.
func (s *pipeSink) Wait() { <-s.done }
