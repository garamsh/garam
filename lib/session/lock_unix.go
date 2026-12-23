//go:build !windows

package session

import (
	"errors"
	"os"
	"syscall"
)

// tryLock takes an exclusive advisory lock on file, which the kernel
// drops with its process, and answers false where it is held.
func tryLock(file *os.File) (bool, error) {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR) {
		return false, nil
	}
	return err == nil, err
}
