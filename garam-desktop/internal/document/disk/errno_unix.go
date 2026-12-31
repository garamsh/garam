//go:build !windows

package disk

import (
	"errors"
	"syscall"
)

// isDiskFull says whether err is that of a disk with no room left.
func isDiskFull(err error) bool { return errors.Is(err, syscall.ENOSPC) }

// notEmpty says whether err is that of removing a folder that holds
// something.
func notEmpty(err error) bool {
	return errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EEXIST)
}
