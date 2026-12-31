//go:build unix

package bridge

import (
	"errors"
	"os"
	"syscall"
)

const (
	alone    = syscall.LOCK_EX
	together = syscall.LOCK_SH
)

// tryLock locks file until it is closed, and is false where another has
// it.
func tryLock(file *os.File, how int) (bool, error) {
	err := syscall.Flock(int(file.Fd()), how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
