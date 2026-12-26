package studio

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// What people search for on YouTube, from its own search box: free, no key and
// no account. Only the words asked about are sent.
const suggestURL = "https://suggestqueries.google.com/complete/search"

// ParseSuggest reads the answer: ["the words", ["first", "second", ...]].
func ParseSuggest(b []byte) ([]string, error) {
	var v []json.RawMessage
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	var list []string
	if len(v) < 2 {
		return nil, errors.New("not a list of searches")
	}
	if err := json.Unmarshal(v[1], &list); err != nil {
		return nil, err
	}
	out := []string{}
	for _, s := range list {
		if s = strings.Join(strings.Fields(s), " "); s != "" && len([]rune(s)) <= 80 && !strings.ContainsAny(s, "<>") {
			out = append(out, s)
		}
	}
	return out, nil
}

// Suggest asks about each of these words at once; one that fails is empty.
func Suggest(ctx context.Context, base string, qs []string) [][]string {
	if len(qs) > 8 {
		qs = qs[:8]
	}
	out := make([][]string, len(qs))
	var wg sync.WaitGroup
	for i, q := range qs {
		if q = strings.TrimSpace(q); q == "" || len([]rune(q)) > 80 {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			lang := "en"
			for _, r := range q {
				if r >= 0x600 && r <= 0x6ff {
					lang = "ar"
				}
			}
			u := base + "?" + url.Values{"client": {"firefox"}, "ds": {"yt"}, "hl": {lang}, "ie": {"utf-8"}, "oe": {"utf-8"}, "q": {q}}.Encode()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			if err != nil {
				return
			}
			c := http.Client{Timeout: 6 * time.Second}
			resp, err := c.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			b, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			if err == nil && resp.StatusCode == http.StatusOK {
				out[i], _ = ParseSuggest(b)
			}
		}()
	}
	wg.Wait()
	return out
}

// What people in a country search for on Google today: Google's own free feed.
const trendsURL = "https://trends.google.com/trending/rss"

var country = regexp.MustCompile(`^[A-Z]{2}$`)

// Trend is one of them, with the news that explains it.
type Trend struct {
	Q    string `json:"q"`
	News string `json:"news"`
	All  string `json:"a"` // all its news and who wrote them: what kind of search it is shows there
	Geo  string `json:"g"`
}

// ParseTrends reads the feed.
func ParseTrends(b []byte) ([]Trend, error) {
	var v struct {
		Items []struct {
			Title string `xml:"title"`
			News  []struct {
				Title string `xml:"news_item_title"`
				From  string `xml:"news_item_source"`
			} `xml:"news_item"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	var out []Trend
	for _, it := range v.Items {
		t := Trend{Q: strings.Join(strings.Fields(it.Title), " ")}
		if t.Q == "" || len([]rune(t.Q)) > 60 {
			continue
		}
		if len(it.News) > 0 {
			t.News = strings.Join(strings.Fields(it.News[0].Title), " ")
		}
		for _, n := range it.News {
			t.All += n.Title + " | " + n.From + " | "
		}
		out = append(out, t)
	}
	return out, nil
}

// trendsNear are the countries whose lists fill a kind the chosen one has little of.
var trendsNear = []string{"KW", "SA", "AE", "QA", "BH", "OM", "EG", "IQ"}

// TrendsNear asks for the country's list and its neighbours' at once: its own
// comes first, and a search that is in two lists comes once.
func TrendsNear(ctx context.Context, base, geo string) ([]Trend, error) {
	geos := []string{geo}
	for _, g := range trendsNear {
		if g != geo {
			geos = append(geos, g)
		}
	}
	lists, errs := make([][]Trend, len(geos)), make([]error, len(geos))
	var wg sync.WaitGroup
	for i, g := range geos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lists[i], errs[i] = Trends(ctx, base, g)
		}()
	}
	wg.Wait()
	var out []Trend
	seen := map[string]bool{}
	for i, l := range lists {
		for _, t := range l {
			if k := strings.ToLower(t.Q); !seen[k] {
				seen[k] = true
				t.Geo = geos[i]
				out = append(out, t)
			}
		}
	}
	return out, errs[0]
}

// The games that sell most on Steam now: Steam's own free list, no key.
const steamTopURL = "https://store.steampowered.com/search/results/?json=1&filter=topsellers&category1=998&count=50&cc=us&l=english"

// ParseSteamTop reads their names.
func ParseSteamTop(b []byte) []string {
	var v struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	_ = json.Unmarshal(b, &v)
	var out []string
	seen := map[string]bool{}
	for _, it := range v.Items {
		n := strings.Join(strings.Fields(strings.NewReplacer("™", "", "®", "").Replace(it.Name)), " ")
		if n == "" || seen[n] || len([]rune(n)) > 45 || strings.HasPrefix(n, "Steam ") || strings.HasPrefix(n, "Valve ") {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// SteamTop asks for them.
func SteamTop(ctx context.Context, u string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	b, err := fetch(req, 4<<20)
	if err != nil {
		return nil, err
	}
	return ParseSteamTop(b), nil
}

func fetch(req *http.Request, most int64) ([]byte, error) {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", req.URL.Host, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, most))
}

// Trends asks for a country's short list.
func Trends(ctx context.Context, base, geo string) ([]Trend, error) {
	if !country.MatchString(geo) {
		return nil, errors.New("not a country: " + geo)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"?geo="+geo, nil)
	if err != nil {
		return nil, err
	}
	b, err := fetch(req, 2<<20)
	if err != nil {
		return nil, err
	}
	return ParseTrends(b)
}
