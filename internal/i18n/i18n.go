// Package i18n switches Smile Booster between English (the default) and Arabic.
//
// The code is written with the Arabic text. T looks the text up in en.json and
// returns the English one while the program is in English. en.json also holds
// the fixed text of the main window (index.html); the page gets it from Page().
package i18n

import (
	_ "embed"
	"encoding/json"
	"sync/atomic"
)

//go:embed en.json
var enJSON []byte

var (
	en     map[string]string
	arabic atomic.Bool // false = English (the default)
)

func init() {
	if err := json.Unmarshal(enJSON, &en); err != nil {
		panic("i18n: en.json: " + err.Error())
	}
}

// SetLang picks the language: "ar" for Arabic, anything else is English.
func SetLang(lang string) { arabic.Store(lang == "ar") }

// Lang returns "en" or "ar".
func Lang() string {
	if arabic.Load() {
		return "ar"
	}
	return "en"
}

// English reports whether the program shows English.
func English() bool { return !arabic.Load() }

// Normalize returns a valid language code ("ar" or "en").
func Normalize(lang string) string {
	if lang == "ar" {
		return "ar"
	}
	return "en"
}

// T returns the text in the current language. ar is the Arabic text as written
// in the code (it can be a fmt format string).
func T(ar string) string {
	if arabic.Load() {
		return ar
	}
	if s, ok := en[ar]; ok {
		return s
	}
	return ar
}

// Pick returns ar or en for the current language (for text that is not in en.json).
func Pick(ar, en string) string {
	if arabic.Load() {
		return ar
	}
	return en
}

// Dict is the whole Arabic -> English table (the page uses it for its fixed text).
func Dict() map[string]string { return en }

// DictJSON is Dict as JSON.
func DictJSON() []byte { return enJSON }
