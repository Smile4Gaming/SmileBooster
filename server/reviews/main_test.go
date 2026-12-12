package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func post(t *testing.T, h http.Handler, body string, ip, origin string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/reviews", strings.NewReader(body))
	req.Header.Set("CF-Connecting-IP", ip)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func TestReviews(t *testing.T) {
	dir := t.TempDir()
	s, err := newStore(dir, []string{"https://app.smileserver.uk", "http://127.0.0.1:*"})
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	h := s.routes()
	// the admin list is an empty list (not null) before the first review
	req0 := httptest.NewRequest("GET", "/api/admin/list", nil)
	req0.Header.Set("X-Admin-Key", s.key)
	rec0 := httptest.NewRecorder()
	h.ServeHTTP(rec0, req0)
	if rec0.Code != 200 || strings.TrimSpace(rec0.Body.String()) != "[]" {
		t.Fatalf("empty admin list: %d %q", rec0.Code, rec0.Body.String())
	}
	good := `{"name":"  Hussain  ","stars":5,"text":"برنامج  رهيب\r\n\n\n\nيسرّع اللعب","lang":"ar","ms":9000}`

	if code, m := post(t, h, good, "1.1.1.1", "https://app.smileserver.uk"); code != 201 || m["name"] != "Hussain" || m["text"] != "برنامج رهيب\n\nيسرّع اللعب" {
		t.Fatalf("good: %d %v", code, m)
	}
	// one a day from the same address
	if code, m := post(t, h, good, "1.1.1.1", ""); code != 429 || m["error"] != "limit" {
		t.Fatalf("limit: %d %v", code, m)
	}
	for body, want := range map[string]string{
		`{"name":"A","stars":5,"text":"nice app","ms":9000}`:                           "name",
		`{"name":"Ali","stars":0,"text":"nice app","ms":9000}`:                         "stars",
		`{"name":"Ali","stars":6,"text":"nice app","ms":9000}`:                         "stars",
		`{"name":"Ali","stars":4,"text":"ok","ms":9000}`:                               "text",
		`{"name":"Ali","stars":4,"text":"get it at cheap-keys.com now","ms":9000}`:     "links",
		`{"name":"Ali","stars":4,"text":"join https://x.y","ms":9000}`:                 "links",
		`{"name":"www.spam","stars":4,"text":"nice app","ms":9000}`:                    "links",
		`{"name":"Ali","stars":4,"text":"nice app","ms":800}`:                          "fast",
		`{"name":"Ali","stars":4,"text":"` + strings.Repeat("x", 501) + `","ms":9000}`: "text",
		`not json`: "form",
	} {
		if code, m := post(t, h, body, "2.2.2.2", ""); code != 400 || m["error"] != want {
			t.Errorf("%.40s: got %d %v want %s", body, code, m, want)
		}
	}
	// the trap field: looks fine to the sender, nothing is kept
	if code, _ := post(t, h, `{"name":"Bot","stars":5,"text":"great great","website":"x","ms":9000}`, "3.3.3.3", ""); code != 201 {
		t.Fatalf("trap answer: %d", code)
	}
	// another site's page can't send reviews
	if code, m := post(t, h, `{"name":"Ali","stars":4,"text":"nice app","ms":9000}`, "4.4.4.4", "https://evil.example"); code != 403 || m["error"] != "origin" {
		t.Fatalf("origin: %d %v", code, m)
	}
	if code, _ := post(t, h, `{"name":"Sara","stars":3,"text":"good but could be lighter","ms":9000}`, "5.5.5.5", "http://127.0.0.1:8000"); code != 201 {
		t.Fatalf("second: %d", code)
	}

	sum := s.summary()
	if sum.Count != 2 || sum.Avg != 4 || sum.Stars[4] != 1 || sum.Stars[2] != 1 || sum.Items[0].Name != "Sara" {
		t.Fatalf("summary: %+v", sum)
	}
	// the next day the same address may write again
	clock = clock.Add(25 * time.Hour)
	if code, _ := post(t, h, good, "1.1.1.1", ""); code != 201 {
		t.Fatalf("next day: %d", code)
	}

	// saved, read back after a restart; the sender's address is never kept as is
	raw, _ := os.ReadFile(filepath.Join(dir, "reviews.json"))
	if bytes.Contains(raw, []byte("1.1.1.1")) {
		t.Fatal("raw address saved")
	}
	s2, err := newStore(dir, nil)
	if err != nil || len(s2.items) != 3 || s2.key != s.key {
		t.Fatalf("reload: %v %d", err, len(s2.items))
	}
	if b, _ := filepath.Glob(filepath.Join(dir, "backups", "reviews-*.json")); len(b) != 2 {
		t.Fatalf("daily copies: %v", b)
	}

	// admin: wrong key refused, right key hides and deletes
	req := httptest.NewRequest("POST", "/api/admin/set", strings.NewReader(`{"id":"x","hidden":true}`))
	req.Header.Set("X-Admin-Key", "wrong-wrong-wrong-wrong!")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("wrong key: %d", rec.Code)
	}
	id := s.items[0].ID
	for _, body := range []string{`{"id":"` + id + `","hidden":true}`} {
		req = httptest.NewRequest("POST", "/api/admin/set", strings.NewReader(body))
		req.Header.Set("X-Admin-Key", s.key)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("hide: %d %s", rec.Code, rec.Body)
		}
	}
	if s.summary().Count != 2 {
		t.Fatal("hidden review still shown")
	}
	req = httptest.NewRequest("POST", "/api/admin/set", strings.NewReader(`{"id":"`+id+`","delete":true}`))
	req.Header.Set("X-Admin-Key", s.key)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || len(s.items) != 2 {
		t.Fatalf("delete: %d %d", rec.Code, len(s.items))
	}
	// the public list never shows who sent it or hidden flags
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/reviews", nil))
	if strings.Contains(rec.Body.String(), "who") || rec.Code != 200 {
		t.Fatalf("public list: %s", rec.Body)
	}
}
