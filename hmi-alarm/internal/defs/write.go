package defs

import "github.com/gududege/golang-toolkit/hmi-alarm/internal/fsutil"

func writeAtomic(path string, data []byte) error {
	return fsutil.WriteFileAtomic(path, data)
}
