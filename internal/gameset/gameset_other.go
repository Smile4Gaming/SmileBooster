//go:build !windows

package gameset

import "errors"

// ErrAdmin means the change needs administrator rights.
var ErrAdmin = errors.New("needs administrator")

// Check finds nothing outside Windows.
func Check() []Item { return nil }

// Fix does nothing outside Windows.
func Fix(string) error { return errors.New("windows only") }

// Undo does nothing outside Windows.
func Undo(string) error { return nil }
