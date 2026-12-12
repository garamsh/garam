//go:build !windows

package session

import (
	"os"
	"syscall"
)

// lockExclusive waits for an exclusive advisory lock on file, which the
// kernel drops with its process.
func lockExclusive(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
}
