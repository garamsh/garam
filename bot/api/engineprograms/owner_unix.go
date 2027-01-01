//go:build unix

package engineprograms

import (
	"io/fs"
	"os"
	"syscall"
)

// personsAlone reports whether only the account that asks, or root,
// could have written the file info describes.
func personsAlone(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || info.Mode()&0o022 != 0 {
		return false
	}
	return stat.Uid == 0 || int(stat.Uid) == os.Geteuid()
}
