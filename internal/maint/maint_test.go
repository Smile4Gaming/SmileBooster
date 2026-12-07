package maint

import (
	"path/filepath"
	"testing"
	"time"
)

func TestSchedule(t *testing.T) {
	loc := time.FixedZone("KWT", 3*3600)
	fri := []int{int(time.Friday)}
	// Thursday 2026-12-03 10:00: next is Friday 04:00, nothing owed yet
	thu := time.Date(2026, 12, 3, 10, 0, 0, 0, loc)
	if n := Next(thu, fri, "04:00"); n != time.Date(2026, 12, 4, 4, 0, 0, 0, loc) {
		t.Errorf("next: %v", n)
	}
	lastRun := time.Date(2026, 11, 27, 4, 1, 0, 0, loc) // ran last Friday
	if Due(thu, lastRun, fri, "04:00") {
		t.Error("not due on Thursday")
	}
	// the PC was off at 04:00 Friday; it starts at 13:00: make it up
	friNoon := time.Date(2026, 12, 4, 13, 0, 0, 0, loc)
	if !Due(friNoon, lastRun, fri, "04:00") {
		t.Error("a missed run must be made up")
	}
	if Due(friNoon, time.Date(2026, 12, 4, 13, 0, 0, 0, loc), fri, "04:00") {
		t.Error("already ran after the slot")
	}
	if !Next(thu, nil, "04:00").IsZero() || Due(friNoon, lastRun, nil, "04:00") {
		t.Error("no days chosen: never")
	}
	if n := Next(time.Date(2026, 12, 4, 3, 0, 0, 0, loc), fri, "bad"); n.Hour() != 4 {
		t.Errorf("bad time falls back to 04:00: %v", n)
	}
}

func TestReports(t *testing.T) {
	p := filepath.Join(t.TempDir(), "m.json")
	for i := 0; i < 12; i++ {
		Save(p, Report{When: time.Now().Format("2006-01-02 15:04"), Minutes: i, Lines: []Line{{Task: TaskClean, OK: true}}}, 10)
	}
	l := Load(p)
	if len(l) != 10 || l[0].Minutes != 11 {
		t.Errorf("keep newest 10: %d %+v", len(l), l[0])
	}
}
