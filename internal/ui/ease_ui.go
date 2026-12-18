//go:build windows

package ui

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gamebooster/internal/booster"
)

// note is one line in the notifications centre.
type note struct {
	At   int64  `json:"at"` // milliseconds since 1970
	Text string `json:"text"`
	Kind string `json:"kind"` // "" | ok | warn | err
}

// notesState keeps this session's notifications (the page asks for them
// again after the language changes, which reloads it).
type notesState struct {
	mu   sync.Mutex
	list []note
	seen int64 // the newest one the user has looked at
}

const maxNotes = 60

// guideStep is where the first-run guide is: changing the language reloads
// the page, and the guide goes on from the next step.
var guideStep atomic.Int32

// addNote puts a line in the notifications centre.
func (a *App) addNote(text, kind string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	n := &a.notes
	n.mu.Lock()
	defer n.mu.Unlock()
	// the same message again within a few seconds is one line
	if k := len(n.list); k > 0 && n.list[k-1].Text == text && time.Now().UnixMilli()-n.list[k-1].At < 5000 {
		n.list[k-1].At = time.Now().UnixMilli()
		return
	}
	n.list = append(n.list, note{At: time.Now().UnixMilli(), Text: text, Kind: kind})
	if len(n.list) > maxNotes {
		n.list = append([]note(nil), n.list[len(n.list)-maxNotes:]...)
	}
}

func (a *App) bindEase(b func(string, any)) {
	b("gbNoteAdd", a.addNote)
	b("gbNotes", func() map[string]any {
		n := &a.notes
		n.mu.Lock()
		defer n.mu.Unlock()
		return map[string]any{"list": append([]note{}, n.list...), "seen": n.seen}
	})
	b("gbNotesSeen", func() {
		n := &a.notes
		n.mu.Lock()
		n.seen = time.Now().UnixMilli()
		n.mu.Unlock()
	})
	b("gbFindGames", func() {
		go func() {
			found := a.libScan()
			a.markSeen(found) // what the guide shows isn't added again by itself later
			list := make([]booster.FoundGame, 0, len(found))
			for _, g := range found { // the guide ticks exe names for game mode
				if g.Exe != "" && !g.NoAuto {
					list = append(list, g)
				}
			}
			a.emit("found_games", list)
		}()
	})
	b("gbGuideStep", func() int { return int(guideStep.Load()) })
	b("gbGuideSetStep", func(n int) { guideStep.Store(int32(n)) })
	b("gbNotesClear", func() {
		n := &a.notes
		n.mu.Lock()
		n.list, n.seen = nil, time.Now().UnixMilli()
		n.mu.Unlock()
	})
}
