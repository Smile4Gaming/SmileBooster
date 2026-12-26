package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestReports(t *testing.T) {
	dir := t.TempDir()
	s, err := newStore(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := s.routes()
	send := func(ip, origin, body string) int {
		req := httptest.NewRequest("POST", "/api/report", strings.NewReader(body))
		req.Header.Set("CF-Connecting-IP", ip)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	good := `{"kind":"studio","version":"3.1.0","note":"@everyone طفى وأنا أحفظ\nمرتين","text":"=== closed by itself (studio) ===\npanic: x\n\n=== PC ===\nWindows\n","seen":{"n":99}}`
	for body, want := range map[string]int{
		`{"kind":"x","version":"3.1.0","note":"a"}`: 400, `{"kind":"user","version":"@everyone","note":"a"}`: 400,
		`{"kind":"user","version":"3.1.0"}`: 400, `not json`: 400,
		`{"kind":"user","version":"3.1.0","note":"` + strings.Repeat("a", 901) + `"}`: 400,
	} {
		if c := send("9.9.9.9", "", body); c != want {
			t.Errorf("%.60s: %d", body, c)
		}
	}
	if send("9.9.9.9", "https://app.smileserver.uk", good) != 403 {
		t.Error("a web page can send")
	}
	for i := range reportsPerWho + 1 {
		if c := send("1.1.1.1", "", good); (c == 201) != (i < reportsPerWho) {
			t.Errorf("%d: %d", i, c)
		}
	}
	waiting := func() int { f, _ := filepath.Glob(filepath.Join(dir, "reports", "*.json")); return len(f) }
	s.rep.sendAll() // no link yet: they wait
	if waiting() != reportsPerWho {
		t.Fatal(waiting())
	}
	got, down := 0, true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down {
			w.WriteHeader(500)
			return
		}
		var p struct {
			Content  string                   `json:"content"`
			Mentions struct{ Parse []string } `json:"allowed_mentions"`
		}
		if json.Unmarshal([]byte(r.FormValue("payload_json")), &p) != nil || p.Mentions.Parse == nil || len(p.Mentions.Parse) != 0 || !strings.Contains(p.Content, "الاستوديو") || !strings.Contains(p.Content, "> مرتين") || !strings.Contains(p.Content, "خطأ داخل البرنامج") || !strings.Contains(p.Content, "تكررت:**") || strings.Contains(p.Content, "99") {
			t.Errorf("%+v", p)
		}
		f, _, err := r.FormFile("files[0]")
		if err != nil {
			t.Error(err)
			return
		}
		if b, _ := io.ReadAll(f); !strings.Contains(string(b), "panic: x") || !strings.Contains(string(b), "المستخدم كتب: @everyone") {
			t.Errorf("%s", b)
		}
		got++
		w.WriteHeader(204)
	}))
	defer srv.Close()
	s.rep.rx = regexp.MustCompile(`^http://127\.0\.0\.1`)
	_ = os.WriteFile(filepath.Join(dir, "report-webhook.txt"), []byte("\ufeff"+srv.URL+"\r\n"), 0o600)
	if s.rep.sendAll(); got != 0 || waiting() != reportsPerWho {
		t.Error("lost while Discord was down")
	}
	down = false
	for _, f := range func() []string { f, _ := filepath.Glob(filepath.Join(dir, "reports", "*.json")); return f[2:] }() {
		_ = os.Remove(f)
	}
	if s.rep.sendAll(); got != 2 || waiting() != 0 {
		t.Error(got, waiting())
	}
	for v, want := range map[string]bool{"https://discord.com/api/webhooks/123/ab-C_d": true, "https://evil.com/api/webhooks/1/a": false, "https://discord.com.evil.com/api/webhooks/1/a": false, "http://discord.com/api/webhooks/1/a": false} {
		if webhookRx.MatchString(v) != want {
			t.Error(v)
		}
	}
}
