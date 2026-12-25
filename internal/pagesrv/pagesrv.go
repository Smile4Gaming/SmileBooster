// Package pagesrv gives the main window its page from the program itself
// (like the studio window), and the live recording preview as a picture
// stream (multipart JPEG) the page shows by itself, with no work per picture.
//
// It listens on 127.0.0.1 only, every address carries a random key, and
// requests must name 127.0.0.1 as their host, so other programs and web
// pages can't read it.
package pagesrv

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Server serves the page and the preview.
type Server struct {
	ln   net.Listener
	key  string
	srv  *http.Server
	Page func() []byte // the main window's page, built for the current language
	hub  hub
	// File gives the file on this PC behind a "lib/..." address (a game's
	// picture), or "" when there is none.
	File func(name string) string
}

// Start starts the server.
func Start(page func() []byte) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	k := make([]byte, 16)
	_, _ = rand.Read(k)
	s := &Server{ln: ln, key: hex.EncodeToString(k), Page: page}
	s.hub.ch = make(chan struct{})
	s.srv = &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

// Base is the address of the page.
func (s *Server) Base() string { return "http://" + s.ln.Addr().String() + "/" + s.key + "/" }

// Close stops the server.
func (s *Server) Close() { _ = s.srv.Close() }

// Frame hands a new preview picture (JPEG) to whoever watches.
func (s *Server) Frame(jpg []byte) { s.hub.publish(jpg) }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Host != s.ln.Addr().String() { // another name pointing here (DNS rebinding)
		http.Error(w, "wrong host", http.StatusForbidden)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/"+s.key+"/")
	if !ok || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	switch rest {
	case "":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// the page is all here: it loads and sends nothing anywhere else
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'self' 'unsafe-inline' data:; "+
			"img-src 'self' data: blob:; media-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'")
		_, _ = w.Write(s.Page())
	case "preview.mjpg":
		s.stream(w, r)
	default:
		if strings.HasPrefix(rest, "lib/") && s.File != nil {
			if p := s.File(rest); p != "" {
				w.Header().Set("Cache-Control", "private, max-age=600")
				http.ServeFile(w, r, p)
				return
			}
		}
		http.NotFound(w, r)
	}
}

const boundary = "sbframe"

// stream sends each new picture as it comes. The boundary goes right after
// each picture, so the page shows it at once (not when the next one starts).
// A slow reader just gets fewer pictures: always the newest.
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary="+boundary)
	if _, err := fmt.Fprintf(w, "--%s\r\n", boundary); err != nil {
		return
	}
	fl.Flush()
	var last uint64
	for {
		img, seq, ok := s.hub.next(r.Context(), last)
		if !ok {
			return
		}
		last = seq
		if _, err := fmt.Fprintf(w, "Content-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(img)); err != nil {
			return
		}
		if _, err := w.Write(img); err != nil {
			return
		}
		if _, err := fmt.Fprintf(w, "\r\n--%s\r\n", boundary); err != nil {
			return
		}
		fl.Flush()
	}
}

// hub keeps the newest picture and wakes the readers when one comes.
type hub struct {
	mu  sync.Mutex
	img []byte
	seq uint64
	ch  chan struct{} // closed when a new picture comes
}

func (h *hub) publish(img []byte) {
	h.mu.Lock()
	h.img, h.seq = img, h.seq+1
	close(h.ch)
	h.ch = make(chan struct{})
	h.mu.Unlock()
}

// next waits for a picture newer than last (a new reader starts with the
// newest one there is).
func (h *hub) next(ctx context.Context, last uint64) ([]byte, uint64, bool) {
	for {
		h.mu.Lock()
		img, seq, ch := h.img, h.seq, h.ch
		h.mu.Unlock()
		if seq > last && img != nil {
			return img, seq, true
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return nil, 0, false
		}
	}
}
