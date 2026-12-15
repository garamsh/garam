//go:build !windows

package filestore

import (
	"os"
	"syscall"
)

// lockFile takes an exclusive advisory lock on file, waiting for
// another holder; closing file lets it go.
func lockFile(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
}
