//go:build !windows

package montage

import "io/fs"

func attrs(fs.FileInfo) attr { return attr{} }
