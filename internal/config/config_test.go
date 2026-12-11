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

func TestFirstRunAndMode(t *testing.T) {
	dir := t.TempDir()
	// a new user: the guide is shown, the window starts simple
	fresh := Open(filepath.Join(dir, "new.json"), Defaults(false)).Get()
	if fresh.Setup != 0 || fresh.UIMode != "simple" || fresh.NavClosed == nil {
		t.Fatalf("new user: %+v %q %v", fresh.Setup, fresh.UIMode, fresh.NavClosed)
	}
	// someone who used the program before: no guide, everything shown
	old := filepath.Join(dir, "old.json")
	_ = os.WriteFile(old, []byte(`{"lang":"ar","games":["tarkov.exe"]}`), 0o644)
	if s := Open(old, Defaults(false)).Get(); s.Setup != 1 || s.UIMode != "advanced" {
		t.Fatalf("old user: %d %q", s.Setup, s.UIMode)
	}
	// a choice made in the guide stays
	st := Open(filepath.Join(dir, "chosen.json"), Defaults(false))
	st.Update(func(s *Settings) { s.Setup, s.UIMode = 1, "simple" })
	if s := Open(filepath.Join(dir, "chosen.json"), Defaults(false)).Get(); s.Setup != 1 || s.UIMode != "simple" {
		t.Fatalf("kept: %d %q", s.Setup, s.UIMode)
	}
}
