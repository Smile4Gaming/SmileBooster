package studio

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Server gives the studio window its page and the clip's media. It listens on
// 127.0.0.1 only, and every address carries a random key, so other programs
// and web pages can't read the files.
type Server struct {
	ln    net.Listener
	key   string
	srv   *http.Server
	mu    sync.Mutex
	files map[string]string
	Page  func() []byte                   // the studio page
	UpDir func(job string) string         // where a job's uploads go ("" = refused)
	Frame func(t float64) (string, error) // a full-size picture of the clip at t (JPEG file)
	// Media keeps a file dropped on the studio (name and contents) and says
	// what it became (file, url, name, kind).
	Media func(name string, body io.Reader) (map[string]any, error)
}

var safeName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,80}$`)

// NewServer starts the server.
func NewServer() (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	k := make([]byte, 16)
	_, _ = rand.Read(k)
	s := &Server{ln: ln, key: hex.EncodeToString(k), files: map[string]string{}}
	s.srv = &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

// Base is the address of the page.
func (s *Server) Base() string { return "http://" + s.ln.Addr().String() + "/" + s.key + "/" }

// Add makes a file reachable and returns its address.
func (s *Server) Add(name, path string) string {
	s.mu.Lock()
	s.files[name] = path
	s.mu.Unlock()
	return s.Base() + "f/" + name
}

// Close stops the server.
func (s *Server) Close() { _ = s.srv.Close() }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Host != s.ln.Addr().String() { // another name pointing here (DNS rebinding)
		http.Error(w, "wrong host", http.StatusForbidden)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/"+s.key+"/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case rest == "" && r.Method == http.MethodGet:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(s.Page())
	case strings.HasPrefix(rest, "f/") && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		s.mu.Lock()
		path, ok := s.files[strings.TrimPrefix(rest, "f/")]
		s.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		f, err := os.Open(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, filepath.Base(path), st.ModTime(), f)
	case strings.HasPrefix(rest, "up/") && r.Method == http.MethodPut:
		parts := strings.Split(strings.TrimPrefix(rest, "up/"), "/")
		if len(parts) != 2 || !safeName.MatchString(parts[0]) || !safeName.MatchString(parts[1]) || s.UpDir == nil {
			http.Error(w, "bad name", http.StatusBadRequest)
			return
		}
		dir := s.UpDir(parts[0])
		if dir == "" {
			http.Error(w, "no such job", http.StatusNotFound)
			return
		}
		out, err := os.Create(filepath.Join(dir, parts[1]))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, err = io.Copy(out, http.MaxBytesReader(w, r.Body, 64<<20))
		if e := out.Close(); err == nil {
			err = e
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case rest == "media" && r.Method == http.MethodPut && s.Media != nil:
		// a file dropped on the studio from Explorer, sent by the page
		res, err := s.Media(r.URL.Query().Get("name"), http.MaxBytesReader(w, r.Body, 512<<20))
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	case rest == "frame" && r.Method == http.MethodGet && s.Frame != nil:
		t, _ := strconv.ParseFloat(r.URL.Query().Get("t"), 64)
		path, err := s.Frame(t)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		http.ServeFile(w, r, path)
	default:
		http.NotFound(w, r)
	}
}
