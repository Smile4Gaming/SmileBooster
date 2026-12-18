//go:build windows

package ui

import (
	"strings"
	"testing"

	"gamebooster/internal/booster"
)

func TestNewGames(t *testing.T) {
	found := []booster.FoundGame{{Name: "DayZ", Exe: "dayz_x64.exe"}, {Name: "Tarkov", Exe: "escapefromtarkov.exe"}, {Name: "R6", Exe: "rainbowsix.exe"}, {Name: "R6 again", Exe: "rainbowsix.exe"}}
	got := newGames(found, []string{"dayz_x64.exe"}, []string{"escapefromtarkov.exe"})
	if len(got) != 1 || got[0].Exe != "rainbowsix.exe" {
		t.Fatalf("new games: %+v", got)
	}
	if m := gamesMessage(got); !strings.Contains(m, "R6") {
		t.Fatalf("message: %q", m)
	}
}
