package studio

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"html"
	"regexp"
	"sort"
	"strings"
)

var handlerRx = regexp.MustCompile(`\son[a-z]+="([^"]*)"`)

// lockPage adds a rule (Content-Security-Policy) to the studio page: only the
// program's own script runs, with the button actions written in it, and the
// page talks to nothing but the program. Whatever a project or a file name
// brings into the page stays plain text.
func lockPage(page, js string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	nonce := hex.EncodeToString(b)
	seen := map[string]bool{}
	var hashes []string
	for _, src := range []string{page, js} {
		for _, m := range handlerRx.FindAllStringSubmatch(src, -1) {
			if strings.Contains(m[1], "${") {
				continue // made while running: not allowed (there are none, see the test)
			}
			h := sha256.Sum256([]byte(html.UnescapeString(m[1])))
			if v := "'sha256-" + base64.StdEncoding.EncodeToString(h[:]) + "'"; !seen[v] {
				seen[v] = true
				hashes = append(hashes, v)
			}
		}
	}
	sort.Strings(hashes)
	rule := "default-src 'none'; script-src 'nonce-" + nonce + "' 'unsafe-hashes' " + strings.Join(hashes, " ") +
		"; style-src 'self' 'unsafe-inline' data:; img-src 'self' data: blob:; media-src 'self' data: blob:; font-src 'self' data: blob:;" +
		" connect-src 'self' data: blob:; base-uri 'none'; form-action 'none'"
	page = strings.Replace(page, "<style>", `<meta http-equiv="Content-Security-Policy" content="`+rule+`">`+"\n<style>", 1)
	return strings.Replace(page, "<script>", `<script nonce="`+nonce+`">`, 1)
}
