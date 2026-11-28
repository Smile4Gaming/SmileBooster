//go:build !windows

package updater

import "gamebooster/internal/i18n"
import "errors"

// Version reports winget unavailable off Windows.
func Version() (string, bool) { return "", false }

// List is unsupported off Windows.
func List() ([]Upd, error) { return nil, errors.New(i18n.T("غير مدعوم")) }

// Upgrade is unsupported off Windows.
func Upgrade(id, source string) error { return errors.New(i18n.T("غير مدعوم")) }
