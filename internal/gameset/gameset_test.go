package gameset

import (
	"path/filepath"
	"testing"
)

func TestSwapEffect(t *testing.T) {
	cases := []struct {
		in  string
		on  bool
		out string
	}{
		{"", false, "SwapEffectUpgradeEnable=1;"},
		{"VRROptimizeEnable=0;", false, "VRROptimizeEnable=0;SwapEffectUpgradeEnable=1;"},
		{"SwapEffectUpgradeEnable=0;VRROptimizeEnable=1;", false, "SwapEffectUpgradeEnable=1;VRROptimizeEnable=1;"},
		{"swapeffectupgradeenable=1;", true, "SwapEffectUpgradeEnable=1;"},
	}
	for _, c := range cases {
		if got := swapEffectOn(c.in); got != c.on {
			t.Errorf("%q on: %v", c.in, got)
		}
		if got := withSwapEffect(c.in, true); got != c.out {
			t.Errorf("%q -> %q, want %q", c.in, got, c.out)
		}
	}
}

func TestBackupFile(t *testing.T) {
	SetBackup(filepath.Join(t.TempDir(), "sub", "gameset.json"))
	m := loadBackup()
	m["dvr"] = saved{Existed: true, Num: 1}
	m["mouse"] = saved{Existed: true, Mouse: [3]int{6, 10, 1}}
	if err := saveBackup(m); err != nil {
		t.Fatal(err)
	}
	got := loadBackup()
	if got["dvr"].Num != 1 || got["mouse"].Mouse != [3]int{6, 10, 1} {
		t.Fatalf("%+v", got)
	}
}
