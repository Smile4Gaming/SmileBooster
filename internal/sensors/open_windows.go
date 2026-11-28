//go:build windows

package sensors

import (
	"gamebooster/internal/i18n"
	"strings"

	"gamebooster/internal/config"
	"gamebooster/internal/winsys"
)

// Open creates every provider that works on this PC and returns a status line.
func Open() ([]Provider, string) {
	var list []Provider
	var notes []string
	list = append(list, &systemLoad{})

	name, vendor, ident := winsys.CPUName()
	ci := parseIdentifier(name, vendor, ident)
	pawn := winsys.PawnIOVersion()
	admin := winsys.IsAdmin()
	var cpu Provider
	var err error
	switch {
	case pawn == "":
		notes = append(notes, i18n.T("حرارة المعالج تحتاج تعريف PawnIO"))
	case !admin:
		notes = append(notes, i18n.T("حرارة المعالج تحتاج تشغيل البرنامج كمسؤول"))
	case strings.Contains(vendor, "Intel"):
		if c, e := newIntelCPU(name); e == nil {
			cpu = c
		} else {
			err = e
		}
	case strings.Contains(vendor, "AMD") && ci.family >= 0x17:
		if c, e := newAmdZen(ci); e == nil {
			cpu = c
		} else {
			err = e
		}
	case strings.Contains(vendor, "AMD") && ci.family >= 0x10:
		if c, e := newAmdK10(ci); e == nil {
			cpu = c
		} else {
			err = e
		}
	default:
		notes = append(notes, i18n.T("نوع المعالج غير مدعوم لقراءة الحرارة"))
	}
	if err != nil {
		config.Logf(i18n.T("حرارة المعالج: تعذر تحميل PawnIO (%v)"), err)
		notes = append(notes, i18n.T("تعذر تشغيل PawnIO — جرّب تعيد تشغيل الجهاز بعد تثبيته"))
	}
	if cpu != nil {
		list = append(list, cpu)
	} else {
		list = append(list, &nameOnly{cpu: name})
	}

	if n, err := loadNVML(); err == nil {
		list = append(list, n)
	}
	if d, err := loadD3DKMT(); err == nil {
		list = append(list, d)
	}
	if p, err := loadPdhGPU(); err == nil {
		list = append(list, p)
	}
	list = append(list, &nameOnly{gpu: winsys.DisplayAdapterName()})

	var names []string
	for _, p := range list {
		if _, ok := p.(*nameOnly); ok {
			continue
		}
		names = append(names, p.Name())
	}
	status := i18n.T("مصادر القراءة: ") + strings.Join(names, " + ")
	if len(notes) > 0 {
		status += " | " + strings.Join(notes, i18n.T("، "))
	}
	config.Logf("%s", status)
	return list, status
}

type nameOnly struct{ cpu, gpu string }

func (n *nameOnly) Name() string { return "names" }
func (n *nameOnly) Read(r *Reading) {
	if r.CPUName == "" {
		r.CPUName = n.cpu
	}
	if r.GPUName == "" {
		r.GPUName = n.gpu
	}
}
func (n *nameOnly) Close() {}
