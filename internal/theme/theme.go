// Package theme holds the colours script the program and the studio share.
package theme

import _ "embed"

// JS changes the page's colours to the chosen theme. It must come before the
// page's own script.
//
//go:embed theme.js
var JS string
