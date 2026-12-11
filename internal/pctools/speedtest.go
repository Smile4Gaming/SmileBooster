// Internet speed test against Cloudflare's free speed-test endpoints (the same
// ones speed.cloudflare.com uses): latency, download and upload, measured with
// several parallel connections so a fast fiber line is actually filled.
package pctools

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"gamebooster/internal/i18n"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// SpeedResult is the outcome of a speed test (speeds in Mbps, times in ms).
type SpeedResult struct {
	OK     bool    `json:"ok"`
	Err    string  `json:"err"`
	Ping   float64 `json:"ping"`
	Jitter float64 `json:"jitter"`
	Down   float64 `json:"down"`
	Up     float64 `json:"up"`
	Colo   string  `json:"colo"` // Cloudflare data-center code that served the test, e.g. "KWI"
	When   string  `json:"when"`
}

// appendSpeedHistory adds r to the JSON history file, keeping the newest keep runs.
func appendSpeedHistory(path string, r SpeedResult, keep int) []SpeedResult {
	h := append([]SpeedResult{r}, loadSpeedHistory(path)...)
	if len(h) > keep {
		h = h[:keep]
	}
	if b, err := json.MarshalIndent(h, "", " "); err == nil {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, b, 0o644)
	}
	return h
}

// loadSpeedHistory reads the saved runs, newest first.
func loadSpeedHistory(path string) []SpeedResult {
	var h []SpeedResult
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &h)
	}
	return h
}

// speedConfig is overridable in tests.
type speedConfig struct {
	base              string
	pings             int
	downFor, upFor    time.Duration
	warmup            time.Duration
	downConn, upConn  int
	downBytes, upSize int
}

var speedDefaults = speedConfig{
	base: "https://speed.cloudflare.com", pings: 10,
	downFor: 10 * time.Second, upFor: 8 * time.Second, warmup: 2 * time.Second,
	downConn: 8, upConn: 6, downBytes: 50_000_000, upSize: 8 << 20,
}

// SpeedTest runs the full test. progress receives the stage ("ping", "down",
// "up") and the live speed in Mbps (or the ping in ms).
func SpeedTest(progress func(stage string, value float64)) SpeedResult {
	return speedTest(context.Background(), speedDefaults, progress)
}

// SpeedTestCtx is SpeedTest that stops as soon as ctx is cancelled.
func SpeedTestCtx(ctx context.Context, progress func(stage string, value float64)) SpeedResult {
	return speedTest(ctx, speedDefaults, progress)
}

// speedReq builds a request with the headers the speed-test site expects.
func speedReq(ctx context.Context, method, url string, body io.Reader) *http.Request {
	req, _ := http.NewRequestWithContext(ctx, method, url, body)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) SmileBooster/2")
	req.Header.Set("Referer", "https://speed.cloudflare.com/")
	return req
}

func speedClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConnsPerHost: 16,
		// HTTP/1.1 only: one TCP connection per stream, like real speed tests
		// (HTTP/2 would squeeze every stream into a single connection).
		TLSNextProto:       map[string]func(string, *tls.Conn) http.RoundTripper{},
		DisableCompression: true,
	}}
}

func speedTest(ctx context.Context, c speedConfig, progress func(string, float64)) SpeedResult {
	if progress == nil {
		progress = func(string, float64) {}
	}
	cl := speedClient()
	defer cl.CloseIdleConnections()
	var res SpeedResult

	// --- latency: small requests; the first one (TLS handshake) is discarded
	var rtts []float64
	for i := 0; i <= c.pings; i++ {
		req := speedReq(ctx, "GET", c.base+"/__down?bytes=0", nil)
		t0 := time.Now()
		resp, err := cl.Do(req)
		if err == nil && resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			if i == 0 {
				res.Err = i18n.T("سيرفر الاختبار رفض الطلب (") + strconv.Itoa(resp.StatusCode) + i18n.T("). جرّب بعد شوي.")
				return res
			}
			continue
		}
		if err != nil {
			if i == 0 {
				res.Err = i18n.T("ما قدرنا نوصل لسيرفر الاختبار. تأكد إن الإنترنت شغّال.")
				return res
			}
			continue
		}
		d := float64(time.Since(t0).Microseconds()) / 1000
		if res.Colo == "" {
			res.Colo = coloOf(resp.Header)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if i > 0 {
			rtts = append(rtts, d)
			progress("ping", d)
		}
	}
	res.Ping, res.Jitter = latencyStats(rtts)

	// --- download
	res.Down = measure(ctx, c.downFor, c.warmup, c.downConn, func(ctx context.Context, count func(int)) {
		resp, err := cl.Do(speedReq(ctx, "GET", c.base+"/__down?bytes="+strconv.Itoa(c.downBytes), nil))
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			return
		}
		if resp.StatusCode != http.StatusOK { // an error page is not download speed
			resp.Body.Close()
			time.Sleep(200 * time.Millisecond)
			return
		}
		_, _ = io.Copy(io.Discard, &countingReader{r: resp.Body, n: count})
		resp.Body.Close()
	}, func(v float64) { progress("down", v) })

	// --- upload
	payload := make([]byte, c.upSize)
	_, _ = rand.Read(payload) // random so nothing on the way can compress it
	res.Up = measure(ctx, c.upFor, c.warmup, c.upConn, func(ctx context.Context, count func(int)) {
		body := &countingReader{r: bytes.NewReader(payload), n: count}
		req := speedReq(ctx, "POST", c.base+"/__up", body)
		req.ContentLength = int64(len(payload))
		req.Header.Set("Content-Type", "application/octet-stream")
		resp, err := cl.Do(req)
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			return
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}, func(v float64) { progress("up", v) })

	res.OK = res.Down > 0
	if !res.OK {
		res.Err = i18n.T("انقطع الاتصال وقت الاختبار. جرّب مرة ثانية.")
	}
	return res
}

// measure runs conns parallel workers for dur and returns the average Mbps,
// ignoring the first warmup (TCP slow start). live gets the speed 4x a second.
func measure(parent context.Context, dur, warmup time.Duration, conns int,
	work func(ctx context.Context, count func(int)), live func(float64)) float64 {
	ctx, cancel := context.WithTimeout(parent, dur)
	defer cancel()
	var total, afterWarm atomic.Int64
	start := time.Now()
	count := func(n int) {
		total.Add(int64(n))
		if time.Since(start) >= warmup {
			afterWarm.Add(int64(n))
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < conns; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				work(ctx, count)
			}
		}()
	}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	var lastBytes int64
	lastT := start
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case now := <-tick.C:
			b := total.Load()
			if dt := now.Sub(lastT).Seconds(); dt > 0 {
				live(float64(b-lastBytes) * 8 / dt / 1e6)
			}
			lastBytes, lastT = b, now
		}
	}
	wg.Wait()
	secs := time.Since(start).Seconds() - warmup.Seconds()
	if secs <= 0 {
		return 0
	}
	return float64(afterWarm.Load()) * 8 / secs / 1e6
}

type countingReader struct {
	r io.Reader
	n func(int)
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.n(n)
	}
	return n, err
}

// latencyStats returns the median round-trip and the average change between
// consecutive samples (jitter), in ms.
func latencyStats(rtts []float64) (median, jitter float64) {
	if len(rtts) == 0 {
		return 0, 0
	}
	for i := 1; i < len(rtts); i++ {
		d := rtts[i] - rtts[i-1]
		if d < 0 {
			d = -d
		}
		jitter += d
	}
	if len(rtts) > 1 {
		jitter /= float64(len(rtts) - 1)
	}
	s := append([]float64(nil), rtts...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		median = s[len(s)/2]
	} else {
		median = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	return median, jitter
}

// coloOf finds the Cloudflare data center from the response headers.
func coloOf(h http.Header) string {
	if c := h.Get("Cf-Meta-Colo"); c != "" {
		return c
	}
	if ray := h.Get("Cf-Ray"); ray != "" {
		if i := strings.LastIndexByte(ray, '-'); i >= 0 {
			return ray[i+1:]
		}
	}
	return ""
}
