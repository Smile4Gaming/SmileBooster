package nvdriver

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Other graphics cards (AMD, Intel). Intel shows its newest driver on one
// official page, so the version is compared; AMD has no such place for
// programs, so an old driver is pointed out by its age instead.

const (
	// IntelArcPage is Intel's official driver for Arc cards and Core Ultra graphics.
	IntelArcPage = "https://www.intel.com/content/www/us/en/download/785597/intel-arc-iris-xe-graphics-windows.html"
	// IntelDetectPage finds the right Intel driver for older Intel graphics.
	IntelDetectPage = "https://www.intel.com/content/www/us/en/support/detect.html"
	// AMDPage is AMD's official driver download page.
	AMDPage = "https://www.amd.com/en/support/download/drivers.html"
	// OldAfter is when a driver that can't be compared counts as old.
	OldAfter = 120 * 24 * time.Hour
)

// Adapter is a graphics card as Windows lists it.
type Adapter struct {
	Name    string `json:"n"`
	Version string `json:"v"` // Windows driver version, e.g. 32.0.101.9175
	Date    string `json:"d"` // yyyy-mm-dd
	Maker   string `json:"c"` // AdapterCompatibility
}

// Vendor is "nvidia", "amd", "intel" or "".
func (a Adapter) Vendor() string {
	s := strings.ToLower(a.Name + " " + a.Maker)
	switch {
	case strings.Contains(s, "nvidia"):
		return "nvidia"
	case strings.Contains(s, "advanced micro devices") || strings.Contains(s, "radeon") || strings.Contains(s, "amd "):
		return "amd"
	case strings.Contains(s, "intel"):
		return "intel"
	}
	return ""
}

// ParseAdapters reads the PowerShell list (one object or an array).
func ParseAdapters(js []byte) []Adapter {
	var list []Adapter
	if json.Unmarshal(js, &list) != nil {
		var one Adapter
		if json.Unmarshal(js, &one) == nil && one.Name != "" {
			list = []Adapter{one}
		}
	}
	return list
}

// PickOther chooses the card whose driver matters when there is no NVIDIA
// card: an AMD card before Intel graphics (Intel graphics next to an AMD
// card is the processor's, not the one games use).
func PickOther(list []Adapter) (Adapter, bool) {
	var amd, intel *Adapter
	for i := range list {
		switch list[i].Vendor() {
		case "nvidia":
			return Adapter{}, false
		case "amd":
			if amd == nil {
				amd = &list[i]
			}
		case "intel":
			if intel == nil {
				intel = &list[i]
			}
		}
	}
	if amd != nil {
		return *amd, true
	}
	if intel != nil {
		return *intel, true
	}
	return Adapter{}, false
}

// IntelArc reports whether the Intel driver on IntelArcPage is the one for this graphics.
func IntelArc(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "arc") || strings.Contains(n, "core ultra")
}

var intelLatest = regexp.MustCompile(`(?is)Latest.{0,400}?Version\s*(\d{2,3}\.\d+\.\d+\.\d+)`)

// ParseIntelPage finds the newest version on Intel's driver page.
func ParseIntelPage(html string) string {
	if m := intelLatest.FindStringSubmatch(html); m != nil {
		return m[1]
	}
	return ""
}

// IntelLatest reads the newest Arc driver version from Intel's page.
func IntelLatest(ctx context.Context) (string, error) {
	b, err := get(ctx, IntelArcPage)
	if err != nil {
		return "", err
	}
	if v := ParseIntelPage(string(b)); v != "" {
		return v, nil
	}
	return "", errNoVersion
}

type versionError string

func (e versionError) Error() string { return string(e) }

const errNoVersion = versionError("no version on the page")

// NewerDotted reports whether a ("32.0.101.9175") is newer than b, part by part.
func NewerDotted(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, e1 := strconv.Atoi(pa[i])
		y, e2 := strconv.Atoi(pb[i])
		if e1 != nil || e2 != nil {
			return false
		}
		if x != y {
			return x > y
		}
	}
	return len(pa) > len(pb)
}

// AgeDays is how old a driver dated yyyy-mm-dd is (-1 when unknown).
func AgeDays(date string, now time.Time) int {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return -1
	}
	return int(now.Sub(t).Hours() / 24)
}
