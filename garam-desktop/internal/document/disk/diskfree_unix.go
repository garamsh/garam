//go:build !windows

package disk

import (
	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/lib/errorx"
)

// freeBytes is what the disk holding dir lets this user write.
func freeBytes(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, errorx.Wrap(err, "read the free space of the disk")
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil //nolint:unconvert,gosec // the field types differ by system
}
