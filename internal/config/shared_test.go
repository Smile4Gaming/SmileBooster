package config

import (
	"path/filepath"
	"sync"
	"testing"
)

// the program and the studio save to the same file: neither loses the other's
func TestTwoProcesses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	a, b := Open(path, Defaults(false)), Open(path, Defaults(false))
	a.Update(func(s *Settings) { s.Games = []string{"x.exe"} })
	b.Update(func(s *Settings) { s.StudioFormats = `{"fav":["mp3"]}` })
	held := a.Get()
	a.Update(func(s *Settings) { s.AutoBoost = !s.AutoBoost })
	if g := a.Get(); g.StudioFormats == "" || len(g.Games) != 1 {
		t.Fatalf("lost: %q %v", g.StudioFormats, g.Games)
	}
	b.Update(func(s *Settings) { s.Games[0] = "y.exe" })
	if held.Games[0] != "x.exe" {
		t.Fatal("a copy handed out before changed")
	}
	b.Refresh()
	c := Open(path, Defaults(false))
	if g := c.Get(); g.Games[0] != "y.exe" || g.StudioFormats == "" || g.AutoBoost != a.Get().AutoBoost {
		t.Fatalf("%+v", g)
	}
	var wg sync.WaitGroup
	for i, st := range []*Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := 0; k < 40; k++ {
				st.Update(func(s *Settings) {
					if i == 0 {
						s.StudioPanels.Rail++
					} else {
						s.StudioPanels.Insp++
					}
				})
			}
		}()
	}
	wg.Wait()
	a.Refresh()
	if p := a.Get().StudioPanels; p.Rail != 40 || p.Insp != 40 {
		t.Fatalf("lost saves: %+v", p)
	}
}
