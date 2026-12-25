package play

import (
	"encoding/json"
	"os"
	"sync"
)

// Report is one time a game was played.
type Report struct {
	Exe   string   `json:"exe"`
	Name  string   `json:"name"`
	At    int64    `json:"at"`   // when it ended (unix seconds)
	Secs  int64    `json:"secs"` // how long
	Check *Verdict `json:"check,omitempty"`
}

// KeepReports is how many are kept.
const KeepReports = 30

var reportsMu sync.Mutex

// Reports reads the reports, newest first.
func Reports(path string) []Report {
	reportsMu.Lock()
	defer reportsMu.Unlock()
	return readReports(path)
}

func readReports(path string) []Report {
	out := []Report{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &out) != nil || out == nil {
			return []Report{}
		}
	}
	return out
}

// AddReport keeps a new one at the top.
func AddReport(path string, r Report) error {
	reportsMu.Lock()
	defer reportsMu.Unlock()
	list := append([]Report{r}, readReports(path)...)
	if len(list) > KeepReports {
		list = list[:KeepReports]
	}
	b, err := json.MarshalIndent(list, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
