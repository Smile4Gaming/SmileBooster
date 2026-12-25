package montage

import (
	"io/fs"
	"syscall"
)

func attrs(i fs.FileInfo) attr {
	d, ok := i.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return attr{}
	}
	const hidden, system, offline, recallOpen, recallData = 0x2, 0x4, 0x1000, 0x40000, 0x400000
	return attr{hidden: d.FileAttributes&(hidden|system) != 0, cloud: d.FileAttributes&(offline|recallOpen|recallData) != 0}
}
