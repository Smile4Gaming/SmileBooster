package pctools

import (
	"testing"
	"time"
)

func TestParseCBS(t *testing.T) {
	since := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)
	log := `2026-12-07 09:59:00, Info                  CSI    00000001 [SR] Verify complete
2026-12-07 10:01:00, Info                  CSI    00000002 [SR] Verifying 100 components
2026-12-07 10:05:00, Info                  CSI    00000003 [SR] Repairing corrupted file \??\C:\Windows\System32\x.dll
2026-12-07 10:05:01, Info                  CSI    00000004 [SR] Cannot repair member file [l:10]"y.dll"
2026-12-07 10:09:00, Info                  CSI    00000005 [SR] Verify complete`
	r := ParseCBS(log, since)
	if !r.Checked || r.Repaired != 1 || r.Failed != 1 {
		t.Fatalf("%+v", r)
	}
	if r := ParseCBS(log, since.Add(time.Hour)); r.Checked {
		t.Fatal("old lines must not count")
	}
}
