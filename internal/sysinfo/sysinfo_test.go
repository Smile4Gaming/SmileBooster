package sysinfo

import (
	"strings"
	"testing"
)

func TestDiskKind(t *testing.T) {
	cases := []struct {
		r    rec
		want string
	}{
		{rec{Media: "SSD", Bus: "NVMe"}, "SSD M.2 (NVMe)"},
		{rec{Bus: "NVMe"}, "SSD M.2 (NVMe)"},
		{rec{Media: "SSD", Bus: "SATA"}, "SSD (SATA)"},
		{rec{Media: "SSD"}, "SSD"},
		{rec{Media: "HDD"}, "هارد (HDD)"},
		{rec{Iface: "USB"}, "قرص USB"},
		{rec{Pnp: `USBSTOR\\DISK&VEN...`, Iface: "USB"}, "قرص USB"},
		{rec{Pnp: `SCSI\\DISK&VEN_NVME...`}, "SSD M.2 (NVMe)"},
		{rec{Media: "3"}, "هارد (HDD)"}, // numeric CIM media type
		{rec{Media: "4"}, "SSD"},
	}
	for i, c := range cases {
		if got := diskKind(c.r); got != c.want {
			t.Errorf("case %d: diskKind=%q want %q", i, got, c.want)
		}
	}
}

func TestHumanBytes(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{16 * 1024 * 1024 * 1024, "16 GB"},
		{12 * 1024 * 1024 * 1024, "12 GB"},
		{2 * 1024 * 1024 * 1024 * 1024, "2.00 TB"},
		{500 * 1024 * 1024, "500 MB"},
	}
	for _, c := range cases {
		if got := humanBytes(c.in); got != c.want {
			t.Errorf("humanBytes(%v)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestBuildGroupsAndPSU(t *testing.T) {
	recs := []rec{
		{Kind: "os", Caption: "Windows 11 Pro", Build: "22631"},
		{Kind: "board", Manufacturer: "ASUS", Product: "To Be Filled By O.E.M.", Serial: "123"},
		{Kind: "cpu", Name: "AMD Ryzen 7 7800X3D", Cores: 8, Threads: 16, Clock: 4200, Socket: "AM5", Serial: "ABC"},
		{Kind: "ram", Capacity: 16 * 1024 * 1024 * 1024, Speed: 6000, MemType: 34, Locator: "DIMM_A2", Serial: "R1"},
		{Kind: "ramtotal", Capacity: 16 * 1024 * 1024 * 1024},
		{Kind: "disk", Name: "Samsung 990 PRO", Media: "SSD", Bus: "NVMe", Size: 2 * 1024 * 1024 * 1024 * 1024, Serial: "S1"},
	}
	s := build(recs)
	if s.OS != "Windows 11 Pro (Build 22631)" {
		t.Errorf("OS = %q", s.OS)
	}
	// Product was an OEM placeholder, so the board name should be just "ASUS".
	var board *Group
	titles := map[string]*Group{}
	for i := range s.Groups {
		titles[s.Groups[i].Title] = &s.Groups[i]
		if s.Groups[i].Icon == "board" {
			board = &s.Groups[i]
		}
	}
	if board == nil || board.Items[0].Value != "ASUS" {
		t.Errorf("board = %+v", board)
	}
	if ram := titles["الرام (الذاكرة)"]; ram == nil || ram.Note == "" {
		t.Errorf("ram group/note missing: %+v", ram)
	}
	// PSU group must always be present, with only an explanatory note.
	psu := titles["مزود الطاقة (PSU)"]
	if psu == nil || psu.Note == "" || len(psu.Items) != 0 {
		t.Errorf("psu group wrong: %+v", psu)
	}
	if ds := titles["وحدات التخزين"]; ds == nil || ds.Items[0].Details[0].Value != "SSD M.2 (NVMe)" {
		t.Errorf("disk group wrong: %+v", ds)
	}
}

func TestBuildDisplayAndBattery(t *testing.T) {
	recs := []rec{
		{Kind: "display", W: 2560, H: 1440, Hz: 165},
		{Kind: "battery", Charge: 82, Design: 60000, Full: 51000},
	}
	s := build(recs)
	titles := map[string]*Group{}
	for i := range s.Groups {
		titles[s.Groups[i].Title] = &s.Groups[i]
	}
	d := titles["الشاشة"]
	if d == nil || d.Items[0].Value != "2560 × 1440" || len(d.Items[0].Details) == 0 {
		t.Errorf("display wrong: %+v", d)
	}
	b := titles["البطارية"]
	if b == nil || b.Items[0].Value != "صحة البطارية 85%" { // 51000/60000 = 85%
		t.Errorf("battery wrong: %+v", b)
	}
}

func TestExportText(t *testing.T) {
	s := Specs{OS: "Windows 11 Pro", Groups: []Group{
		{Title: "المعالج", Items: []Item{{Value: "AMD Ryzen 7", Serial: "ABC", Details: []KV{{"الأنوية", "8 نواة"}}}}},
		{Title: "مزود الطاقة (PSU)", Note: "غير متوفر"},
	}}
	out := ExportText(s)
	for _, want := range []string{"Windows 11 Pro", "AMD Ryzen 7", "الأنوية: 8 نواة", "السيريال: ABC", "مزود الطاقة", "غير متوفر"} {
		if !strings.Contains(out, want) {
			t.Errorf("export missing %q in:\n%s", want, out)
		}
	}
}

func TestDiskHealthDetails(t *testing.T) {
	recs := []rec{
		{Kind: "disk", Name: "Samsung SSD 990 PRO", Media: "SSD", Bus: "NVMe",
			Size: 2 * 1024 * 1024 * 1024 * 1024, Serial: "S1", Health: "Healthy", Wear: 4, TempC: 42, Hours: 1200},
	}
	s := build(recs)
	var disk *Group
	for i := range s.Groups {
		if s.Groups[i].Title == "وحدات التخزين" {
			disk = &s.Groups[i]
		}
	}
	if disk == nil {
		t.Fatal("no storage group")
	}
	got := map[string]string{}
	for _, d := range disk.Items[0].Details {
		got[d.Label] = d.Value
	}
	if got["النوع"] != "SSD M.2 (NVMe)" {
		t.Errorf("type = %q", got["النوع"])
	}
	if got["الصحة"] != "سليم ✓" {
		t.Errorf("health = %q", got["الصحة"])
	}
	if got["العمر المستهلك"] != "4% (المتبقّي 96%)" {
		t.Errorf("wear = %q", got["العمر المستهلك"])
	}
	if got["الحرارة"] != "42°C" {
		t.Errorf("temp = %q", got["الحرارة"])
	}
	if got["ساعات التشغيل"] != "1200 ساعة" {
		t.Errorf("hours = %q", got["ساعات التشغيل"])
	}
}

func TestDiskHealthTranslate(t *testing.T) {
	cases := map[string]string{"Healthy": "سليم ✓", "Warning": "تحذير ⚠", "Unhealthy": "غير سليم ✗", "": "", "Unknown": ""}
	for in, want := range cases {
		if got := diskHealth(in); got != want {
			t.Errorf("diskHealth(%q)=%q want %q", in, got, want)
		}
	}
}
