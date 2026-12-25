package studio

import "testing"

// A gap shorter than a second is found when asked for, and a sliver of it stays.
func TestDeadTimeShortGaps(t *testing.T) {
	quiet := []Range{{From: 2, To: 2.3}, {From: 5, To: 5.15}, {From: 8, To: 11}}
	got := DeadTime(quiet, nil, false, 0.3, 0.25, 20)
	if len(got) != 2 || got[0].From < 2.05 || got[0].To > 2.25 || got[0].To-got[0].From < 0.15 {
		t.Fatalf("0.3s: %v", got)
	}
	if got = DeadTime(quiet, nil, false, 0.1, 0.25, 20); len(got) != 3 {
		t.Fatalf("0.1s: %v", got)
	}
	if got = DeadTime(quiet, nil, false, 2, 0.25, 20); len(got) != 1 || got[0].From != 8.25 || got[0].To != 10.75 {
		t.Fatalf("2s: %v", got)
	}
}
