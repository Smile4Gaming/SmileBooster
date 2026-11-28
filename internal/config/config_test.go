package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.json")
	st := Open(path, Defaults(false))
	if !st.Get().PowerPlanSwitch || st.Get().OverlayMode != "game" {
		t.Fatal("defaults")
	}
	st.SetName("suspend", " Chrome.EXE ", true)
	st.SetName("suspend", "discord.exe", true)
	st.SetName("suspend", "discord.exe", false)
	st.SetName("games", "Game.exe", true)
	st.Update(func(s *Settings) { s.OverlayScale = 9; s.OverlayLayer = "weird"; s.PollIntervalSec = 0 })
	again := Open(path, Defaults(true))
	s := again.Get()
	if len(s.SuspendList) != 1 || s.SuspendList[0] != "chrome.exe" || len(s.Games) != 1 || s.Games[0] != "game.exe" {
		t.Fatalf("lists %+v %+v", s.SuspendList, s.Games)
	}
	if s.OverlayScale != 1 || s.OverlayLayer != "top" || s.PollIntervalSec != 2 {
		t.Fatalf("normalize %+v", s)
	}
	// a broken file falls back to defaults instead of crashing
	_ = os.WriteFile(path, []byte("{not json"), 0o644)
	if Open(path, Defaults(true)).Get().PowerPlanSwitch {
		t.Fatal("broken file should give defaults")
	}
}
