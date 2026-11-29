// PCGuard ignore list: findings the owner knows and trusts. They are kept out of
// the counts and the fix list, and shown apart so he can bring them back.
// Stored next to the reports (tools\guard\ignore.json), outside the files the app
// rewrites, so it survives updates and can be edited by hand.
package pctools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// GuardIgnoreEntry is one ignored finding.
type GuardIgnoreEntry struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Item  string `json:"item"`
	When  string `json:"when"`
}

var (
	pidRx   = regexp.MustCompile(`(?i)\s*\(?\bPID\s+\d+\)?`)
	spaceRx = regexp.MustCompile(`\s+`)
)

// IgnoreKey identifies a finding across scans: its category and the first line of
// what it is about, without process IDs (they change every time).
func IgnoreKey(category, item string) string {
	line, _, _ := strings.Cut(item, "\n")
	line = pidRx.ReplaceAllString(line, "")
	line = strings.ToLower(strings.TrimSpace(spaceRx.ReplaceAllString(line, " ")))
	return strings.ToLower(category) + "|" + line
}

// ignorePath is tools\guard\ignore.json, beside the Reports folder.
func ignorePath(reportsDir string) string {
	return filepath.Join(filepath.Dir(reportsDir), "ignore.json")
}

func readIgnore(path string) []GuardIgnoreEntry {
	var out []GuardIgnoreEntry
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(trimBOM(b), &out)
	}
	return out
}

func ignoreSet(list []GuardIgnoreEntry) map[string]bool {
	m := map[string]bool{}
	for _, e := range list {
		if e.Key != "" {
			m[e.Key] = true
		}
	}
	return m
}

// setIgnore adds (on) or removes one entry and saves the list.
func setIgnore(path string, e GuardIgnoreEntry, on bool) ([]GuardIgnoreEntry, error) {
	list := readIgnore(path)
	out := list[:0]
	for _, x := range list {
		if x.Key != e.Key {
			out = append(out, x)
		}
	}
	if on && e.Key != "" {
		if e.When == "" {
			e.When = time.Now().Format("2006-01-02 15:04")
		}
		if r := []rune(e.Item); len(r) > 400 {
			e.Item = string(r[:400])
		}
		out = append(out, e)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return list, err
	}
	return out, nil
}

// applyIgnore marks ignored findings, moves them to the end and counts only the rest.
func applyIgnore(r GuardReport, ign map[string]bool) GuardReport {
	r.Counts, r.Fixable, r.Ignored = GuardCounts{}, 0, 0
	for i := range r.Findings {
		f := &r.Findings[i]
		f.Key = IgnoreKey(f.Category, f.Item)
		f.Ignored = ign[f.Key]
		if f.Ignored {
			r.Ignored++
			continue
		}
		switch f.Severity {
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
		if f.Fixable {
			r.Fixable++
		}
	}
	sort.SliceStable(r.Findings, func(i, j int) bool { return !r.Findings[i].Ignored && r.Findings[j].Ignored })
	return r
}
