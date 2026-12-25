package booster

import (
	"regexp"
	"strconv"
	"strings"
)

// The stores that keep play time in a file on this PC: Steam and GOG Galaxy.
// Only read, never changed.

// StoreTime is what a store knows of one game.
type StoreTime struct {
	Seconds int64
	Last    int64 // unix seconds (0 = not known)
}

var vdfToken = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|[{}]`)

// steamTimes reads the play time of every game from an account's
// localconfig.vdf, by the game's Steam number.
func steamTimes(vdf string) map[string]StoreTime {
	out := map[string]StoreTime{}
	var at []string
	key, have := "", false
	for _, m := range vdfToken.FindAllStringSubmatch(vdf, -1) {
		switch m[0] {
		case "{":
			at, have = append(at, strings.ToLower(key)), false
			continue
		case "}":
			if len(at) > 0 {
				at = at[:len(at)-1]
			}
			have = false
			continue
		}
		if !have {
			key, have = m[1], true
			continue
		}
		have = false
		n := len(at)
		if n < 2 || at[n-2] != "apps" {
			continue
		}
		v, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || v < 0 {
			continue
		}
		t := out[at[n-1]]
		switch strings.ToLower(key) {
		case "playtime":
			t.Seconds = v * 60
		case "lastplayed":
			t.Last = v
		default:
			continue
		}
		out[at[n-1]] = t
	}
	return out
}

var loginUser = regexp.MustCompile(`(?s)"(7656\d{13})"\s*\{(.*?)\}`)

// steamLastUser is the account that signed in last (its short number), from loginusers.vdf.
func steamLastUser(vdf string) string {
	for _, m := range loginUser.FindAllStringSubmatch(vdf, -1) {
		if regexp.MustCompile(`(?i)"mostrecent"\s+"1"`).MatchString(m[2]) {
			if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				return strconv.FormatInt(id-76561197960265728, 10)
			}
		}
	}
	return ""
}
