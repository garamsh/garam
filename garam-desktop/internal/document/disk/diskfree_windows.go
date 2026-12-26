package disk

import (
	"golang.org/x/sys/windows"

	"github.com/garamsh/garam/lib/errorx"
)

// freeBytes is what the disk holding dir lets this user write.
func freeBytes(dir string) (uint64, error) {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, errorx.Wrap(err, "read the free space of the disk")
	}
	var free uint64
	if err := windows.GetDiskFreeSpaceEx(name, &free, nil, nil); err != nil {
		return 0, errorx.Wrap(err, "read the free space of the disk")
	}
	return free, nil
}
