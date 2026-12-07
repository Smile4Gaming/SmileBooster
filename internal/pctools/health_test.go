package pctools

import "testing"

func TestHealth(t *testing.T) {
	js := `{"disks":[{"name":"Samsung SSD 990 PRO 2TB","media":"SSD","bus":"NVMe","health":"Healthy","size":2000000000000,"wear":3,"temp":41,"hours":3120,"readErr":0,"writeErr":0},
	{"name":"WD Blue","media":"HDD","bus":"SATA","health":"Healthy","size":1000000000000,"wear":null},
	{"name":"Old SSD","media":"SSD","bus":"SATA","health":"Warning","size":256000000000,"wear":91}],
	"ram":[{"maker":"G.Skill","part":"F5-6000J3038F16G","size":17179869184,"rated":4800,"now":6000,"type":34},{"maker":"G.Skill","part":"F5-6000J3038F16G","size":17179869184,"rated":4800,"now":6000,"type":34}]}`
	r, err := ParseHealth([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	if r.Disks[0].Verdict != "good" || r.Disks[1].Verdict != "good" || r.Disks[2].Verdict != "replace" {
		t.Fatalf("disks: %+v", r.Disks)
	}
	if r.RAM.Kind != "DDR5" || r.RAM.Speed != 6000 || r.RAM.Profile != "on" {
		t.Fatalf("ram: %+v", r.RAM)
	}
	if i := ramInfo([]RAMStick{{Now: 2400, Type: 34}}); i.Speed != 4800 || i.Profile != "off" {
		t.Fatalf("half-rate DDR5: %+v", i)
	}
	var w TempWatch
	f := func(v float64) *float64 { return &v }
	w.Add(f(42), f(35), f(3), f(1))
	w.Add(f(44), f(37), f(5), f(2))
	w.Add(f(78), f(70), f(60), f(95))
	s := w.Snapshot()
	if s["cpuIdle"] != 43 || s["cpuLoad"] != 78 || s["gpuPeak"] != 70 {
		t.Fatalf("temps: %+v", s)
	}
}
