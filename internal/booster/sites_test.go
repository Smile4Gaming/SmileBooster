package booster

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSiteFor(t *testing.T) {
	g := FoundGame{Name: "Call of Duty®", Launch: "steam://rungameid/1938090"}
	for site, want := range map[string]string{
		"steam":      "https://store.steampowered.com/app/1938090/#app_reviews_hash",
		"metacritic": "https://www.metacritic.com/search/Call%20of%20Duty/?category=13",
		"hltb":       "https://howlongtobeat.com/?q=Call+of+Duty",
		"else":       "",
	} {
		if got := SiteFor(g, site, SearchName(g.Name)); got != want {
			t.Errorf("%s: %s", site, got)
		}
	}
	if SiteFor(FoundGame{Name: "Escape from Tarkov"}, "steam", "Escape from Tarkov") != "" {
		t.Error("not a Steam game")
	}
}

func TestCriticsPage(t *testing.T) {
	for name, want := range map[string]string{
		"Tom Clancy's Rainbow Six Siege":   "tom-clancys-rainbow-six-siege",
		"NieR:Automata™":                   "nier-automata",
		"Call of Duty: Modern Warfare 4":   "call-of-duty-modern-warfare-4",
		"Crash Bandicoot™ N. Sane Trilogy": "crash-bandicoot-n-sane-trilogy",
		"Pokémon Café":                     "pokemon-cafe",
	} {
		if got := CriticsPage(name); got != "https://www.metacritic.com/game/"+want+"/" {
			t.Errorf("%s: %s", name, got)
		}
	}
	if p := CriticsPages("DayZ"); len(p) != 2 || p[0] != "https://www.metacritic.com/game/dayz/critic-reviews/?platform=pc" || p[1] != "https://www.metacritic.com/game/dayz/" {
		t.Error(p)
	}
	if CriticsPages("لعبة") != nil || CriticsPage("لعبة") != "" {
		t.Error("no letters it can use")
	}
}

func TestSiteName(t *testing.T) {
	cod := FoundGame{Name: "Call of Duty®", Launch: "steam://rungameid/1938090"}
	if n := SiteName(cod, ""); n != "Call of Duty: Modern Warfare 4" {
		t.Error(n)
	}
	if n := SiteName(cod, " Call of Duty: Black Ops 7 "); n != "Call of Duty: Black Ops 7" {
		t.Error(n)
	}
	if n := SiteName(FoundGame{Name: "UNO®"}, ""); n != "UNO" {
		t.Error(n)
	}
}

func TestPageMissing(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/game/there/", "/":
		case "/game/refused/":
			w.WriteHeader(http.StatusForbidden)
		case "/game/moved/":
			http.Redirect(w, r, "/", http.StatusFound)
		case "/game/slow/":
			time.Sleep(400 * time.Millisecond)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer s.Close()
	c := &http.Client{Timeout: 200 * time.Millisecond}
	for page, want := range map[string]bool{"there": false, "refused": false, "slow": false, "moved": true, "none": true} {
		if got := PageMissing(c, s.URL+"/game/"+page+"/"); got != want {
			t.Errorf("%s: %v", page, got)
		}
	}
}
