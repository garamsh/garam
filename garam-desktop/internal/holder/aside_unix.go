//go:build unix

package holder

import (
	"io/fs"
	"syscall"
)

// room is what a file takes on the PC, which of a disk is what was
// written to it.
func room(info fs.FileInfo) int64 {
	if s, ok := info.Sys().(*syscall.Stat_t); ok {
		return int64(s.Blocks) * 512 //nolint:unconvert // its type differs between systems
	}
	return info.Size()
}
