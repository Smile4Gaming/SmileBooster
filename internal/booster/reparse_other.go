//go:build !windows

package booster

import "io/fs"

func isReparse(fi fs.FileInfo) bool {
	return fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0
}
