// Package twitchtest gets TwitchTest (R1CH's free, open-source bandwidth
// tester for Twitch's servers) from its official page, keeps it up to date
// and starts it.
package twitchtest

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Page is TwitchTest's official page; the download link on it names the newest version.
const Page = "https://r1ch.net/projects/twitchtest"

var linkRx = regexp.MustCompile(`(?i)(?:https://r1ch\.net)?(/assets/twitchtest/twitchtest-(\d+(?:\.\d+)*)\.zip)`)

// ParseLatest finds the newest version and its zip on the official page.
func ParseLatest(html string) (version, url string, ok bool) {
	best := ""
	for _, m := range linkRx.FindAllStringSubmatch(html, -1) {
		if best == "" || Newer(m[2], best) {
			best, url = m[2], "https://r1ch.net"+m[1]
		}
	}
	return best, url, best != ""
}

// Newer reports whether version a is newer than b ("2.0" > "1.52").
func Newer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(pa), len(pb)); i++ {
		x, y := 0, 0
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// ErrBadZip means the download isn't TwitchTest.
var ErrBadZip = errors.New("the download has no TwitchTest program in it")

// Unpack writes the zip's files into dir (no folders from the zip, only file
// names, size-limited) and returns the program's path.
func Unpack(data []byte, dir string) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	exe := ""
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || f.UncompressedSize64 > 32<<20 {
			continue
		}
		name := filepath.Base(filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/")))
		if name == "" || name == "." || strings.HasPrefix(name, "..") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 32<<20))
		rc.Close()
		if err != nil {
			return "", err
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return "", err
		}
		if strings.EqualFold(filepath.Ext(name), ".exe") && (exe == "" || strings.Contains(strings.ToLower(name), "twitchtest")) {
			exe = p
		}
	}
	if exe == "" {
		return "", ErrBadZip
	}
	return exe, nil
}

// Installed finds the newest unpacked version under root (root\<version>\*.exe).
func Installed(root string) (version, exe string) {
	entries, _ := os.ReadDir(root)
	var vers []string
	for _, e := range entries {
		if e.IsDir() {
			vers = append(vers, e.Name())
		}
	}
	sort.Slice(vers, func(i, j int) bool { return Newer(vers[i], vers[j]) })
	for _, v := range vers {
		exes, _ := filepath.Glob(filepath.Join(root, v, "*.exe"))
		for _, x := range exes {
			if exe == "" || strings.Contains(strings.ToLower(filepath.Base(x)), "twitchtest") {
				exe = x
			}
		}
		if exe != "" {
			return v, exe
		}
	}
	return "", ""
}

// known has the SHA-256 of the TwitchTest.exe of each version that was looked
// at before a Smile Booster release.
var known = map[string]string{
	"2.0": "d31a74d847b73a74a5cc0dd3946c5887cf0d28ee128e5f4835e7c6a57842cd48",
}

// Check compares a TwitchTest.exe with the known one of its version. sure is
// false for a version newer than this Smile Booster knows.
func Check(version string, exe []byte) (match, sure bool) {
	want, ok := known[version]
	if !ok {
		return false, false
	}
	h := sha256.Sum256(exe)
	return hex.EncodeToString(h[:]) == want, true
}
