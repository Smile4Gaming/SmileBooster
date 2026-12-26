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
	"sort"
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
	Cats []int  `json:"c"` // Google's own kinds: 6 games, 17 sports, 4 entertainment... (empty = not known)
	n    float64
}

// ParseTrends reads the feed.
func ParseTrends(b []byte) ([]Trend, error) {
	var v struct {
		Items []struct {
			Title string `xml:"title"`
			News  []struct {
				Title string `xml:"news_item_title"`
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
		out = append(out, t)
	}
	return out, nil
}

// The list behind Google's "Trending now" page: all of the last day's searches,
// each with its kinds. When it doesn't answer, the short feed above does.
const trendsAllURL = "https://trends.google.com/_/TrendsUi/data/batchexecute"

// ParseTrendsAll reads the page's answer: a line that holds a list, inside it
// text that is a list again. Each search is [words, _, country, start, end, _,
// how many, _, growth, [alike searches], [kinds], ...].
func ParseTrendsAll(b []byte) ([]Trend, error) {
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "[") {
			continue
		}
		var v [][]any
		if json.Unmarshal([]byte(line), &v) != nil || len(v) == 0 || len(v[0]) < 3 {
			continue
		}
		in, ok := v[0][2].(string)
		if !ok {
			continue
		}
		var w []json.RawMessage
		var items [][]any
		if json.Unmarshal([]byte(in), &w) != nil || len(w) < 2 || json.Unmarshal(w[1], &items) != nil {
			continue
		}
		var out []Trend
		for _, it := range items {
			if len(it) < 11 {
				continue
			}
			q, _ := it[0].(string)
			t := Trend{Q: strings.Join(strings.Fields(q), " ")}
			if t.Q == "" || len([]rune(t.Q)) > 60 {
				continue
			}
			t.n, _ = it[6].(float64)
			like, _ := it[9].([]any)
			var also []string
			for _, x := range like {
				if s, ok := x.(string); ok && s != q && len(also) < 3 {
					also = append(also, s)
				}
			}
			t.News = strings.Join(also, "، ")
			kinds, _ := it[10].([]any)
			for _, x := range kinds {
				if n, ok := x.(float64); ok {
					t.Cats = append(t.Cats, int(n))
				}
			}
			out = append(out, t)
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].n > out[j].n })
		return out[:min(len(out), 300)], nil
	}
	return nil, errors.New("not a list of trends")
}

// TrendsAll asks for a country's whole list.
func TrendsAll(ctx context.Context, base, geo string) ([]Trend, error) {
	if !country.MatchString(geo) {
		return nil, errors.New("not a country: " + geo)
	}
	body := url.Values{"f.req": {`[[["i0OFE","[null,null,\"` + geo + `\",0,\"ar\",24,1]"]]]`}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	b, err := fetch(req, 8<<20)
	if err != nil {
		return nil, err
	}
	return ParseTrendsAll(b)
}

// The games that sell most on Steam now: Steam's own free list, no key.
const steamTopURL = "https://store.steampowered.com/api/featuredcategories/?cc=us&l=english"

// ParseSteamTop reads their names.
func ParseSteamTop(b []byte) []string {
	type list struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	var v struct {
		Top list `json:"top_sellers"`
		New list `json:"new_releases"`
	}
	_ = json.Unmarshal(b, &v)
	var out []string
	seen := map[string]bool{}
	for _, it := range append(v.Top.Items, v.New.Items...) {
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
