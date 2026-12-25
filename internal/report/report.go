// Package report prepares the text a user sends when something goes wrong,
// with whatever tells who he is taken out.
package report

import (
	"regexp"
	"slices"
	"strings"
)

var (
	winPath = regexp.MustCompile(`(?i)\b[a-z]:[\\/](?:[^\\/:*?"<>|\r\n]+[\\/])*`)
	shared  = regexp.MustCompile(`\\\\[^\\\s]+\\[^\s"']*`)
	email   = regexp.MustCompile(`[\w.+-]+@[\w-]+(\.[\w-]+)+`)
	ipv4    = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	mac     = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`)
	link    = regexp.MustCompile(`(https?://[^\s/?#]+)[^\s]*`)
	secret  = regexp.MustCompile(`\b[A-Za-z0-9_-]{28,}\b`)
	media   = regexp.MustCompile(`(?i)[^\\/:*?"<>|\r\n]*\.(mp4|mov|mkv|png|jpe?g|webp|mp3|wav|m4a|sbproj|smile)\b`)
	lead    = regexp.MustCompile(`^\s*`)
)

// Scrub takes out folders (only file names stay), names of videos and
// pictures, addresses, keys, and the names of the user and of his PC.
func Scrub(s string, names ...string) string {
	s = shared.ReplaceAllString(s, "<network>")
	s = link.ReplaceAllString(s, "$1/…")
	s = winPath.ReplaceAllString(s, "…/")
	s = email.ReplaceAllString(s, "<email>")
	s = mac.ReplaceAllString(s, "<mac>")
	s = ipv4.ReplaceAllString(s, "<ip>")
	s = secret.ReplaceAllString(s, "<key>")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = media.ReplaceAllStringFunc(l, func(m string) string {
			return lead.FindString(m) + "<file>" + m[strings.LastIndex(m, "."):]
		})
	}
	s = strings.Join(lines, "\n")
	names = append([]string(nil), names...)
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) }) // "SALEM-PC" before "Salem"
	for _, n := range names {
		if len([]rune(n)) >= 3 {
			s = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(n)).ReplaceAllString(s, "<name>")
		}
	}
	return s
}

// Tail is the last n lines.
func Tail(s string, n int) string {
	l := strings.Split(strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}
