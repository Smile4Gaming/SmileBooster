package pctools

import (
	"math"
	"sort"
)

// LineStats sums pings to one place over a while.
type LineStats struct {
	Sent   int     `json:"sent"`
	Lost   int     `json:"lost"`
	Loss   float64 `json:"loss"`   // %
	Avg    float64 `json:"avg"`    // ms
	P95    float64 `json:"p95"`    // ms
	Jitter float64 `json:"jitter"` // ms, average change between pings
}

// Stats sums a list of ping times (negative = lost).
func Stats(rtts []float64) LineStats {
	var s LineStats
	var got []float64
	prev, jsum, jn := -1.0, 0.0, 0
	for _, r := range rtts {
		s.Sent++
		if r < 0 {
			s.Lost++
			continue
		}
		got = append(got, r)
		if prev >= 0 {
			jsum += math.Abs(r - prev)
			jn++
		}
		prev = r
	}
	if s.Sent > 0 {
		s.Loss = float64(s.Lost) * 100 / float64(s.Sent)
	}
	if len(got) > 0 {
		sum := 0.0
		for _, v := range got {
			sum += v
		}
		s.Avg = sum / float64(len(got))
		sort.Float64s(got)
		s.P95 = got[min(len(got)-1, int(float64(len(got))*0.95))]
	}
	if jn > 0 {
		s.Jitter = jsum / float64(jn)
	}
	return s
}

// LineVerdict says where a problem is: "ok", "home" (Wi-Fi / cable / router:
// the router itself drops or lags), "isp" (the router is fine, the internet
// isn't), or "busy" (fine but the line is loaded: big jumps in ping).
func LineVerdict(router, internet LineStats) string {
	switch {
	case router.Sent < 5 || internet.Sent < 5:
		return "short"
	case router.Loss >= 1 || router.P95 > 30 || router.Jitter > 8:
		return "home"
	case internet.Loss >= 1 || internet.Jitter > 15:
		return "isp"
	case internet.P95-internet.Avg > 60:
		return "busy"
	}
	return "ok"
}
