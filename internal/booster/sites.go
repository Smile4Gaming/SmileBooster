package booster

import (
	"net/url"
	"regexp"
	"strings"
)

var steamRun = regexp.MustCompile(`^steam://rungameid/(\d{1,10})$`)

// SteamID is a Steam game's number, from the link that starts it ("" = not a Steam game).
func SteamID(launch string) string {
	if m := steamRun.FindStringSubmatch(launch); m != nil {
		return m[1]
	}
	return ""
}

// SearchName is a game's name as other sites know it: without ™ and ®.
func SearchName(name string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("™", " ", "®", " ", "©", " ").Replace(name)), " ")
}

// SiteFor is the address of a game on a site: its own page on Steam, or the
// site's search for its name.
func SiteFor(g FoundGame, site string) string {
	name := SearchName(g.Name)
	switch site {
	case "steam":
		if id := SteamID(g.Launch); id != "" {
			return "https://store.steampowered.com/app/" + id + "/#app_reviews_hash"
		}
	case "metacritic":
		if name != "" {
			return "https://www.metacritic.com/search/" + url.PathEscape(name) + "/?category=13"
		}
	case "hltb":
		if name != "" {
			return "https://howlongtobeat.com/?q=" + url.QueryEscape(name)
		}
	}
	return ""
}
