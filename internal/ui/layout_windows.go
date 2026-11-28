//go:build windows

package ui

import "unsafe"

// NOTIFYICONDATAW (x64) is 976 bytes.
var _ = [1]struct{}{}[unsafe.Sizeof(notifyIconData{})-976]
