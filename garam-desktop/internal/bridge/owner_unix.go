//go:build unix

package bridge

import (
	"io/fs"
	"syscall"
)

// owner is the account that what info is of belongs to.
func owner(info fs.FileInfo) (int, bool) {
	s, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int(s.Uid), true
}
