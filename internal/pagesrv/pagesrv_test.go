package pagesrv

import (
	"bufio"
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPageAndStream(t *testing.T) {
	s, err := Start(func() []byte { return []byte("<html>hi</html>") })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := http.Get(s.Base())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != "<html>hi</html>" {
		t.Fatalf("page: %q", b)
	}
	// wrong key, wrong host
	if res, _ := http.Get(strings.Replace(s.Base(), s.key, "nope", 1)); res.StatusCode != 404 {
		t.Fatalf("wrong key: %d", res.StatusCode)
	}
	req, _ := http.NewRequest("GET", s.Base(), nil)
	req.Host = "evil.example:80"
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 403 {
		t.Fatalf("wrong host: %d", res.StatusCode)
	}

	// the stream: every picture arrives whole, the newest first for a new reader
	s.Frame([]byte("first"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ = http.NewRequestWithContext(ctx, "GET", s.Base()+"preview.mjpg", nil)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	_, params, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || params["boundary"] != boundary {
		t.Fatalf("type %q %v", res.Header.Get("Content-Type"), err)
	}
	mr := multipart.NewReader(bufio.NewReader(res.Body), boundary)
	read := func() string {
		p, err := mr.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(p)
		return string(b)
	}
	if got := read(); got != "first" {
		t.Fatalf("first: %q", got)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		s.Frame([]byte("second"))
		time.Sleep(50 * time.Millisecond)
		s.Frame([]byte("third"))
	}()
	if got := read(); got != "second" {
		t.Fatalf("second: %q", got)
	}
	if got := read(); got != "third" {
		t.Fatalf("third: %q", got)
	}
}

// A picture is shown as soon as it is whole: the boundary follows it right away.
func TestPictureEndsAtOnce(t *testing.T) {
	s, _ := Start(func() []byte { return nil })
	defer s.Close()
	s.Frame([]byte("only"))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", s.Base()+"preview.mjpg", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	buf := make([]byte, 0, 256)
	tmp := make([]byte, 256)
	for !strings.Contains(string(buf), "only\r\n--"+boundary+"\r\n") {
		n, err := res.Body.Read(tmp)
		if err != nil {
			t.Fatalf("%v after %q", err, buf)
		}
		buf = append(buf, tmp[:n]...)
	}
}
