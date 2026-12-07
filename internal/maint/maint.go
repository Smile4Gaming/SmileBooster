// Package maint holds the scheduled-maintenance rules that don't depend on
// Windows: when a run is due, when the next one is, and the saved reports.
package maint

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"
)

// Tasks the owner can choose.
const (
	TaskClean   = "clean"   // temporary files (never the Recycle Bin)
	TaskGuard   = "guard"   // protection scan
	TaskNetwork = "network" // network check
	TaskApps    = "apps"    // update programs through winget
)

// AllTasks in the order they run.
var AllTasks = []string{TaskClean, TaskGuard, TaskNetwork, TaskApps}

// at returns the day's time from "HH:MM" (04:00 when it can't be read).
func at(day time.Time, hhmm string) time.Time {
	h, m := 4, 0
	if a, b, ok := strings.Cut(strings.TrimSpace(hhmm), ":"); ok {
		if x, err := strconv.Atoi(a); err == nil && x >= 0 && x < 24 {
			h = x
		}
		if y, err := strconv.Atoi(b); err == nil && y >= 0 && y < 60 {
			m = y
		}
	}
	return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, day.Location())
}

func hasDay(days []int, d time.Weekday) bool {
	for _, x := range days {
		if x == int(d) {
			return true
		}
	}
	return false
}

// LastSlot is the most recent scheduled time at or before now (zero if none in a week).
func LastSlot(now time.Time, days []int, hhmm string) time.Time {
	for i := 0; i <= 7; i++ {
		d := now.AddDate(0, 0, -i)
		if !hasDay(days, d.Weekday()) {
			continue
		}
		if t := at(d, hhmm); !t.After(now) {
			return t
		}
	}
	return time.Time{}
}

// Next is the next scheduled time after now (zero when no day is chosen).
func Next(now time.Time, days []int, hhmm string) time.Time {
	for i := 0; i <= 7; i++ {
		d := now.AddDate(0, 0, i)
		if !hasDay(days, d.Weekday()) {
			continue
		}
		if t := at(d, hhmm); t.After(now) {
			return t
		}
	}
	return time.Time{}
}

// Due reports whether a run is owed: a scheduled time has passed since the last
// run. A time missed while the PC was off is made up when it starts again.
func Due(now, lastRun time.Time, days []int, hhmm string) bool {
	slot := LastSlot(now, days, hhmm)
	return !slot.IsZero() && lastRun.Before(slot)
}

// Line is one result in a report.
type Line struct {
	Task   string `json:"task"`
	OK     bool   `json:"ok"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// Report is one maintenance run.
type Report struct {
	When    string `json:"when"` // 2006-01-02 15:04
	Manual  bool   `json:"manual"`
	Minutes int    `json:"minutes"`
	Lines   []Line `json:"lines"`
}

// Load reads the saved reports, newest first.
func Load(path string) []Report {
	var out []Report
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// Save adds a report and keeps the newest keep.
func Save(path string, r Report, keep int) []Report {
	list := append([]Report{r}, Load(path)...)
	if len(list) > keep {
		list = list[:keep]
	}
	b, _ := json.MarshalIndent(list, "", "  ")
	_ = os.WriteFile(path, b, 0o644)
	return list
}
