// Package sysinfo collects the computer's hardware inventory (motherboard, CPU,
// GPU, RAM, storage and power supply) with their serial numbers, for the
// "device specs" page. On Windows it reads WMI/CIM through PowerShell; the
// result is cached because hardware doesn't change while the program runs.
package sysinfo

import (
	"fmt"
	"gamebooster/internal/i18n"
	"strings"
)

// KV is one extra detail line under a component.
type KV struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Item is a single physical component.
type Item struct {
	Value   string `json:"value"`  // the main line, e.g. the model name
	Serial  string `json:"serial"` // serial number, empty when the part reports none
	Details []KV   `json:"details"`
}

// Group is a category of components shown as one card.
type Group struct {
	Title string `json:"title"`
	Icon  string `json:"icon"`
	Items []Item `json:"items"`
	Note  string `json:"note"`
}

// Specs is the whole inventory.
type Specs struct {
	OS     string  `json:"os"`
	Groups []Group `json:"groups"`
	Error  string  `json:"error"`
}

// rec is one record from the collector (one WMI object), platform-independent so
// the transform below can be unit-tested anywhere.
type rec struct {
	Kind         string  `json:"kind"`
	Name         string  `json:"name"`
	Caption      string  `json:"caption"`
	Build        string  `json:"build"`
	Manufacturer string  `json:"manufacturer"`
	Product      string  `json:"product"`
	Serial       string  `json:"serial"`
	Bios         string  `json:"bios"`
	Cores        int     `json:"cores"`
	Threads      int     `json:"threads"`
	Clock        int     `json:"clock"`
	Socket       string  `json:"socket"`
	Driver       string  `json:"driver"`
	Vram         float64 `json:"vram"`
	Capacity     float64 `json:"capacity"`
	Speed        int     `json:"speed"`
	CSpeed       int     `json:"cspeed"`
	Part         string  `json:"part"`
	Locator      string  `json:"locator"`
	MemType      int     `json:"memtype"`
	Size         float64 `json:"size"`
	Media        string  `json:"media"`
	Bus          string  `json:"bus"`
	Iface        string  `json:"iface"`
	Pnp          string  `json:"pnp"`
	W            int     `json:"w"`
	H            int     `json:"h"`
	Hz           int     `json:"hz"`
	Charge       int     `json:"charge"`
	Design       float64 `json:"design"`
	Full         float64 `json:"full"`
	Health       string  `json:"health"` // disk SMART health status
	Wear         int     `json:"wear"`   // SSD life used, %
	TempC        int     `json:"temp"`   // disk temperature, °C
	Hours        int     `json:"hours"`  // power-on hours
}

// build turns the raw records into the grouped inventory the UI renders.
func build(recs []rec) Specs {
	var s Specs
	var cpu, gpu, ram, disk, display, battery []Item
	var board Group
	var ramTotal float64
	var ramCount int

	for _, r := range recs {
		switch r.Kind {
		case "os":
			s.OS = clean(r.Caption)
			if b := clean(r.Build); b != "" {
				s.OS += " (Build " + b + ")"
			}
		case "board":
			name := joinNonEmpty(" ", clean(r.Manufacturer), clean(r.Product))
			if name == "" {
				name = i18n.T("اللوحة الأم")
			}
			var d []KV
			if v := clean(r.Bios); v != "" {
				d = append(d, KV{"BIOS", v})
			}
			board = Group{Title: i18n.T("اللوحة الأم"), Icon: "board",
				Items: []Item{{Value: name, Serial: clean(r.Serial), Details: d}}}
		case "cpu":
			var d []KV
			if r.Cores > 0 {
				core := fmt.Sprintf(i18n.T("%d نواة"), r.Cores)
				if r.Threads > 0 {
					core += fmt.Sprintf(i18n.T(" / %d خيط"), r.Threads)
				}
				d = append(d, KV{i18n.T("الأنوية"), core})
			}
			if r.Clock > 0 {
				d = append(d, KV{i18n.T("التردد"), fmt.Sprintf("%.2f GHz", float64(r.Clock)/1000)})
			}
			if v := clean(r.Socket); v != "" {
				d = append(d, KV{i18n.T("المقبس"), v})
			}
			cpu = append(cpu, Item{Value: clean(r.Name), Serial: clean(r.Serial), Details: d})
		case "gpu":
			var d []KV
			if v := clean(r.Driver); v != "" {
				d = append(d, KV{i18n.T("التعريف"), v})
			}
			if r.Vram > 0 {
				d = append(d, KV{i18n.T("الذاكرة"), humanBytes(r.Vram)})
			}
			gpu = append(gpu, Item{Value: clean(r.Name), Details: d})
		case "ram":
			ramCount++
			ramTotal += r.Capacity
			name := memTypeName(r.MemType)
			if r.Capacity > 0 {
				name = joinNonEmpty(" ", name, humanBytes(r.Capacity))
			}
			if mf := clean(r.Manufacturer); mf != "" {
				name = joinNonEmpty(" — ", name, mf)
			}
			if p := clean(r.Part); p != "" {
				name = joinNonEmpty(" ", name, p)
			}
			var d []KV
			sp := r.CSpeed
			if sp == 0 {
				sp = r.Speed
			}
			if sp > 0 {
				d = append(d, KV{i18n.T("السرعة"), fmt.Sprintf("%d MHz", sp)})
			}
			if v := clean(r.Locator); v != "" {
				d = append(d, KV{i18n.T("الفتحة"), v})
			}
			ram = append(ram, Item{Value: name, Serial: clean(r.Serial), Details: d})
		case "ramtotal":
			if r.Capacity > 0 {
				ramTotal = r.Capacity
			}
		case "disk":
			var d []KV
			if r.Size > 0 {
				d = append(d, KV{i18n.T("السعة"), humanBytes(r.Size)})
			}
			if h := diskHealth(r.Health); h != "" {
				d = append(d, KV{i18n.T("الصحة"), h})
			}
			if r.Wear > 0 {
				d = append(d, KV{i18n.T("العمر المستهلك"), fmt.Sprintf(i18n.T("%d%% (المتبقّي %d%%)"), r.Wear, 100-r.Wear)})
			}
			if r.TempC > 0 && r.TempC < 120 {
				d = append(d, KV{i18n.T("الحرارة"), fmt.Sprintf("%d°C", r.TempC)})
			}
			if r.Hours > 0 {
				d = append(d, KV{i18n.T("ساعات التشغيل"), fmt.Sprintf(i18n.T("%d ساعة"), r.Hours)})
			}
			name := clean(r.Name)
			if name == "" {
				name = i18n.T("قرص تخزين")
			}
			d = append([]KV{{i18n.T("النوع"), diskKind(r)}}, d...)
			disk = append(disk, Item{Value: name, Serial: clean(r.Serial), Details: d})
		case "display":
			if r.W > 0 && r.H > 0 {
				val := fmt.Sprintf("%d × %d", r.W, r.H)
				var d []KV
				if r.Hz > 0 {
					d = append(d, KV{i18n.T("معدّل التحديث"), fmt.Sprintf("%d Hz", r.Hz)})
				}
				display = append(display, Item{Value: val, Details: d})
			}
		case "battery":
			var d []KV
			if r.Charge > 0 {
				d = append(d, KV{i18n.T("الشحن الحالي"), fmt.Sprintf("%d%%", r.Charge)})
			}
			val := i18n.T("بطارية")
			if r.Design > 0 && r.Full > 0 {
				health := r.Full / r.Design * 100
				if health > 100 {
					health = 100
				}
				val = fmt.Sprintf(i18n.T("صحة البطارية %.0f%%"), health)
				d = append(d, KV{i18n.T("السعة"), fmt.Sprintf("%.0f / %.0f mWh", r.Full, r.Design)})
			}
			battery = append(battery, Item{Value: val, Details: d})
		}
	}

	if len(board.Items) > 0 {
		s.Groups = append(s.Groups, board)
	}
	if len(cpu) > 0 {
		s.Groups = append(s.Groups, Group{Title: i18n.T("المعالج"), Icon: "cpu", Items: cpu})
	}
	if len(gpu) > 0 {
		s.Groups = append(s.Groups, Group{Title: i18n.T("كرت الشاشة"), Icon: "gpu", Items: gpu})
	}
	if len(display) > 0 {
		s.Groups = append(s.Groups, Group{Title: i18n.T("الشاشة"), Icon: "spec", Items: display})
	}
	if len(ram) > 0 {
		note := fmt.Sprintf(i18n.T("%d قطعة"), ramCount)
		if ramTotal > 0 {
			note = i18n.T("المجموع ") + humanBytes(ramTotal) + " • " + note
		}
		s.Groups = append(s.Groups, Group{Title: i18n.T("الرام (الذاكرة)"), Icon: "ram", Items: ram, Note: note})
	}
	if len(disk) > 0 {
		s.Groups = append(s.Groups, Group{Title: i18n.T("وحدات التخزين"), Icon: "disk", Items: disk})
	}
	if len(battery) > 0 {
		s.Groups = append(s.Groups, Group{Title: i18n.T("البطارية"), Icon: "power", Items: battery})
	}
	s.Groups = append(s.Groups, Group{Title: i18n.T("مزود الطاقة (PSU)"), Icon: "power",
		Note: i18n.T("ويندوز ما يقدر يقرأ نوع أو سيريال مزود الطاقة من أغلب الأجهزة — المعلومة مب متوفرة إلا لمزودات معينة فيها مراقبة عبر USB.")})
	return s
}

// ExportText renders the inventory as a plain-text report for saving/sharing.
func ExportText(s Specs) string {
	var b strings.Builder
	b.WriteString(i18n.T("Smile Booster — مواصفات الجهاز\n"))
	b.WriteString("================================\n")
	if s.OS != "" {
		b.WriteString(i18n.T("نظام التشغيل: ") + s.OS + "\n")
	}
	b.WriteString("\n")
	for _, g := range s.Groups {
		b.WriteString("■ " + g.Title)
		if g.Note != "" {
			b.WriteString("  (" + g.Note + ")")
		}
		b.WriteString("\n")
		for _, it := range g.Items {
			b.WriteString("  • " + it.Value + "\n")
			for _, d := range it.Details {
				b.WriteString("      - " + d.Label + ": " + d.Value + "\n")
			}
			if it.Serial != "" {
				b.WriteString(i18n.T("      - السيريال: ") + it.Serial + "\n")
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// ---------------------------------------------------------------- helpers

func clean(s string) string {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "", "to be filled by o.e.m.", "default string", "none", "not specified",
		"system manufacturer", "system product name", "o.e.m.", "unknown", "0":
		return ""
	}
	return s
}

func joinNonEmpty(sep string, parts ...string) string {
	out := parts[:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

func humanBytes(b float64) string {
	const g = 1024 * 1024 * 1024
	switch {
	case b >= 1024*g:
		return fmt.Sprintf("%.2f TB", b/(1024*g))
	case b >= g:
		v := b / g
		if v >= 100 || v == float64(int64(v)) {
			return fmt.Sprintf("%.0f GB", v)
		}
		return fmt.Sprintf("%.1f GB", v)
	default:
		return fmt.Sprintf("%.0f MB", b/(1024*1024))
	}
}

func memTypeName(t int) string {
	switch t {
	case 34, 35, 36:
		return "DDR5"
	case 26:
		return "DDR4"
	case 24:
		return "DDR3"
	case 21:
		return "DDR2"
	}
	return "RAM"
}

// diskHealth translates the SMART health status into Arabic.
func diskHealth(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "healthy":
		return i18n.T("سليم ✓")
	case "warning":
		return i18n.T("تحذير ⚠")
	case "unhealthy":
		return i18n.T("غير سليم ✗")
	case "", "unknown":
		return ""
	}
	return s
}

// diskKind turns the media/bus (or the fallback interface/PNP id) into an
// Arabic label that tells M.2 NVMe, SATA SSD and spinning hard disks apart.
func diskKind(r rec) string {
	media := strings.ToUpper(strings.TrimSpace(r.Media))
	bus := strings.ToUpper(strings.TrimSpace(r.Bus))
	switch {
	case bus == "NVME" || strings.Contains(strings.ToUpper(r.Pnp), "NVME"):
		return "SSD M.2 (NVMe)"
	case media == "SSD" && bus == "SATA":
		return "SSD (SATA)"
	case media == "SSD" || media == "4":
		return "SSD"
	case media == "HDD" || media == "3":
		return i18n.T("هارد (HDD)")
	}
	iface := strings.ToUpper(strings.TrimSpace(r.Iface))
	switch {
	case iface == "USB" || bus == "USB":
		return i18n.T("قرص USB")
	case bus != "" && bus != "UNKNOWN":
		return bus
	case iface != "":
		return iface
	}
	return i18n.T("قرص")
}
