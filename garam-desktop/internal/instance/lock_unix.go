//go:build !windows

package instance

import (
	"errors"
	"os"
	"syscall"
)

// tryLock takes the lock of file, which the system lets go when the
// process ends however it ends. held by another answers false.
func tryLock(file *os.File) (bool, error) {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
