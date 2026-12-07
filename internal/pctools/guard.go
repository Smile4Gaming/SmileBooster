// PCGuard: read the scan reports (Reports\Scan_<date>\report.json and
// findings.json), compare scans, and read the fix runs (Quarantine\Fix_<date>\).
// Platform-independent so it is unit-tested.
package pctools

import (
	"encoding/json"
	"gamebooster/internal/i18n"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// GuardFinding is one problem from a scan, as the page shows it.
type GuardFinding struct {
	ID         string `json:"id"`
	Severity   string `json:"severity"` // critical | high | medium | low | info
	SeverityAr string `json:"severityAr"`
	Category   string `json:"category"`
	CategoryAr string `json:"categoryAr"`
	Title      string `json:"title"`
	Why        string `json:"why"`
	Advice     string `json:"advice"`
	Item       string `json:"item"`
	Fixable    bool   `json:"fixable"`
	FixAr      string `json:"fixAr"`
	Key        string `json:"key"`     // stays the same across scans (see IgnoreKey)
	Ignored    bool   `json:"ignored"` // the owner said he knows it
}

// GuardChange is something added or removed since the previous scan.
type GuardChange struct {
	Kind   string `json:"kind"`
	KindAr string `json:"kindAr"`
	Change string `json:"change"` // added | removed | updated
	Item   string `json:"item"`
	Old    string `json:"old,omitempty"` // for "updated": what it was before
}

// GuardCounts counts findings by severity.
type GuardCounts struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
	Info     int `json:"info"`
}

// GuardReport is one scan.
type GuardReport struct {
	Name     string         `json:"name"` // Scan_20261126_231456
	When     string         `json:"when"`
	Minutes  float64        `json:"minutes"`
	Counts   GuardCounts    `json:"counts"`
	Fixable  int            `json:"fixable"`
	Ignored  int            `json:"ignored"`
	Findings []GuardFinding `json:"findings"`
	Changes  []GuardChange  `json:"changes"`
}

// GuardScanInfo is one line of the scan history.
type GuardScanInfo struct {
	Name    string      `json:"name"`
	When    string      `json:"when"`
	Counts  GuardCounts `json:"counts"`
	Total   int         `json:"total"`
	Fixable int         `json:"fixable"`
	Added   int         `json:"added"`
}

var (
	scanNameRx = regexp.MustCompile(`^Scan_\d{8}_\d{6}$`)
	fixNameRx  = regexp.MustCompile(`^Fix_\d{8}_\d{6}$`)
	findIDRx   = regexp.MustCompile(`^F\d{1,5}$`)
	ownAppRx   = regexp.MustCompile(`(?i)smile ?booster`)
)

func whenOf(iso string) string {
	w := strings.Replace(iso, "T", " ", 1)
	if len(w) > 16 {
		w = w[:16]
	}
	return w
}

// parseGuardReport reads report.json (or findings.json) of one scan. Findings
// about Smile Booster itself are dropped: they must never be "fixed".
func parseGuardReport(name string, b []byte) (GuardReport, bool) {
	var raw struct {
		Meta struct {
			Started string  `json:"Started"`
			Minutes float64 `json:"Minutes"`
		} `json:"Meta"`
		Findings json.RawMessage `json:"Findings"`
		Changes  json.RawMessage `json:"Changes"`
	}
	if json.Unmarshal(trimBOM(b), &raw) != nil {
		return GuardReport{}, false
	}
	r := GuardReport{Name: name, When: whenOf(raw.Meta.Started), Minutes: raw.Meta.Minutes}
	for _, f := range list(raw.Findings) {
		var x struct {
			Id, Severity, SeverityAr, Category, CategoryAr, Title, Why, Advice, Item, FixAr string
			Fix                                                                             json.RawMessage
		}
		if json.Unmarshal(f, &x) != nil {
			continue
		}
		if ownAppRx.MatchString(x.Item) || ownAppRx.MatchString(string(x.Fix)) {
			continue
		}
		fixable := len(x.Fix) > 0 && string(x.Fix) != "null"
		g := GuardFinding{ID: x.Id, Severity: x.Severity, SeverityAr: x.SeverityAr, Category: x.Category,
			CategoryAr: x.CategoryAr, Title: x.Title, Why: x.Why, Advice: strings.ReplaceAll(x.Advice, "§", ""),
			Item: x.Item, Fixable: fixable, FixAr: x.FixAr}
		r.Findings = append(r.Findings, g)
		switch x.Severity {
		case "critical":
			r.Counts.Critical++
		case "high":
			r.Counts.High++
		case "medium":
			r.Counts.Medium++
		case "low":
			r.Counts.Low++
		default:
			r.Counts.Info++
		}
		if fixable {
			r.Fixable++
		}
	}
	for _, c := range list(raw.Changes) {
		var x GuardChange
		var y struct{ Kind, KindAr, Change, Item, Old string }
		if json.Unmarshal(c, &y) == nil {
			x = GuardChange{y.Kind, y.KindAr, y.Change, y.Item, y.Old}
			r.Changes = append(r.Changes, x)
		}
	}
	sevOrder := map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3, "info": 4}
	sort.SliceStable(r.Findings, func(i, j int) bool { return sevOrder[r.Findings[i].Severity] < sevOrder[r.Findings[j].Severity] })
	return r, true
}

// loadGuardReport reads one scan folder (report.json, else findings.json).
func loadGuardReport(reportsDir, name string) (GuardReport, bool) {
	if !scanNameRx.MatchString(name) {
		return GuardReport{}, false
	}
	for _, f := range []string{"report.json", "findings.json"} {
		if b, err := os.ReadFile(filepath.Join(reportsDir, name, f)); err == nil {
			r, ok := parseGuardReport(name, b)
			if ok {
				r = applyIgnore(r, ignoreSet(readIgnore(ignorePath(reportsDir))))
			}
			return r, ok
		}
	}
	return GuardReport{}, false
}

// listGuardScans returns the scan history, newest first.
func listGuardScans(reportsDir string) []GuardScanInfo {
	entries, _ := os.ReadDir(reportsDir)
	var out []GuardScanInfo
	for _, e := range entries {
		if !e.IsDir() || !scanNameRx.MatchString(e.Name()) {
			continue
		}
		r, ok := loadGuardReport(reportsDir, e.Name())
		if !ok {
			continue
		}
		added := 0
		for _, c := range r.Changes {
			if c.Change == "added" {
				added++
			}
		}
		out = append(out, GuardScanInfo{Name: r.Name, When: r.When, Counts: r.Counts, Total: len(r.Findings), Fixable: r.Fixable, Added: added})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

// GuardDiff compares two scans: what is new in the newer one, what was solved,
// and what is still there.
type GuardDiff struct {
	Older  string         `json:"older"`
	Newer  string         `json:"newer"`
	New    []GuardFinding `json:"new"`
	Solved []GuardFinding `json:"solved"`
	Still  int            `json:"still"`
}

func findingKey(f GuardFinding) string { return f.Category + "|" + f.Title + "|" + f.Item }

func compareGuard(older, newer GuardReport) GuardDiff {
	d := GuardDiff{Older: older.Name, Newer: newer.Name}
	inOld := map[string]bool{}
	for _, f := range older.Findings {
		inOld[findingKey(f)] = true
	}
	inNew := map[string]bool{}
	for _, f := range newer.Findings {
		k := findingKey(f)
		inNew[k] = true
		if inOld[k] {
			d.Still++
		} else if !f.Ignored {
			d.New = append(d.New, f)
		}
	}
	for _, f := range older.Findings {
		if !inNew[findingKey(f)] {
			d.Solved = append(d.Solved, f)
		}
	}
	return d
}

// ---- fix runs

// GuardFixItem is the result of one fix.
type GuardFixItem struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Item    string `json:"item"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// GuardFixRun is one press of "fix" (one Quarantine\Fix_<date> folder).
type GuardFixRun struct {
	Name        string         `json:"name"`
	When        string         `json:"when"`
	Scan        string         `json:"scan"`
	Items       []GuardFixItem `json:"items"`
	OK          int            `json:"ok"`
	NeedRestart bool           `json:"needRestart"`
	Backups     int            `json:"backups"`
	Restored    bool           `json:"restored"`
}

func parseFixRun(name string, b []byte, restored bool) (GuardFixRun, bool) {
	var raw struct {
		Scan, Time  string
		Results     json.RawMessage
		Backups     json.RawMessage
		NeedRestart bool
	}
	if json.Unmarshal(trimBOM(b), &raw) != nil {
		return GuardFixRun{}, false
	}
	r := GuardFixRun{Name: name, When: whenOf(raw.Time), Scan: raw.Scan, NeedRestart: raw.NeedRestart,
		Backups: len(list(raw.Backups)), Restored: restored}
	for _, x := range list(raw.Results) {
		var it struct {
			Id, Title, Item, Message string
			Ok                       bool
		}
		if json.Unmarshal(x, &it) == nil {
			r.Items = append(r.Items, GuardFixItem{it.Id, it.Title, it.Item, it.Ok, it.Message})
			if it.Ok {
				r.OK++
			}
		}
	}
	return r, true
}

func listFixRuns(quarantineDir string) []GuardFixRun {
	entries, _ := os.ReadDir(quarantineDir)
	var out []GuardFixRun
	for _, e := range entries {
		if !e.IsDir() || !fixNameRx.MatchString(e.Name()) {
			continue
		}
		dir := filepath.Join(quarantineDir, e.Name())
		b, err := os.ReadFile(filepath.Join(dir, "fix_results.json"))
		if err != nil {
			continue
		}
		_, rerr := os.Stat(filepath.Join(dir, "restored.json"))
		if r, ok := parseFixRun(e.Name(), b, rerr == nil); ok && len(r.Items) > 0 {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

// GuardRestoreResult is what Restore.ps1 reports.
type GuardRestoreResult struct {
	OK       bool     `json:"ok"`
	Message  string   `json:"message"`
	Done     int      `json:"done"`
	Failed   int      `json:"failed"`
	Skipped  []string `json:"skipped"` // security fixes that stay on
	Already  bool     `json:"already"`
	Problems []string `json:"problems"`
}

func parseRestoreResult(b []byte) GuardRestoreResult {
	var raw struct {
		Results json.RawMessage
		Skipped json.RawMessage
		Already bool
		Missing bool
	}
	if json.Unmarshal(trimBOM(b), &raw) != nil {
		return GuardRestoreResult{Message: i18n.T("ما قدرنا نقرا نتيجة الرجوع.")}
	}
	r := GuardRestoreResult{Already: raw.Already}
	for _, x := range list(raw.Results) {
		var it struct {
			What, Message string
			Ok            bool
		}
		if json.Unmarshal(x, &it) == nil {
			if it.Ok {
				r.Done++
			} else if it.What != "" || it.Message != "" {
				r.Failed++
				r.Problems = append(r.Problems, strings.TrimSpace(it.What+": "+it.Message))
			}
		}
	}
	for _, x := range list(raw.Skipped) {
		var s string
		if json.Unmarshal(x, &s) == nil && s != "" {
			r.Skipped = append(r.Skipped, s)
		}
	}
	switch {
	case raw.Missing:
		r.Message = i18n.T("ما لقينا سجل هذا الإصلاح.")
	case raw.Already:
		r.OK, r.Message = true, i18n.T("هذا الإصلاح انرجع من قبل.")
	case r.Failed == 0:
		r.OK, r.Message = true, i18n.T("رجع كل شي مثل ما كان قبل الإصلاح ✓")
	default:
		r.OK = r.Done > 0
		r.Message = i18n.T("رجع أغلب الأشياء، وفيه أشياء ما رجعت. التفاصيل تحت.")
	}
	return r
}

// validFixIDs keeps only IDs that look like finding IDs.
func validFixIDs(ids []string) []string {
	var out []string
	for _, id := range ids {
		if findIDRx.MatchString(id) {
			out = append(out, id)
		}
	}
	return out
}

// rewriteRoot replaces an old folder prefix inside a JSON file's text (paths
// are JSON-escaped), so backups moved from Desktop\PC still restore.
func rewriteRoot(text, oldRoot, newRoot string) string {
	esc := func(s string) string { b, _ := json.Marshal(s); return strings.Trim(string(b), `"`) }
	return strings.ReplaceAll(strings.ReplaceAll(text, esc(oldRoot), esc(newRoot)), oldRoot, newRoot)
}

func jsonUnmarshalLoose(b []byte, v any) error { return json.Unmarshal(trimBOM(b), v) }
