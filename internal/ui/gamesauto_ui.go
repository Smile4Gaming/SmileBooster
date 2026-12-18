//go:build windows

package ui

import (
	"fmt"
	"strings"
	"time"

	"gamebooster/internal/booster"
	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
)

// Games installed later are added to "My games" by themselves: the PC is
// looked over a while after the program starts and then every few hours.
// A game found once is remembered, so one the user took off the list (or
// left unticked in the first-run guide) isn't put back.

const gamesLookEvery = 3 * time.Hour

// markSeen remembers games as found.
func (a *App) markSeen(found []booster.FoundGame) {
	a.store.Update(func(s *config.Settings) {
		seen := map[string]bool{}
		for _, g := range s.GamesSeen {
			seen[g] = true
		}
		for _, g := range found {
			if g.Exe != "" && !g.NoAuto && !seen[g.Exe] {
				seen[g.Exe] = true
				s.GamesSeen = append(s.GamesSeen, g.Exe)
			}
		}
	})
}

// newGames are the found games that are neither on the list nor seen before.
func newGames(found []booster.FoundGame, games, seen []string) []booster.FoundGame {
	skip := map[string]bool{}
	for _, g := range games {
		skip[g] = true
	}
	for _, g := range seen {
		skip[g] = true
	}
	var out []booster.FoundGame
	for _, g := range found {
		if g.Exe != "" && !g.NoAuto && !skip[g.Exe] {
			skip[g.Exe] = true
			out = append(out, g)
		}
	}
	return out
}

// gamesMessage says which games were added.
func gamesMessage(added []booster.FoundGame) string {
	names := make([]string, 0, len(added))
	for _, g := range added {
		names = append(names, g.Name)
	}
	if len(names) == 1 {
		return fmt.Sprintf(i18n.T("لقينا لعبة جديدة بجهازك وانضافت لـ«ألعابي»: %s"), names[0])
	}
	if len(names) > 6 {
		names = append(names[:6], "…")
	}
	return fmt.Sprintf(i18n.T("لقينا %d ألعاب جديدة بجهازك وانضافت لـ«ألعابي»: %s"), len(added), strings.Join(names, "، "))
}

// addFound adds the new games of a look-over to "My games" (when that is on,
// and the first-run guide is done: it asks about the games itself).
func (a *App) addFound(found []booster.FoundGame) {
	a.dropWrongGames()
	s := a.store.Get()
	if !s.AutoAddGames || s.Setup == 0 {
		return
	}
	added := newGames(found, s.Games, s.GamesSeen)
	a.markSeen(found)
	if len(added) == 0 {
		return
	}
	for _, g := range added {
		a.store.SetName("games", g.Exe, true)
		config.Logf(i18n.T("تمت إضافة اللعبة تلقائياً: %s (%s)"), g.Name, g.Exe)
	}
	msg := gamesMessage(added)
	a.addNote(msg, "ok")
	a.emit("settings", a.store.Get())
	a.emit("toast", map[string]string{"text": msg, "kind": "ok"})
	if !a.visible.Load() {
		a.wv.Dispatch(func() { a.tray.Notify(i18n.T("ألعاب جديدة 🎮"), msg) })
	}
}

// dropWrongGames takes off "My games" the files an older look-over added by
// mistake (helpers such as node.exe or a crash handler, which aren't games).
// Only files the look-over added itself: the user's own picks stay.
func (a *App) dropWrongGames() {
	s := a.store.Get()
	seen := map[string]bool{}
	for _, g := range s.GamesSeen {
		seen[g] = true
	}
	var wrong []string
	for _, g := range s.Games {
		if seen[g] && !booster.LooksLikeGameExe(g) {
			wrong = append(wrong, g)
		}
	}
	for _, g := range wrong {
		a.store.SetName("games", g, false)
		config.Logf(i18n.T("شلنا من «ألعابي» ملف مو لعبة انضاف بالغلط: %s"), g)
	}
	if len(wrong) > 0 {
		a.emit("settings", a.store.Get())
	}
}

// watchGames looks the PC over while the program is open, keeping the game
// library fresh and adding new games (never while a game is being played).
func (a *App) watchGames() {
	a.libLoad()
	time.Sleep(90 * time.Second)
	for !a.quitting.Load() {
		if !a.currentState().Active {
			a.libRefresh()
		}
		time.Sleep(gamesLookEvery)
	}
}
