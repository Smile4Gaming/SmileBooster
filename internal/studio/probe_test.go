package studio

import (
	"context"
	"io"
	"net/http"
	"os"
	"regexp"
	"testing"
	"time"
)

var hashInText = regexp.MustCompile(`#[\p{L}\p{N}_]{3,40}`)

// which hashtag places answer without an account (each asked once)
func TestSuggestRealPlaces(t *testing.T) {
	if os.Getenv("SB_NET") == "" {
		t.Skip("needs the internet")
	}
	for _, u := range []string{
		"https://best-hashtags.com/robots.txt",
		"https://best-hashtags.com/hashtag/callofduty/",
		"https://top-hashtags.com/robots.txt",
		"https://top-hashtags.com/hashtag/callofduty/",
		"https://trends24.in/robots.txt",
		"https://trends24.in/kuwait/",
		"https://mastodon.social/api/v2/search?q=callofduty&type=hashtags&limit=8",
		"https://public.api.bsky.app/xrpc/app.bsky.unspecced.getTrendingTopics?limit=8",
		"https://www.reddit.com/subreddits/search.json?q=call+of+duty&limit=5",
	} {
		ctx, stop := context.WithTimeout(context.Background(), 12*time.Second)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", "SmileBooster/3.1 (+https://github.com/Smile4Gaming/SmileBooster)")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Logf("PLACE %s ERR %v", u, err)
			stop()
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
		resp.Body.Close()
		stop()
		t.Logf("PLACE %s %d %s %d", u, resp.StatusCode, resp.Header.Get("Content-Type"), len(b))
		t.Logf("TAGS %q", hashInText.FindAllString(string(b), 40))
		t.Logf("HEAD %.500q", b)
	}
}
