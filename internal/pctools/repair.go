package pctools

import (
	"bufio"
	"strings"
	"time"
)

// SFCResult is what System File Checker did, read from CBS.log (which is
// always written in English, whatever the Windows language).
type SFCResult struct {
	Checked  bool `json:"checked"`  // the check ran to the end
	Repaired int  `json:"repaired"` // files that were broken and got fixed
	Failed   int  `json:"failed"`   // files it could not fix
}

// ParseCBS reads the [SR] lines System File Checker wrote after since.
func ParseCBS(log string, since time.Time) SFCResult {
	var r SFCResult
	sc := bufio.NewScanner(strings.NewReader(log))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.Contains(line, "[SR]") || len(line) < 19 {
			continue
		}
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", line[:19], time.Local); err != nil || t.Before(since.Add(-2*time.Second)) {
			continue
		}
		switch {
		case strings.Contains(line, "Verify complete"):
			r.Checked = true
		case strings.Contains(line, "Cannot repair member file"):
			r.Failed++
		case strings.Contains(line, "Repaired file") || strings.Contains(line, "Repairing corrupted file"):
			r.Repaired++
		}
	}
	return r
}
