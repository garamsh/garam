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

// itself has an open take the file and not what a link of its name is to, and
// not wait at a pipe.
const itself = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

// tryLock locks file until it is closed, and is false where another has
// it.
func tryLock(file *os.File, how int) (bool, error) {
	err := syscall.Flock(int(file.Fd()), how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
