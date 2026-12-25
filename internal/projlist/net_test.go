package projlist

import "testing"

func TestNetHost(t *testing.T) {
	for in, want := range map[string]string{`C:\a.mp4`: "", `D:/a.mp4`: "", `\\SRV\s\a`: "srv", `//srv/s/a`: "srv", `\/srv\a`: "srv",
		`\\?\UNC\Srv\s\a`: "srv", `\\?\C:\long`: "", ``: "", `\a.mp4`: ""} {
		if got := NetHost(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
