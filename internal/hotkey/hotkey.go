// Package hotkey reads and writes shortcut names like "Ctrl+Alt+R" or "F13".
package hotkey

import (
	"strconv"
	"strings"
)

// Modifier flags (the values RegisterHotKey uses).
const (
	Alt   = 0x1
	Ctrl  = 0x2
	Shift = 0x4
	Win   = 0x8
)

var named = map[string]uint32{
	"Space": 0x20, "PageUp": 0x21, "PageDown": 0x22, "End": 0x23, "Home": 0x24,
	"Insert": 0x2D, "Delete": 0x2E, "Pause": 0x13, "ScrollLock": 0x91,
	"NumAdd": 0x6B, "NumSub": 0x6D, "NumMul": 0x6A, "NumDiv": 0x6F,
}

// keyCode returns the Windows virtual-key code for a key name.
func keyCode(k string) (uint32, bool) {
	switch {
	case len(k) == 1 && k[0] >= 'A' && k[0] <= 'Z', len(k) == 1 && k[0] >= '0' && k[0] <= '9':
		return uint32(k[0]), true
	case len(k) >= 2 && k[0] == 'F':
		if n, err := strconv.Atoi(k[1:]); err == nil && n >= 1 && n <= 24 {
			return uint32(0x70 + n - 1), true
		}
	case len(k) == 4 && strings.HasPrefix(k, "Num") && k[3] >= '0' && k[3] <= '9':
		return uint32(0x60 + k[3] - '0'), true
	}
	v, ok := named[k]
	return v, ok
}

// Parse turns "Ctrl+Alt+R" into modifier flags and a virtual-key code. A key
// needs Ctrl, Alt or Win when it would type something (letters, digits, space,
// number pad), any modifier for F1-F12 and the navigation keys, and none for
// F13-F24 (no keyboard or game uses them; a Stream Deck can press them).
func Parse(s string) (mods, vk uint32, ok bool) {
	parts := strings.Split(strings.ReplaceAll(s, " ", ""), "+")
	if len(parts) == 0 {
		return 0, 0, false
	}
	key := parts[len(parts)-1]
	for _, m := range parts[:len(parts)-1] {
		switch strings.ToLower(m) {
		case "ctrl", "control":
			mods |= Ctrl
		case "alt":
			mods |= Alt
		case "shift":
			mods |= Shift
		case "win":
			mods |= Win
		default:
			return 0, 0, false
		}
	}
	vk, ok = keyCode(key)
	if !ok {
		vk, ok = keyCode(strings.ToUpper(key)) // letters, f9 -> F9
	}
	if !ok {
		for n, v := range named { // any letter case: pageup -> PageUp
			if strings.EqualFold(n, key) {
				vk, ok = v, true
			}
		}
		if len(key) == 4 && strings.EqualFold(key[:3], "num") {
			vk, ok = keyCode("Num" + key[3:])
		}
	}
	if !ok {
		return 0, 0, false
	}
	typing := (vk >= 'A' && vk <= 'Z') || (vk >= '0' && vk <= '9') || vk == 0x20 || (vk >= 0x60 && vk <= 0x6F)
	high := vk >= 0x7C && vk <= 0x87 // F13-F24
	switch {
	case typing && mods&(Ctrl|Alt|Win) == 0:
		return 0, 0, false
	case !typing && !high && mods == 0:
		return 0, 0, false
	}
	return mods, vk, true
}

// Normalize returns the shortcut in its standard spelling ("" if not valid).
func Normalize(s string) string {
	mods, vk, ok := Parse(s)
	if !ok {
		return ""
	}
	var b []string
	for _, m := range []struct {
		f    uint32
		name string
	}{{Ctrl, "Ctrl"}, {Alt, "Alt"}, {Shift, "Shift"}, {Win, "Win"}} {
		if mods&m.f != 0 {
			b = append(b, m.name)
		}
	}
	key := ""
	switch {
	case vk >= 'A' && vk <= 'Z', vk >= '0' && vk <= '9':
		key = string(rune(vk))
	case vk >= 0x70 && vk <= 0x87:
		key = "F" + strconv.Itoa(int(vk-0x70+1))
	case vk >= 0x60 && vk <= 0x69:
		key = "Num" + strconv.Itoa(int(vk-0x60))
	default:
		for n, v := range named {
			if v == vk {
				key = n
			}
		}
	}
	return strings.Join(append(b, key), "+")
}

// Spares are shortcuts to try, in order, when the wanted one is taken: first
// the same key with other modifiers, then keys few programs use. The ones in
// used are left out.
func Spares(want string, used ...string) []string {
	skip := map[string]bool{Normalize(want): true}
	for _, u := range used {
		skip[Normalize(u)] = true
	}
	key := want[strings.LastIndex(want, "+")+1:]
	list := []string{"Ctrl+Alt+Shift+" + key, "Ctrl+Shift+Alt+F9"}
	for _, m := range []string{"Ctrl+Alt+", "Ctrl+Alt+Shift+"} {
		for _, k := range []string{"F9", "F10", "F11", "F7", "F8", "F6", "F5"} {
			list = append(list, m+k)
		}
	}
	var out []string
	for _, c := range list {
		if n := Normalize(c); n != "" && !skip[n] {
			skip[n] = true
			out = append(out, n)
		}
	}
	return out
}
