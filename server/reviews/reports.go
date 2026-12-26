package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Problem reports the program's users send. They go to a private Discord
// channel. Its secret link is in a file only this server has: put in the
// program itself, anyone could take it out and flood the channel.

type reportIn struct {
	Kind    string `json:"kind"` // app | studio | user
	Version string `json:"version"`
	Note    string `json:"note"` // the user's own words
	Text    string `json:"text"`
	Seen    *seen  `json:"seen,omitempty"` // set here, never by the sender
}

const (
	maxNote       = 900
	maxReport     = 60 << 10
	reportsPerWho = 5   // a day from one address
	reportsPerDay = 150 // a day from everyone
	keepReports   = 300
)

var (
	webhookRx = regexp.MustCompile(`^https://(?:discord|discordapp)\.com/api/webhooks/\d+/[\w-]+$`)
	versionRx = regexp.MustCompile(`^[\w.\- ]{1,24}$`)
)

type reports struct {
	mu     sync.Mutex
	dir    string // where they wait and are kept
	link   string // the file with the secret link
	day    string
	n      int
	by     map[string]int
	client *http.Client
	rx     *regexp.Regexp
	wake   chan struct{}
}

func newReports(dir string) *reports {
	r := &reports{dir: filepath.Join(dir, "reports"), link: filepath.Join(dir, "report-webhook.txt"), by: map[string]int{},
		client: &http.Client{Timeout: 20 * time.Second}, rx: webhookRx, wake: make(chan struct{}, 1)}
	_ = os.MkdirAll(filepath.Join(r.dir, "sent"), 0o755)
	return r
}

// add keeps a report until it reaches Discord. The code says why it was not taken.
func (r *reports) add(in reportIn, who string, now time.Time) string {
	in.Note, in.Version = clean(in.Note, true), clean(in.Version, false)
	in.Text = strings.ToValidUTF8(strings.ReplaceAll(in.Text, "\x00", ""), "")
	switch {
	case in.Kind != "app" && in.Kind != "studio" && in.Kind != "user", !versionRx.MatchString(in.Version):
		return "form"
	case in.Note == "" && strings.TrimSpace(in.Text) == "":
		return "empty"
	case utf8.RuneCountInString(in.Note) > maxNote || len(in.Text) > maxReport:
		return "long"
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := now.Format("2006-01-02"); d != r.day {
		r.day, r.n, r.by = d, 0, map[string]int{}
	}
	if r.by[who] >= reportsPerWho || r.n >= reportsPerDay {
		return "limit"
	}
	in.Seen = nil
	if b := summarize(in); b.sig != "" {
		n := r.count(b.sig, who, now)
		in.Seen = &seen{N: n.N, Who: make([]string, len(n.Who))} // how many people, not who
	}
	id := make([]byte, 4)
	_, _ = rand.Read(id)
	b, _ := json.Marshal(in)
	p := filepath.Join(r.dir, now.UTC().Format("20060102-150405")+"-"+hex.EncodeToString(id)+".json")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		log.Printf("report: %v", err)
		return "server"
	}
	r.n++
	r.by[who]++
	select {
	case r.wake <- struct{}{}:
	default:
	}
	return ""
}

// loop sends what waits, now and every few minutes (Discord or the internet
// may be down, or the link not set yet).
func (r *reports) loop() {
	for {
		r.sendAll()
		select {
		case <-r.wake:
		case <-time.After(5 * time.Minute):
		}
	}
}

func (r *reports) sendAll() {
	b, err := os.ReadFile(r.link)
	link := strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))
	if err != nil || !r.rx.MatchString(link) {
		return
	}
	files, _ := filepath.Glob(filepath.Join(r.dir, "*.json"))
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		var in reportIn
		if err != nil || json.Unmarshal(b, &in) != nil {
			_ = os.Remove(f)
			continue
		}
		if err := r.send(link, strings.TrimSuffix(filepath.Base(f), ".json"), in); err != nil {
			log.Printf("report: %v", err) // never the link
			return
		}
		_ = os.Rename(f, filepath.Join(r.dir, "sent", filepath.Base(f)))
		time.Sleep(time.Second)
	}
	if old, _ := filepath.Glob(filepath.Join(r.dir, "sent", "*.json")); len(old) > keepReports {
		sort.Strings(old)
		for _, f := range old[:len(old)-keepReports] {
			_ = os.Remove(f)
		}
	}
}

func (r *reports) send(link, id string, in reportIn) error {
	n := seen{N: 1}
	if in.Seen != nil {
		n = *in.Seen
	}
	title, rows := summarize(in).lines(in, n)
	msg := fmt.Sprintf("**%s** · نسخة %s", title, in.Version)
	top := title + " · نسخة " + in.Version + "\n\n"
	for _, l := range rows {
		if !strings.HasSuffix(l[0], "؟") {
			l[0] += ":"
		}
		msg += "\n> **" + l[0] + "** " + strings.ReplaceAll(l[1], "\n", "\n> ")
		top += l[0] + " " + l[1] + "\n"
	}
	// nothing in a report may call anyone or open a preview
	p, _ := json.Marshal(map[string]any{"content": msg, "flags": 4, "allowed_mentions": map[string]any{"parse": []string{}}})
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("payload_json", string(p))
	if in.Text != "" {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="files[0]"; filename="report-`+id+`.txt"`)
		h.Set("Content-Type", "text/plain; charset=utf-8")
		if f, err := w.CreatePart(h); err == nil {
			_, _ = io.WriteString(f, "\ufeff"+strings.ReplaceAll(top+"\n──────── للمبرمج (ما تحتاج تقرا اللي تحت) ────────\n\n"+in.Text, "\n", "\r\n"))
		}
	}
	_ = w.Close()
	resp, err := r.client.Post(link, w.FormDataContentType(), &body)
	if err != nil {
		return fmt.Errorf("discord could not be reached")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("discord answered %d", resp.StatusCode)
	}
	return nil
}

func (r *reports) handle(s *store) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Origin") != "" { // the program sends these, never a web page
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin"})
			return
		}
		var in reportIn
		if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 256<<10)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "form"})
			return
		}
		switch code := r.add(in, s.who(clientIP(req)), s.now()); code {
		case "":
			writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
		case "limit":
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": code})
		case "server":
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": code})
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": code})
		}
	}
}
