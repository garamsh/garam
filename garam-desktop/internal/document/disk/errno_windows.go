package disk

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

// isDiskFull says whether err is that of a disk with no room left, which
// Windows names by numbers of its own.
func isDiskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, windows.ERROR_DISK_FULL) ||
		errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}

// notEmpty says whether err is that of removing a folder that holds
// something.
func notEmpty(err error) bool {
	return errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EEXIST) ||
		errors.Is(err, windows.ERROR_DIR_NOT_EMPTY)
}
