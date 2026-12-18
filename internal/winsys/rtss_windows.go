//go:build windows

package winsys

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// RivaTuner Statistics Server (the FPS overlay that comes with MSI
// Afterburner) hooks every program that draws with the graphics card, and
// its hook crashes WebView2's browser process when a window is maximized:
// the studio (and the program) go black. RivaTuner already ships "don't
// hook" profiles for Edge, Chrome, Discord, OBS... but not for WebView2.
// This adds that profile: the overlay in games is untouched.

// rtssProfile is RivaTuner's own "application detection level: none".
const rtssProfile = "[Hooking]\r\nEnableHooking\t\t= 0\r\n"

// RTSSDir is where RivaTuner Statistics Server is installed ("" = not here).
func RTSSDir() string {
	for _, base := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	} {
		k, err := registry.OpenKey(base.root, base.path, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
		if err != nil {
			continue
		}
		ids, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, id := range ids {
			sk, err := registry.OpenKey(base.root, base.path+`\`+id, registry.QUERY_VALUE|registry.WOW64_64KEY)
			if err != nil {
				continue
			}
			name, _, _ := sk.GetStringValue("DisplayName")
			loc, _, _ := sk.GetStringValue("InstallLocation")
			un, _, _ := sk.GetStringValue("UninstallString")
			sk.Close()
			if !strings.Contains(strings.ToLower(name), "rivatuner statistics server") {
				continue
			}
			for _, d := range []string{loc, filepath.Dir(strings.Trim(un, `"`))} {
				if d != "" && isDir(filepath.Join(d, "Profiles")) {
					return filepath.Clean(d)
				}
			}
		}
	}
	for d := 'C'; d <= 'Z'; d++ {
		for _, pf := range []string{`:\Program Files (x86)\`, `:\Program Files\`} {
			if p := string(d) + pf + "RivaTuner Statistics Server"; isDir(filepath.Join(p, "Profiles")) {
				return p
			}
		}
	}
	return ""
}

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

// RTSSKeepOut adds RivaTuner's "don't hook" profile for WebView2. It needs
// admin rights (RivaTuner is in Program Files) and takes effect when
// RivaTuner starts next. A profile already there (maybe the user's own) is
// left alone. It returns the file it wrote ("" when nothing was done).
func RTSSKeepOut() (string, error) {
	dir := RTSSDir()
	if dir == "" {
		return "", nil
	}
	p := filepath.Join(dir, "Profiles", "msedgewebview2.exe.cfg")
	if _, err := os.Stat(p); err == nil {
		return "", nil
	}
	if err := os.WriteFile(p, []byte(rtssProfile), 0o644); err != nil {
		return "", err
	}
	return p, nil
}
