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

// openItself opens the file at path and not what a link of its name is to,
// and does not wait at a pipe.
func openItself(path string, how int) (*os.File, error) {
	return os.OpenFile(path, how|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0o600) //nolint:gosec // a lock in the holder's folder
}

// tryLock locks file until it is closed, and is false where another has
// it.
func tryLock(file *os.File, how int) (bool, error) {
	err := syscall.Flock(int(file.Fd()), how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
