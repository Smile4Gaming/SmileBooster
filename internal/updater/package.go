package updater

import (
	"regexp"
	"strconv"
)

var pkgRx = regexp.MustCompile(`DesktopAppInstaller_(\d+)\.(\d+)\.(\d+)\.(\d+)_`)

// newerPackage says package folder a has a newer version than b.
func newerPackage(a, b string) bool {
	x, y := pkgRx.FindStringSubmatch(a), pkgRx.FindStringSubmatch(b)
	if x == nil || y == nil {
		return x != nil
	}
	for i := 1; i < len(x); i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}
