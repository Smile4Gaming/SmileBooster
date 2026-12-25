package updater

import "testing"

func TestNewerPackage(t *testing.T) {
	p := func(v string) string {
		return `C:\x\Microsoft.DesktopAppInstaller_` + v + `_x64__8wekyb3d8bbwe\winget.exe`
	}
	if !newerPackage(p("1.26.430.0"), p("1.9.25200.0")) || newerPackage(p("1.9.0.0"), p("1.26.0.0")) || newerPackage(p("1.2.3.4"), p("1.2.3.4")) {
		t.Fatal("order")
	}
}
