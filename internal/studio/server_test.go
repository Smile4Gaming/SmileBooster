package studio

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServer(t *testing.T) {
	dir := t.TempDir()
	s, err := NewServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Page = func() []byte { return []byte("<html>studio</html>") }
	up := filepath.Join(dir, "job1")
	_ = os.MkdirAll(up, 0o755)
	s.UpDir = func(job string) string {
		if job == "job1" {
			return up
		}
		return ""
	}
	media := filepath.Join(dir, "clip.mp4")
	_ = os.WriteFile(media, []byte("0123456789"), 0o644)
	url := s.Add("src", media)

	get := func(u string, hdr map[string]string) (int, string) {
		req, _ := http.NewRequest("GET", u, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	if c, b := get(s.Base(), nil); c != 200 || !strings.Contains(b, "studio") {
		t.Fatalf("page: %d %s", c, b)
	}
	if c, b := get(url, map[string]string{"Range": "bytes=2-4"}); c != 206 || b != "234" {
		t.Fatalf("range: %d %q", c, b)
	}
	wrongKey := strings.Replace(url, s.key, strings.Repeat("0", 32), 1)
	if c, _ := get(wrongKey, nil); c != 404 {
		t.Fatalf("wrong key served: %d", c)
	}
	if c, _ := get(s.Base()+"f/other", nil); c != 404 {
		t.Fatal("unknown file served")
	}
	put := func(u, body string) int {
		req, _ := http.NewRequest("PUT", u, strings.NewReader(body))
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if c := put(s.Base()+"up/job1/a.png", "png!"); c != 204 {
		t.Fatalf("upload: %d", c)
	}
	if b, _ := os.ReadFile(filepath.Join(up, "a.png")); string(b) != "png!" {
		t.Fatal("upload not saved")
	}
	if c := put(s.Base()+"up/job1/..%2f..%2fx.png", "x"); c == 204 {
		t.Fatal("path escape allowed")
	}
	if c := put(s.Base()+"up/nojob/a.png", "x"); c != 404 {
		t.Fatalf("unknown job: %d", c)
	}
}
