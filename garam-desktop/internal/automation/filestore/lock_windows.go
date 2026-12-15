//go:build windows

package filestore

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockFile takes an exclusive lock on file, waiting for another holder;
// closing file lets it go.
func lockFile(file *os.File) error {
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, new(windows.Overlapped))
}
