package booster

import "testing"

func TestSiteFor(t *testing.T) {
	g := FoundGame{Name: "Call of Duty®", Launch: "steam://rungameid/1938090"}
	for site, want := range map[string]string{
		"steam":      "https://store.steampowered.com/app/1938090/#app_reviews_hash",
		"metacritic": "https://www.metacritic.com/search/Call%20of%20Duty/?category=13",
		"hltb":       "https://howlongtobeat.com/?q=Call+of+Duty",
		"else":       "",
	} {
		if got := SiteFor(g, site); got != want {
			t.Errorf("%s: %s", site, got)
		}
	}
	if SiteFor(FoundGame{Name: "Escape from Tarkov"}, "steam") != "" {
		t.Error("not a Steam game")
	}
}
