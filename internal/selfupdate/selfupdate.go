// Package selfupdate checks this project's GitHub releases for a newer Smile
// Booster and downloads its installer. The installer is checked against the
// SHA-256 written in the release notes before it is run, so a broken or swapped
// download is never started.
package selfupdate

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// Repo is where releases are published.
	Repo = "Smile4Gaming/SmileBooster"
	// AssetName is the installer attached to every release.
	AssetName = "SmileBoosterSetup.exe"
	apiURL    = "https://api.github.com/repos/" + Repo + "/releases/latest"
)

// Release is the newest published version.
type Release struct {
	Version string `json:"version"` // 2.7.1
	Page    string `json:"page"`    // release page on GitHub
	URL     string `json:"-"`       // installer download
	Size    int64  `json:"size"`
	SHA256  string `json:"-"`
}

var (
	shaRx = regexp.MustCompile("(?i)SHA-?256[^`\\n]*" + regexp.QuoteMeta(AssetName) + "[^`\\n]*`([0-9a-f]{64})`")
	verRx = regexp.MustCompile(`^v?(\d+(?:\.\d+){0,3})$`)
)

// parseRelease reads GitHub's "latest release" answer.
func parseRelease(b []byte) (Release, error) {
	var raw struct {
		Tag    string `json:"tag_name"`
		Page   string `json:"html_url"`
		Body   string `json:"body"`
		Draft  bool   `json:"draft"`
		Pre    bool   `json:"prerelease"`
		Assets []struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return Release{}, err
	}
	m := verRx.FindStringSubmatch(strings.TrimSpace(raw.Tag))
	if m == nil || raw.Draft || raw.Pre {
		return Release{}, errors.New("no usable release")
	}
	r := Release{Version: m[1], Page: raw.Page}
	for _, a := range raw.Assets {
		if strings.EqualFold(a.Name, AssetName) {
			r.URL, r.Size = a.URL, a.Size
		}
	}
	if s := shaRx.FindStringSubmatch(raw.Body); s != nil {
		r.SHA256 = strings.ToLower(s[1])
	}
	return r, nil
}

// Installable says the release can be installed from inside the app: the
// installer is attached, comes from GitHub and its checksum is published.
func (r Release) Installable() bool {
	return r.SHA256 != "" && r.Size > 0 && strings.HasPrefix(r.URL, "https://github.com/"+Repo+"/releases/download/")
}

// Matches says b is exactly the installer this release describes.
func (r Release) Matches(b []byte) bool {
	h := sha256.Sum256(b)
	return r.SHA256 != "" && int64(len(b)) == r.Size && hex.EncodeToString(h[:]) == r.SHA256
}

func parts(v string) []int {
	var out []int
	for _, p := range strings.Split(strings.TrimPrefix(v, "v"), ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// Newer reports whether version a is newer than b ("2.7.10" > "2.7.9").
func Newer(a, b string) bool {
	pa, pb := parts(a), parts(b)
	if pa == nil || pb == nil {
		return false
	}
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

var client = &http.Client{Timeout: 20 * time.Second}

// Latest asks GitHub for the newest release.
func Latest(ctx context.Context, current string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "SmileBooster/"+current)
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return Release{}, err
	}
	return parseRelease(b)
}

// Download saves the installer into dir and checks its size and SHA-256. It
// returns the file path; a file that doesn't match is deleted.
func Download(ctx context.Context, r Release, dir, current string, progress func(pct int)) (string, error) {
	if !r.Installable() {
		return "", errors.New("release can't be installed from the app")
	}
	return download(ctx, r.URL, r, dir, current, progress)
}

func download(ctx context.Context, url string, r Release, dir, current string, progress func(pct int)) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "SmileBooster/"+current)
	resp, err := (&http.Client{Timeout: 15 * time.Minute}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: %s", resp.Status)
	}
	path := filepath.Join(dir, "SmileBoosterSetup-"+r.Version+".exe")
	f, err := os.Create(path + ".part")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	var got int64
	buf := make([]byte, 256<<10)
	last := -1
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(path + ".part")
				return "", werr
			}
			h.Write(buf[:n])
			got += int64(n)
			if got > r.Size {
				break
			}
			if pct := int(got * 100 / r.Size); pct != last && progress != nil {
				last = pct
				progress(pct)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(path + ".part")
			return "", rerr
		}
	}
	f.Close()
	if got != r.Size || hex.EncodeToString(h.Sum(nil)) != r.SHA256 {
		os.Remove(path + ".part")
		return "", errors.New("the download is damaged (size or checksum doesn't match)")
	}
	_ = os.Remove(path)
	if err := os.Rename(path+".part", path); err != nil {
		return "", err
	}
	return path, nil
}

// Cleanup removes old downloaded installers from dir.
func Cleanup(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, "SmileBoosterSetup-*.exe*"))
	for _, p := range old {
		_ = os.Remove(p)
	}
}

// ---------------------------------------------------------------- what's new

//go:embed changelog.json
var changelogJSON []byte

// ChangeItem is one line of what a version brought, in both languages.
type ChangeItem struct {
	AR string `json:"ar"`
	EN string `json:"en"`
}

// ChangeEntry is what one version brought.
type ChangeEntry struct {
	Version string       `json:"version"`
	LabelAR string       `json:"label_ar,omitempty"` // shown instead of the number, e.g. "2.4.0 وقبل"
	LabelEN string       `json:"label_en,omitempty"`
	Items   []ChangeItem `json:"items"`
}

func parseChangelog(b []byte) ([]ChangeEntry, error) {
	var out []ChangeEntry
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return Newer(out[i].Version, out[j].Version) })
	return out, nil
}

// Changelog is the history built into this copy of the program, newest first.
func Changelog() []ChangeEntry {
	out, _ := parseChangelog(changelogJSON)
	return out
}

// FetchChangelog reads the history of a published version from GitHub.
func FetchChangelog(ctx context.Context, version, current string) ([]ChangeEntry, error) {
	if verRx.FindStringSubmatch(version) == nil {
		return nil, errors.New("bad version")
	}
	url := "https://raw.githubusercontent.com/" + Repo + "/v" + version + "/internal/selfupdate/changelog.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "SmileBooster/"+current)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("changelog: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return parseChangelog(b)
}

// Between keeps the versions newer than from, up to and including to.
func Between(list []ChangeEntry, from, to string) []ChangeEntry {
	var out []ChangeEntry
	for _, e := range list {
		if Newer(e.Version, from) && !Newer(e.Version, to) {
			out = append(out, e)
		}
	}
	return out
}
