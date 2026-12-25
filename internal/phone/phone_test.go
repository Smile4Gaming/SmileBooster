package phone

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShare(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, `Tom & "Clancy" مقطع.mp4`)
	if os.WriteFile(f, []byte("0123456789"), 0o644) != nil {
		f = filepath.Join(dir, "Tom & Clancy.mp4") // Windows allows no quotes in names
		_ = os.WriteFile(f, []byte("0123456789"), 0o644)
	}
	_ = os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("no"), 0o644)
	took := make(chan int64, 4)
	s, err := Offer(net.IPv4(127, 0, 0, 1), f, true, func(n int64) { took <- n })
	if err != nil {
		t.Fatal(err)
	}
	get := func(u, rng string) (int, string, http.Header) {
		r, _ := http.NewRequest("GET", u, nil)
		if rng != "" {
			r.Header.Set("Range", rng)
		}
		c, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Body.Close()
		b, _ := io.ReadAll(c.Body)
		return c.StatusCode, string(b), c.Header
	}
	if c, b, _ := get(s.URL, ""); c != 200 || !strings.Contains(b, `dir="rtl"`) || strings.Contains(b, `"Clancy"`) || !strings.Contains(b, "Tom &amp;") {
		t.Fatal(c, b)
	}
	if c, b, h := get(s.URL+"view", "bytes=2-4"); c != 206 || b != "234" || h.Get("Content-Type") != "video/mp4" {
		t.Fatal(c, b)
	}
	if len(took) != 0 {
		t.Fatal("watching is not taking")
	}
	if c, b, h := get(s.URL+"save", ""); c != 200 || b != "0123456789" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") {
		t.Fatal(c, b)
	}
	select {
	case n := <-took:
		if n != 10 {
			t.Fatal(n)
		}
	case <-time.After(time.Second):
		t.Fatal("not told")
	}
	root := s.URL[:strings.Index(s.URL[8:], "/")+8]
	for _, u := range []string{root + "/", root + "/x/save", s.URL + "../secret.txt", s.URL + "secret.txt", s.URL + "%2e%2e/secret.txt", root + "/" + s.token} {
		if c, b, _ := get(u, ""); c != 404 && !(c == 200 && strings.Contains(b, "<title>")) || strings.Contains(b, "no\n") || b == "no" {
			t.Fatal(u, c, b)
		}
	}
	s.Close()
	s.Close()
	<-s.Done()
	if _, err := http.Get(s.URL); err == nil {
		t.Fatal("still offered")
	}
	if _, err := Offer(net.IPv4(127, 0, 0, 1), dir, false, nil); err == nil {
		t.Fatal("a folder is not offered")
	}
}
