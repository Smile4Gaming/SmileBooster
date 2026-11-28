package sensors

import (
	"testing"
	"time"
)

func TestSmoothBridgesMomentaryGaps(t *testing.T) {
	h := &Hub{}
	base := time.Now()
	window := 5 * time.Second
	mk := func(v float64) *float64 { return &v }

	// 1) a good reading is kept as-is and remembered
	r1 := Reading{CPUTemp: mk(60), CPUSource: "CPU Package", GPUTemp: mk(70), GPUSource: "D3DKMT"}
	h.smooth(&r1, base, window)
	if r1.CPUTemp == nil || *r1.CPUTemp != 60 || r1.GPUTemp == nil || *r1.GPUTemp != 70 {
		t.Fatalf("fresh reading altered: %+v", r1)
	}

	// 2) one second later both reads fail -> last good values are carried forward,
	//    including the sensor-source labels (this is the "--" flicker fix)
	r2 := Reading{}
	h.smooth(&r2, base.Add(time.Second), window)
	if r2.CPUTemp == nil || *r2.CPUTemp != 60 {
		t.Fatalf("CPU temp not held: %v", r2.CPUTemp)
	}
	if r2.GPUTemp == nil || *r2.GPUTemp != 70 {
		t.Fatalf("GPU temp not held: %v", r2.GPUTemp)
	}
	if r2.CPUSource != "CPU Package" || r2.GPUSource != "D3DKMT" {
		t.Fatalf("source not held: %q / %q", r2.CPUSource, r2.GPUSource)
	}

	// 3) if it stays missing past the window, it finally shows "--" (nil)
	r3 := Reading{}
	h.smooth(&r3, base.Add(7*time.Second), window)
	if r3.CPUTemp != nil || r3.GPUTemp != nil {
		t.Fatalf("should have expired: cpu=%v gpu=%v", r3.CPUTemp, r3.GPUTemp)
	}

	// 4) a fresh value resumes immediately
	r4 := Reading{CPUTemp: mk(55)}
	h.smooth(&r4, base.Add(8*time.Second), window)
	if r4.CPUTemp == nil || *r4.CPUTemp != 55 {
		t.Fatalf("fresh value not taken: %v", r4.CPUTemp)
	}
}

func TestSmoothNeverInventsWhenAlwaysMissing(t *testing.T) {
	h := &Hub{}
	base := time.Now()
	for i := 0; i < 5; i++ {
		r := Reading{} // PawnIO not installed: CPU temp never arrives
		h.smooth(&r, base.Add(time.Duration(i)*time.Second), 5*time.Second)
		if r.CPUTemp != nil {
			t.Fatalf("invented a value at sample %d: %v", i, *r.CPUTemp)
		}
	}
}
