package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gamebooster/internal/config"
)

const sample = `{"tag_name":"v2.7.1","html_url":"https://github.com/Smile4Gaming/SmileBooster/releases/tag/v2.7.1","draft":false,"prerelease":false,
"body":"## Download\n\nSHA-256 of SmileBoosterSetup.exe: ` + "`CEDA4719c0349ca95a22ae91dd7b346cd3eca7c80c59ab003d50a71e438446bb`" + `\n",
"assets":[{"name":"SmileBoosterSetup.exe","size":66063872,"browser_download_url":"https://github.com/Smile4Gaming/SmileBooster/releases/download/v2.7.1/SmileBoosterSetup.exe"}]}`

func TestParseRelease(t *testing.T) {
	r, err := parseRelease([]byte(sample))
	if err != nil || r.Version != "2.7.1" || r.Size != 66063872 || r.SHA256 != "ceda4719c0349ca95a22ae91dd7b346cd3eca7c80c59ab003d50a71e438446bb" || !r.Installable() {
		t.Fatalf("parse: %+v %v", r, err)
	}
	if _, err := parseRelease([]byte(`{"tag_name":"build-files","prerelease":true}`)); err == nil {
		t.Error("a pre-release or odd tag is not an update")
	}
	r.URL = "https://evil.example/SmileBoosterSetup.exe"
	if r.Installable() {
		t.Error("only GitHub downloads of this project may be installed")
	}
	r2, _ := parseRelease([]byte(`{"tag_name":"v2.8.0","assets":[{"name":"SmileBoosterSetup.exe","size":5,"browser_download_url":"https://github.com/Smile4Gaming/SmileBooster/releases/download/v2.8.0/SmileBoosterSetup.exe"}]}`))
	if r2.Installable() {
		t.Error("no published checksum: must not install")
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"2.7.1", "2.7.0", true}, {"2.7.10", "2.7.9", true}, {"2.7.0", "2.7.0", false}, {"2.7", "2.7.0", false}, {"2.6.9", "2.7.0", false}, {"3.0", "2.9.9", true}, {"x", "2.7.0", false}} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%s,%s)=%v", c.a, c.b, got)
		}
	}
}

func TestDownloadChecksSum(t *testing.T) {
	body := []byte("installer bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(body) }))
	defer srv.Close()
	sum := sha256.Sum256(body)
	r := Release{Version: "9.9.9", URL: srv.URL, Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])}
	dir := t.TempDir()
	if _, err := Download(context.Background(), r, dir, "2.7.1", nil); err == nil {
		t.Fatal("a URL outside GitHub must be refused")
	}
	var pcts []int
	p, err := download(context.Background(), srv.URL, r, dir, "2.7.1", func(n int) { pcts = append(pcts, n) })
	if b, _ := os.ReadFile(p); err != nil || string(b) != string(body) || len(pcts) == 0 || pcts[len(pcts)-1] != 100 {
		t.Fatalf("good download: %v %q %v", err, b, pcts)
	}
	r.SHA256 = strings.Repeat("0", 64)
	if _, err := download(context.Background(), srv.URL, r, dir, "2.7.1", nil); err == nil {
		t.Fatal("a wrong checksum must fail")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(left) != 0 {
		t.Errorf("damaged download left behind: %v", left)
	}
	Cleanup(dir)
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 0 {
		t.Errorf("cleanup: %v", left)
	}
}

func TestChangelog(t *testing.T) {
	list := Changelog()
	if len(list) < 5 || list[0].Version != config.Version || len(list[0].Items) == 0 {
		t.Fatalf("built-in changelog: %+v", list)
	}
	for _, e := range list {
		for _, it := range e.Items {
			if it.AR == "" || it.EN == "" {
				t.Errorf("%s: every line needs Arabic and English: %+v", e.Version, it)
			}
		}
	}
	got := Between(list, "2.7.0", "2.8.0")
	if len(got) != 3 || got[0].Version != "2.8.0" || got[2].Version != "2.7.1" {
		t.Errorf("between: %+v", got)
	}
}
