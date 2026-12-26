package studio

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestSuggest(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("ds") != "yt" || q.Get("client") != "firefox" {
			t.Errorf("asked %v", q)
		}
		switch q.Get("q") {
		case "تاركوف":
			if q.Get("hl") != "ar" {
				t.Errorf("language %v", q)
			}
			fmt.Fprint(w, `["تاركوف",["تاركوف  شرح","تاركوف","<b>x</b>"],[],{"a":1}]`)
		case "bad":
			http.Error(w, "no", 500)
		default:
			fmt.Fprint(w, `["x"]`)
		}
	}))
	defer s.Close()
	got := Suggest(context.Background(), s.URL, []string{"تاركوف", "bad", "", "odd"})
	if len(got) != 4 || len(got[0]) != 2 || got[0][0] != "تاركوف شرح" || got[1] != nil || got[2] != nil || got[3] != nil {
		t.Fatalf("%q", got)
	}
}

// the real thing, where the internet may be used
func TestSuggestReal(t *testing.T) {
	if os.Getenv("SB_NET") == "" {
		t.Skip("needs the internet")
	}
	got := Suggest(context.Background(), suggestURL, []string{"minecraft", "ماين كرافت"})
	t.Logf("%q", got)
	if len(got[0]) == 0 || len(got[1]) == 0 {
		t.Fatal("nothing came")
	}
	g, err := SteamTop(context.Background(), steamTopURL)
	t.Logf("%v %q", err, g)
	for _, geo := range []string{"KW", "SA", "AE", "QA", "BH", "OM", "EG", "IQ", "US"} {
		l, err := Trends(context.Background(), trendsURL, geo)
		t.Logf("%s short: %v %d", geo, err, len(l))
		l, err = TrendsAll(context.Background(), trendsAllURL, geo)
		kinds := map[int]int{}
		for _, x := range l {
			for _, c := range x.Cats {
				kinds[c]++
			}
		}
		t.Logf("%s all: %v %d %v", geo, err, len(l), kinds)
		if geo == "KW" || geo == "SA" {
			t.Logf("%+v", l[:min(len(l), 60)])
		}
	}
}

func TestParseTrendsAll(t *testing.T) {
	l, err := ParseTrendsAll([]byte(")]}'\n\n123\n" + `[["wrb.fr","i0OFE","[null,[[\"small one\",null,\"KW\",[1],null,null,200,null,50,[\"small one\",\"alike\"],[6,4],[],\"x\"],[\"كأس  الخليج\",null,\"KW\",[1],[2],null,5000,null,900,[],[17]],[\"short\"]]]",null,null,null,"generic"]]` + "\n25\n[[\"e\",4]]\n"))
	if err != nil || len(l) != 2 || l[0].Q != "كأس الخليج" || l[0].Cats[0] != 17 || l[1].News != "alike" || len(l[1].Cats) != 2 {
		t.Fatalf("%+v %v", l, err)
	}
	if _, err := ParseTrendsAll([]byte("<html>")); err == nil {
		t.Fatal("a page taken as a list")
	}
	g := ParseSteamTop([]byte(`{"top_sellers":{"items":[{"name":"Some Game™"},{"name":"Steam Deck"},{"name":"Some Game"}]},"new_releases":{"items":[{"name":"Other"}]},"0":{"x":1}}`))
	if len(g) != 2 || g[0] != "Some Game" {
		t.Fatalf("%q", g)
	}
}

func TestParseTrends(t *testing.T) {
	l, err := ParseTrends([]byte(`<?xml version="1.0" encoding="UTF-8"?><rss xmlns:ht="https://trends.google.com/trending/rss" version="2.0"><channel><title>x</title>
<item><title>كأس  الخليج</title><ht:approx_traffic>2000+</ht:approx_traffic><ht:news_item><ht:news_item_title>خبر &amp; خبر</ht:news_item_title></ht:news_item></item><item><title></title></item></channel></rss>`))
	if err != nil || len(l) != 1 || l[0].Q != "كأس الخليج" || l[0].News != "خبر & خبر" {
		t.Fatalf("%+v %v", l, err)
	}
	if _, err := Trends(context.Background(), "http://127.0.0.1:1", "K&x"); err == nil {
		t.Fatal("odd country taken")
	}
}
