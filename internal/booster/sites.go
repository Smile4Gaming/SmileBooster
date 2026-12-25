package booster

import (
	"net/http"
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

// siteNames: games whose name in their store does not say which one they are.
// "Call of Duty" on Steam holds every part; the newest is the one played.
var siteNames = map[string]string{"1938090": "Call of Duty: Modern Warfare 4"}

// SiteName is the name to look a game up by: the user's own word, or the store's.
func SiteName(g FoundGame, own string) string {
	if own = SearchName(own); own != "" {
		return own
	}
	if n := siteNames[SteamID(g.Launch)]; n != "" {
		return n
	}
	return SearchName(g.Name)
}

var plainLetter = strings.NewReplacer("é", "e", "è", "e", "ê", "e", "ë", "e", "á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "å", "a", "ā", "a",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ō", "o", "ø", "o", "ú", "u", "ù", "u", "û", "u", "ü", "u", "ū", "u",
	"ñ", "n", "ç", "c", "ß", "ss", "æ", "ae", "œ", "oe", "'", "", "’", "", "‘", "", "`", "")

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// CriticsPage is a game's own page on Metacritic, which is named after the
// game: small letters with a dash between the words ("" = the name has no
// letters it can use).
func CriticsPage(name string) string {
	s := strings.Trim(notSlug.ReplaceAllString(plainLetter.Replace(strings.ToLower(SearchName(name))), "-"), "-")
	if s == "" {
		return ""
	}
	return "https://www.metacritic.com/game/" + s + "/"
}

// CriticsPages are the places to try for a game's critics, best first: the
// scores of its PC version (the page itself opens on whichever console has the
// most reviews), then the page.
func CriticsPages(name string) []string {
	p := CriticsPage(name)
	if p == "" {
		return nil
	}
	return []string{p + "critic-reviews/?platform=pc", p}
}

// PageMissing asks a site whether a page is not there. Only a clear answer
// counts: no answer, or a refusal, says nothing about the page.
func PageMissing(c *http.Client, page string) bool {
	req, err := http.NewRequest(http.MethodGet, page, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "SmileBooster")
	r, err := c.Do(req)
	if err != nil {
		return false
	}
	r.Body.Close()
	if r.StatusCode == http.StatusNotFound || r.StatusCode == http.StatusGone {
		return true
	}
	return r.StatusCode == http.StatusOK && !strings.Contains(r.Request.URL.Path, "/game/") // sent on to another kind of page
}

// SiteFor is the address of a game on a site: its own page on Steam, or the
// site's search for this name.
func SiteFor(g FoundGame, site, name string) string {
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
