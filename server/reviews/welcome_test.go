package main

import (
	"image/gif"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestWelcome(t *testing.T) {
	s, err := newStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"smile4gaming.jpg", "a.jpg", "wwwwwwwwwwwwwwwwwwwwwwwwwwwwwwww.jpg", "john.doe_99.jpg", "%D8%AD%D8%B3%D9%8A%D9%86.jpg", "%7Busername%7D.jpg", ".jpg"} {
		rr := httptest.NewRecorder()
		s.routes().ServeHTTP(rr, httptest.NewRequest("GET", "/api/welcome/"+p, nil))
		if rr.Code != 200 {
			t.Fatalf("%s: %d", p, rr.Code)
		}
		im, err := jpeg.Decode(rr.Body)
		if err != nil || im.Bounds().Dx() != 1024 || im.Bounds().Dy() != 500 {
			t.Fatalf("%s: %v", p, err)
		}
	}
}

func TestWelcomeMoving(t *testing.T) {
	s, err := newStore(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"smile4gaming.gif", "wwwwwwwwwwwwwwwwwwwwwwwwwwwwwwww.gif", "john.doe_99.gif", "%D8%AD%D8%B3%D9%8A%D9%86.gif", "%7Busername%7D.gif", ".gif"} {
		rr := httptest.NewRecorder()
		from := time.Now()
		s.routes().ServeHTTP(rr, httptest.NewRequest("GET", "/api/welcome/"+p, nil))
		if rr.Code != 200 || rr.Header().Get("Content-Type") != "image/gif" {
			t.Fatalf("%s: %d", p, rr.Code)
		}
		t.Logf("%s: %d KB in %v", p, rr.Body.Len()>>10, time.Since(from))
		if d := os.Getenv("WELCOME_OUT"); d != "" {
			_ = os.WriteFile(d+"/"+p, rr.Body.Bytes(), 0o600)
		}
		g, err := gif.DecodeAll(rr.Body)
		if err != nil || len(g.Image) != movingFrames || g.LoopCount != 0 {
			t.Fatalf("%s: %v", p, err)
		}
	}
}
