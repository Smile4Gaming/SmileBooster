// Command s4g-reviews keeps the user reviews shown on the Smile Booster site
// (app.smileserver.uk). It runs on the site's own server, behind Caddy, which
// sends /api/* to it. Reviews are saved in one JSON file; a copy is kept each
// day, and the site's nightly job backs the folder up with the rest of the site.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed admin.html
var adminPage []byte

// Review is one user's opinion. Who (a salted hash of the sender's address,
// used only to allow one review a day) and Hidden never leave the server
// except on the admin page.
type Review struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Stars  int    `json:"stars"`
	Text   string `json:"text"`
	At     int64  `json:"at"`
	Lang   string `json:"lang,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
	Who    string `json:"who,omitempty"`
}

type public struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Stars int    `json:"stars"`
	Text  string `json:"text"`
	At    int64  `json:"at"`
}

const (
	maxName    = 40
	maxText    = 500
	perDayAll  = 60  // reviews a day from everyone together (stops a flood)
	shownLimit = 100 // newest reviews sent to the site
	keepCopies = 60  // days of daily copies kept
)

var (
	errBad     = errors.New("bad")
	linkRx     = regexp.MustCompile(`(?i)(https?://|www\.|discord\.gg|t\.me/|\b[a-z0-9-]{2,}\.(com|net|org|io|gg|xyz|ru|me|co|ly|info|link|site|top|shop|app|dev|tk|cc|online|store)\b)`)
	spaceRx    = regexp.MustCompile(`[ \t]+`)
	manyLineRx = regexp.MustCompile(`\n{3,}`)
)

type store struct {
	mu      sync.Mutex
	dir     string
	items   []Review
	salt    string
	key     string // the admin key
	day     string
	dayN    int
	now     func() time.Time
	origins []string
	rep     *reports
}

func newStore(dir string, origins []string) (*store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "backups"), 0o755); err != nil {
		return nil, err
	}
	s := &store{dir: dir, now: time.Now, origins: origins, rep: newReports(dir)}
	var err error
	if s.salt, err = secret(filepath.Join(dir, "salt.txt"), 32); err != nil {
		return nil, err
	}
	if s.key, err = secret(filepath.Join(dir, "admin-key.txt"), 24); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "reviews.json"))
	if err == nil {
		if err := json.Unmarshal(b, &s.items); err != nil {
			return nil, fmt.Errorf("reviews.json: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

// secret reads a random value kept in a file, making it the first time.
func secret(path string, n int) (string, error) {
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 16 {
		return strings.TrimSpace(string(b)), nil
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	v := hex.EncodeToString(buf)[:n]
	return v, os.WriteFile(path, []byte(v+"\n"), 0o600)
}

// save writes the reviews (whole file, then swapped in) and keeps one copy a day.
func (s *store) save() error {
	b, err := json.MarshalIndent(s.items, "", " ")
	if err != nil {
		return err
	}
	p := filepath.Join(s.dir, "reviews.json")
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(p+".tmp", p); err != nil {
		return err
	}
	today := s.now().Format("2006-01-02")
	cp := filepath.Join(s.dir, "backups", "reviews-"+today+".json")
	_ = os.WriteFile(cp, b, 0o644) // the day's last state
	if old, _ := filepath.Glob(filepath.Join(s.dir, "backups", "reviews-*.json")); len(old) > keepCopies {
		sort.Strings(old)
		for _, f := range old[:len(old)-keepCopies] {
			_ = os.Remove(f)
		}
	}
	return nil
}

func (s *store) who(ip string) string {
	h := sha256.Sum256([]byte(s.salt + "|" + ip))
	return hex.EncodeToString(h[:8])
}

// clean tidies text a person typed: no control characters, single spaces,
// at most two empty lines.
func clean(v string, lines bool) string {
	v = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' && lines:
			return r
		case r == '\r':
			return -1
		case unicode.IsControl(r) || r == '\u200b' || r == '\ufeff':
			if r == '\n' || r == '\t' {
				return ' '
			}
			return -1
		}
		return r
	}, v)
	v = spaceRx.ReplaceAllString(v, " ")
	if lines {
		v = manyLineRx.ReplaceAllString(v, "\n\n")
	}
	return strings.TrimSpace(v)
}

type postIn struct {
	Name    string `json:"name"`
	Stars   int    `json:"stars"`
	Text    string `json:"text"`
	Lang    string `json:"lang"`
	Website string `json:"website"` // a trap: people never see this field, so it stays empty
	Ms      int    `json:"ms"`      // how long the form was open
}

// add checks a new review and keeps it. The error code tells the site which
// message to show.
func (s *store) add(in postIn, ip string) (Review, string) {
	name, text := clean(in.Name, false), clean(in.Text, true)
	switch {
	case in.Website != "":
		return Review{}, "spam"
	case in.Ms > 0 && in.Ms < 2500:
		return Review{}, "fast"
	case utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > maxName:
		return Review{}, "name"
	case in.Stars < 1 || in.Stars > 5:
		return Review{}, "stars"
	case utf8.RuneCountInString(text) < 3 || utf8.RuneCountInString(text) > maxText:
		return Review{}, "text"
	case linkRx.MatchString(name) || linkRx.MatchString(text):
		return Review{}, "links"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	who := s.who(ip)
	for i := len(s.items) - 1; i >= 0; i-- {
		r := s.items[i]
		if now.Sub(time.Unix(r.At, 0)) > 24*time.Hour {
			break
		}
		if r.Who == who {
			return Review{}, "limit"
		}
	}
	if d := now.Format("2006-01-02"); d != s.day {
		s.day, s.dayN = d, 0
	}
	if s.dayN >= perDayAll {
		return Review{}, "busy"
	}
	lang := "en"
	if in.Lang == "ar" {
		lang = "ar"
	}
	id := make([]byte, 6)
	_, _ = rand.Read(id)
	r := Review{ID: hex.EncodeToString(id), Name: name, Stars: in.Stars, Text: text, At: now.Unix(), Lang: lang, Who: who}
	s.items = append(s.items, r)
	if err := s.save(); err != nil {
		s.items = s.items[:len(s.items)-1]
		log.Printf("save: %v", err)
		return Review{}, "server"
	}
	s.dayN++
	log.Printf("review %s added (%d stars)", r.ID, r.Stars)
	return r, ""
}

type summary struct {
	Count int      `json:"count"`
	Avg   float64  `json:"avg"`
	Stars [5]int   `json:"stars"` // how many gave 1..5 stars
	Items []public `json:"items"`
}

func (s *store) summary() summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := summary{Items: []public{}}
	total := 0
	for i := len(s.items) - 1; i >= 0; i-- {
		r := s.items[i]
		if r.Hidden {
			continue
		}
		out.Count++
		total += r.Stars
		out.Stars[r.Stars-1]++
		if len(out.Items) < shownLimit {
			out.Items = append(out.Items, public{r.ID, r.Name, r.Stars, r.Text, r.At})
		}
	}
	if out.Count > 0 {
		out.Avg = math.Round(float64(total)/float64(out.Count)*10) / 10
	}
	return out
}

// clientIP is the visitor's address: Cloudflare puts it in CF-Connecting-IP.
func clientIP(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); v != "" {
		return v
	}
	if v := r.Header.Get("X-Forwarded-For"); v != "" {
		return strings.TrimSpace(strings.Split(v, ",")[0])
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (s *store) originOK(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true // not sent by a browser page on another site
	}
	for _, a := range s.origins {
		if o == a || (strings.HasSuffix(a, ":*") && strings.HasPrefix(o, strings.TrimSuffix(a, "*"))) {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *store) adminOK(w http.ResponseWriter, r *http.Request) bool {
	k := r.Header.Get("X-Admin-Key")
	if k != "" && len(k) == len(s.key) && k == s.key {
		return true
	}
	time.Sleep(time.Second) // slow down guessing
	writeJSON(w, http.StatusForbidden, map[string]string{"error": "key"})
	return false
}

func (s *store) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("GET /api/welcome/{file}", serveWelcome)
	mux.HandleFunc("GET /api/reviews", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.summary())
	})
	mux.HandleFunc("POST /api/reviews", func(w http.ResponseWriter, r *http.Request) {
		if !s.originOK(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin"})
			return
		}
		var in postIn
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "form"})
			return
		}
		rv, code := s.add(in, clientIP(r))
		switch code {
		case "":
			writeJSON(w, http.StatusCreated, public{rv.ID, rv.Name, rv.Stars, rv.Text, rv.At})
		case "spam":
			// look like it worked, so whatever sent it learns nothing
			writeJSON(w, http.StatusCreated, public{"0", clean(in.Name, false), in.Stars, clean(in.Text, true), s.now().Unix()})
		case "limit", "busy":
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": code})
		case "server":
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": code})
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": code})
		}
	})
	mux.HandleFunc("POST /api/report", s.rep.handle(s))
	// the private page where reviews can be hidden or deleted
	mux.HandleFunc("GET /api/admin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex")
		_, _ = w.Write(adminPage)
	})
	mux.HandleFunc("GET /api/admin/list", func(w http.ResponseWriter, r *http.Request) {
		if !s.adminOK(w, r) {
			return
		}
		s.mu.Lock()
		list := append(make([]Review, 0, len(s.items)), s.items...) // [] rather than null when there are none
		s.mu.Unlock()
		for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
			list[i], list[j] = list[j], list[i]
		}
		writeJSON(w, http.StatusOK, list)
	})
	mux.HandleFunc("POST /api/admin/set", func(w http.ResponseWriter, r *http.Request) {
		if !s.adminOK(w, r) {
			return
		}
		var in struct {
			ID     string `json:"id"`
			Hidden bool   `json:"hidden"`
			Delete bool   `json:"delete"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil || in.ID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "form"})
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.items {
			if s.items[i].ID != in.ID {
				continue
			}
			if in.Delete {
				s.items = append(s.items[:i], s.items[i+1:]...)
			} else {
				s.items[i].Hidden = in.Hidden
			}
			if err := s.save(); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server"})
				return
			}
			log.Printf("admin: review %s hidden=%v delete=%v", in.ID, in.Hidden, in.Delete)
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "gone"})
	})
	return mux
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "where to listen (Caddy sends /api/* here)")
	dir := flag.String("data", `C:\S4G-APP\reviews`, "folder for the reviews, their daily copies and the admin key")
	origins := flag.String("origins", "https://app.smileserver.uk,http://127.0.0.1:*,http://localhost:*", "pages allowed to send reviews")
	flag.Parse()
	if err := os.MkdirAll(*dir, 0o755); err != nil {
		log.Fatal(err)
	}
	lp := filepath.Join(*dir, "reviews.log")
	if st, err := os.Stat(lp); err == nil && st.Size() > 1<<20 {
		_ = os.Rename(lp, lp+".old")
	}
	if f, err := os.OpenFile(lp, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		log.SetOutput(f)
	}
	s, err := newStore(*dir, strings.Split(*origins, ","))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("s4g-reviews on %s, %d reviews in %s", *addr, len(s.items), *dir)
	go s.rep.loop()
	srv := &http.Server{Addr: *addr, Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 20 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
