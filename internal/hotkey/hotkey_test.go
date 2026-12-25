package hotkey

import "testing"

func TestParse(t *testing.T) {
	good := map[string]string{
		"Ctrl+Alt+R": "Ctrl+Alt+R", "ctrl+shift+f9": "Ctrl+Shift+F9", "F13": "F13", "F24": "F24",
		"Shift+F5": "Shift+F5", "Alt+Num5": "Alt+Num5", "Ctrl+Shift+Insert": "Ctrl+Shift+Insert", "Alt + 1": "Alt+1",
	}
	for in, want := range good {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
	for _, bad := range []string{"", "R", "Shift+R", "F5", "Ctrl+", "Hyper+R", "Ctrl+F25", "Ctrl+Enter", "Space"} {
		if _, _, ok := Parse(bad); ok {
			t.Errorf("Parse(%q) should fail", bad)
		}
	}
	if m, vk, _ := Parse("Ctrl+Alt+R"); m != Ctrl|Alt || vk != 'R' {
		t.Error("codes")
	}
	if _, vk, _ := Parse("F13"); vk != 0x7C {
		t.Errorf("F13 = %x", vk)
	}
}

func TestSpares(t *testing.T) {
	got := Spares("Ctrl+Alt+S", "Ctrl+Alt+Shift+F9", "Ctrl+Alt+R")
	if len(got) < 8 || got[0] != "Ctrl+Alt+Shift+S" {
		t.Fatal(got)
	}
	seen := map[string]bool{}
	for _, c := range got {
		if _, _, ok := Parse(c); !ok || seen[c] || c == "Ctrl+Alt+S" || c == "Ctrl+Alt+Shift+F9" {
			t.Fatal(c, got)
		}
		seen[c] = true
	}
}
