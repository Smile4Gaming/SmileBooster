package sensors

import (
	"testing"
	"time"
)

type fake struct{ closed bool }

func (f *fake) Name() string { return "fake" }
func (f *fake) Read(r *Reading) {
	r.CPUTemp, r.CPUCores, r.GPUTemp = F(60), F(71), F(55)
}
func (f *fake) Close() { f.closed = true }

type broken struct{}

func (broken) Name() string    { return "broken" }
func (broken) Read(r *Reading) { panic("sensor failure") }
func (broken) Close()          {}

func TestHub(t *testing.T) {
	choice := ""
	h := NewHub(func() time.Duration { return 0 }, func() string { return choice })
	got := make(chan Reading, 20)
	h.OnReading = func(r Reading) { got <- r }
	f := &fake{}
	h.Run(func() ([]Provider, string) { return []Provider{broken{}, f}, "ok" })
	r := <-got
	if r.CPUTemp == nil || *r.CPUTemp != 60 || r.Status != "ok" {
		t.Fatalf("reading %+v", r)
	}
	choice = "cores"
	time.Sleep(1200 * time.Millisecond)
	for len(got) > 1 {
		<-got
	}
	r = <-got
	if *r.CPUTemp != 71 {
		t.Fatalf("cores choice not applied: %v", *r.CPUTemp)
	}
	h.Stop()
	time.Sleep(700 * time.Millisecond)
	if !f.closed {
		t.Fatal("providers not closed")
	}
}

func TestDecoders(t *testing.T) {
	ci := parseIdentifier("AMD Ryzen 7 5800X 8-Core Processor", "AuthenticAMD", "AMD64 Family 25 Model 33 Stepping 2")
	if ci.family != 0x19 || ci.model != 0x21 {
		t.Fatalf("identifier %+v", ci)
	}
	// Intel: valid bit + readout 30 below TjMax 100 -> 70 °C
	if v, ok := intelTemp(0x80000000|30<<16, 100); !ok || v != 70 {
		t.Fatalf("intel %v %v", v, ok)
	}
	if _, ok := intelTemp(30<<16, 100); ok {
		t.Fatal("invalid reading accepted")
	}
	if intelTjMax(105<<16) != 105 || intelTjMax(0) != 100 {
		t.Fatal("tjmax")
	}
	// AMD: 50.0 °C -> raw = 400 << 21
	if v, src := amdTctl(400<<21, 0); v != 50 || src != "Tctl/Tdie" {
		t.Fatalf("tctl %v %s", v, src)
	}
	if v, _ := amdTctl(400<<21|0x80000, 0); v != 1 {
		t.Fatalf("range select %v", v)
	}
	if v, src := amdTctl(560<<21, amdTctlOffset("AMD Ryzen 7 2700X Eight-Core Processor")); v != 60 || src != "Tdie" {
		t.Fatalf("2700X offset %v %s", v, src)
	}
	// CCD: valid bit (0x800) + 752 -> 752*0.125 - 49 = 45 °C (same as Linux k10temp)
	if v, ok := amdCCD(0x800|752, false); !ok || v != 45 {
		t.Fatalf("ccd %v %v", v, ok)
	}
	if _, ok := amdCCD(0, false); ok {
		t.Fatal("empty ccd accepted")
	}
	if _, ok := amdCCD(752, false); ok {
		t.Fatal("reading without valid bit must be rejected (negative)")
	}
	if _, ok := amdCCD(752, true); ok {
		t.Fatal("turin needs valid bit")
	}
	if v, ok := amdCCD(0x800|752, true); !ok || v != 45 {
		t.Fatal("turin ccd")
	}
	// K10: 400 (>>21 field) / 8 = 50 °C
	if v := amdK10Temp(400<<21, 0x10, 4); v != 50 {
		t.Fatalf("k10 %v", v)
	}
}
