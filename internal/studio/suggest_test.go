package studio

import (
	"context"
	"encoding/json"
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
	l, err := TrendsNear(context.Background(), trendsURL, "KW")
	if err != nil || len(l) == 0 {
		t.Fatal(err)
	}
	for _, x := range l {
		b, _ := json.Marshal(x)
		t.Logf("TREND %s", b)
	}
	for _, l := range Suggest(context.Background(), suggestURL, []string{"مسلسل", "وصفات", "سيارات", "ذكاء اصطناعي", "مكياج", "قطط", "وظائف", "عروض"}) {
		t.Logf("%q", l)
	}
}

func TestParseSteamTop(t *testing.T) {
	g := ParseSteamTop([]byte(`{"desc":"","items":[{"name":"Some Game™","logo":"x"},{"name":"Steam Deck"},{"name":"Some Game"},{"name":"Other"}]}`))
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
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g := r.URL.Query().Get("geo")
		if g == "QA" {
			http.Error(w, "no", 500)
			return
		}
		fmt.Fprintf(w, `<rss><channel><item><title>both</title></item><item><title>only %s</title></item></channel></rss>`, g)
	}))
	defer srv.Close()
	near, err := TrendsNear(context.Background(), srv.URL, "SA")
	if err != nil || len(near) != 8 || near[0].Q != "both" || near[1].Q != "only SA" || near[1].Geo != "SA" || near[2].Geo != "KW" {
		t.Fatalf("%+v %v", near, err)
	}
	if _, err := Trends(context.Background(), "http://127.0.0.1:1", "K&x"); err == nil {
		t.Fatal("odd country taken")
	}
}
