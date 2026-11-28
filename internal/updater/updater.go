// Package updater checks installed programs for updates and applies them
// silently, using the Windows Package Manager (winget) by Microsoft. winget's
// catalog downloads come from each publisher's official source or the Microsoft
// Store — not third-party mirrors — and every installer is hash-verified, which
// is exactly the "official source only" guarantee we want. Only programs winget
// knows about are covered.
package updater

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Upd is one program that has an update available.
type Upd struct {
	Name      string `json:"name"`
	ID        string `json:"id"`
	Current   string `json:"current"`
	Available string `json:"available"`
	Source    string `json:"source"`
}

var reCols = regexp.MustCompile(`\s{2,}`)

// parseUpgradeList reads the table that `winget upgrade` prints. It is written
// to be independent of the console language (Arabic, English, …): it skips
// everything up to the dashed separator line, then reads each row from the
// right (Source, Available, Version, Id) so a program name with spaces stays in
// one piece. This is unit-tested against captured output.
func parseUpgradeList(text string) []Upd {
	text = strings.ReplaceAll(text, "\r", "")
	var out []Upd
	started := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " ")
		if !started {
			if isDashes(strings.TrimSpace(line)) {
				started = true
			}
			continue
		}
		t := strings.TrimSpace(line)
		if t == "" {
			break // end of the table
		}
		parts := splitCols(t)
		if len(parts) < 5 {
			break // the trailing "N upgrades available" summary or a second section
		}
		n := len(parts)
		src := parts[n-1]
		avail := parts[n-2]
		ver := parts[n-3]
		id := parts[n-4]
		name := strings.Join(parts[:n-4], " ")
		if !hasDigit(ver) || !hasDigit(avail) {
			continue // header or stray line
		}
		out = append(out, Upd{Name: name, ID: id, Current: ver, Available: avail, Source: src})
	}
	return out
}

func splitCols(s string) []string {
	raw := reCols.Split(s, -1)
	out := raw[:0]
	for _, p := range raw {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func isDashes(s string) bool {
	if len(s) < 8 {
		return false
	}
	for _, r := range s {
		if r != '-' && r != '─' && r != '―' && r != '_' {
			return false
		}
	}
	return true
}

func hasDigit(s string) bool {
	for _, r := range s {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// decodeConsole turns raw command output into a string, handling the UTF-16
// that winget emits when its output is redirected on some Windows versions.
func decodeConsole(b []byte) string {
	switch {
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return decodeUTF16(b[2:], false)
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		return decodeUTF16(b[2:], true)
	case looksUTF16LE(b):
		return decodeUTF16(b, false)
	}
	return string(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
}

func looksUTF16LE(b []byte) bool {
	if len(b) < 16 {
		return false
	}
	n := len(b)
	if n > 512 {
		n = 512
	}
	zeros := 0
	for i := 1; i < n; i += 2 { // high byte of each LE pair is usually 0 for ASCII text
		if b[i] == 0 {
			zeros++
		}
	}
	return zeros*2 >= (n / 2) // most high bytes are zero
}

func decodeUTF16(b []byte, bigEndian bool) string {
	if len(b)%2 != 0 {
		b = b[:len(b)-1]
	}
	u := make([]uint16, len(b)/2)
	for i := 0; i < len(u); i++ {
		if bigEndian {
			u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
		} else {
			u[i] = uint16(b[2*i+1])<<8 | uint16(b[2*i])
		}
	}
	return string(utf16.Decode(u))
}
