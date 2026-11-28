package pctools

import (
	"context"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestLatencyStats(t *testing.T) {
	m, j := latencyStats([]float64{10, 12, 11, 30, 10})
	if m != 11 {
		t.Errorf("median = %v, want 11", m)
	}
	// diffs 2,1,19,20 -> 10.5
	if math.Abs(j-10.5) > 1e-9 {
		t.Errorf("jitter = %v, want 10.5", j)
	}
	if m, j := latencyStats(nil); m != 0 || j != 0 {
		t.Error("empty input should give zeros")
	}
}

func TestSpeedTestAgainstLocalServer(t *testing.T) {
	chunk := make([]byte, 64<<10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/__down":
			n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
			w.Header().Set("Cf-Ray", "8a1b2c3d4e5f-KWI")
			for n > 0 {
				k := min(n, len(chunk))
				if _, err := w.Write(chunk[:k]); err != nil {
					return
				}
				n -= k
			}
		case "/__up":
			_, _ = io.Copy(io.Discard, r.Body)
		}
	}))
	defer srv.Close()

	cfg := speedConfig{base: srv.URL, pings: 3, downFor: 600 * time.Millisecond, upFor: 600 * time.Millisecond,
		warmup: 100 * time.Millisecond, downConn: 2, upConn: 2, downBytes: 2 << 20, upSize: 256 << 10}
	stages := map[string]int{}
	r := speedTest(context.Background(), cfg, func(s string, _ float64) { stages[s]++ })
	if !r.OK || r.Down <= 0 || r.Up <= 0 {
		t.Fatalf("got %+v", r)
	}
	if r.Colo != "KWI" {
		t.Errorf("colo = %q, want KWI", r.Colo)
	}
	if stages["ping"] != 3 || stages["down"] == 0 || stages["up"] == 0 {
		t.Errorf("progress stages = %v", stages)
	}
}

func TestSpeedTestNoServer(t *testing.T) {
	cfg := speedDefaults
	cfg.base = "http://127.0.0.1:1" // nothing listens here
	r := speedTest(context.Background(), cfg, nil)
	if r.OK || r.Err == "" {
		t.Errorf("expected a friendly error, got %+v", r)
	}
}

func TestSpeedTestRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "blocked", http.StatusForbidden)
	}))
	defer srv.Close()
	cfg := speedDefaults
	cfg.base = srv.URL
	r := speedTest(context.Background(), cfg, nil)
	if r.OK || r.Err == "" || r.Down != 0 {
		t.Errorf("a refusing server must give an error, got %+v", r)
	}
}

func TestSpeedHistory(t *testing.T) {
	path := t.TempDir() + "/sub/speed-history.json"
	for i := 1; i <= 5; i++ {
		appendSpeedHistory(path, SpeedResult{OK: true, Down: float64(i)}, 3)
	}
	h := loadSpeedHistory(path)
	if len(h) != 3 || h[0].Down != 5 || h[2].Down != 3 {
		t.Errorf("history = %+v, want newest 3 (5,4,3)", h)
	}
}
