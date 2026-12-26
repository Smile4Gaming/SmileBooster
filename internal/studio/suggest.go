package studio

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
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
