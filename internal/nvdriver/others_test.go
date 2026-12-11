package nvdriver

import (
	"testing"
	"time"
)

func TestOtherCards(t *testing.T) {
	list := ParseAdapters([]byte(`[{"n":"Intel(R) UHD Graphics 770","v":"31.0.101.4502","d":"2023-06-01","c":"Intel Corporation"},
		{"n":"AMD Radeon RX 7800 XT","v":"32.0.21013.1000","d":"2026-01-21","c":"Advanced Micro Devices, Inc."},
		{"n":"Parsec Virtual Display Adapter","v":"0.45.0.0","d":"2022-01-01","c":"Parsec Cloud, Inc."}]`))
	a, ok := PickOther(list)
	if !ok || a.Vendor() != "amd" || a.Name != "AMD Radeon RX 7800 XT" {
		t.Fatalf("amd first: %+v %v", a, ok)
	}
	if _, ok := PickOther(append(list, Adapter{Name: "NVIDIA GeForce RTX 4070"})); ok {
		t.Fatal("an NVIDIA card is handled by the NVIDIA check")
	}
	one := ParseAdapters([]byte(`{"n":"Intel(R) Arc(TM) A770 Graphics","v":"32.0.101.8864","d":"2026-07-20","c":"Intel Corporation"}`))
	if a, ok := PickOther(one); !ok || a.Vendor() != "intel" || !IntelArc(a.Name) {
		t.Fatalf("intel: %+v", one)
	}
	if IntelArc("Intel(R) Iris(R) Xe Graphics") {
		t.Fatal("Iris Xe uses another Intel package")
	}
}

func TestIntelPage(t *testing.T) {
	page := `<div>Intel® Arc™ Graphics - Windows*</div><span>Latest</span>
	<div class="dc-page-banner">Version 32.0.101.9175 WHQL Certified November 4, 2026 ID #785597</div>
	<select><option>32.0.101.8864</option></select>`
	if v := ParseIntelPage(page); v != "32.0.101.9175" {
		t.Fatalf("version %q", v)
	}
	if !NewerDotted("32.0.101.9175", "32.0.101.8864") || NewerDotted("32.0.101.8864", "32.0.101.9175") || NewerDotted("1.2.3.4", "1.2.3.4") {
		t.Fatal("compare")
	}
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if d := AgeDays("2026-07-20", now); d != 144 {
		t.Fatalf("age %d", d)
	}
	if AgeDays("", now) != -1 {
		t.Fatal("unknown age")
	}
}
