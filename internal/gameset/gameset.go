// Package gameset checks the Windows settings that matter for games, fixes
// them on request and puts them back as they were (the old values are kept
// in a small file before anything changes).
package gameset

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Item is one setting.
type Item struct {
	ID      string `json:"id"`      // gamemode | hags | mouse | dvr | windowed
	State   string `json:"state"`   // ok | fix | na (not on this PC)
	Admin   bool   `json:"admin"`   // changing it needs administrator rights
	Restart bool   `json:"restart"` // a change counts after a restart
	Changed bool   `json:"changed"` // this program changed it (it can be put back)
}

// IDs in the order they are shown.
var IDs = []string{"gamemode", "hags", "dvr", "mouse", "windowed"}

// saved is a setting's value before this program changed it.
type saved struct {
	Existed bool   `json:"existed"`
	Num     uint32 `json:"num,omitempty"`
	Text    string `json:"text,omitempty"`
	Mouse   [3]int `json:"mouse,omitempty"`
}

var (
	mu         sync.Mutex
	backupPath string
)

// SetBackup names the file where old values are kept.
func SetBackup(path string) { mu.Lock(); backupPath = path; mu.Unlock() }

func loadBackup() map[string]saved {
	m := map[string]saved{}
	if backupPath == "" {
		return m
	}
	if b, err := os.ReadFile(backupPath); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func saveBackup(m map[string]saved) error {
	if backupPath == "" {
		return nil
	}
	b, _ := json.MarshalIndent(m, "", " ")
	_ = os.MkdirAll(filepath.Dir(backupPath), 0o755)
	return os.WriteFile(backupPath, b, 0o644)
}

// swapEffect is the "optimisations for windowed games" switch inside
// DirectXUserGlobalSettings ("Key=Value;" pairs; other keys are kept).
const swapEffect = "SwapEffectUpgradeEnable"

func swapEffectOn(s string) bool {
	for _, p := range strings.Split(s, ";") {
		k, v, _ := strings.Cut(strings.TrimSpace(p), "=")
		if strings.EqualFold(k, swapEffect) {
			return v == "1"
		}
	}
	return false
}

func withSwapEffect(s string, on bool) string {
	v := "0"
	if on {
		v = "1"
	}
	var out []string
	found := false
	for _, p := range strings.Split(s, ";") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if k, _, _ := strings.Cut(p, "="); strings.EqualFold(k, swapEffect) {
			p, found = swapEffect+"="+v, true
		}
		out = append(out, p)
	}
	if !found {
		out = append(out, swapEffect+"="+v)
	}
	return strings.Join(out, ";") + ";"
}
