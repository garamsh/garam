//go:build unix

package app

import (
	"os"
	"syscall"
)

// openPicked opens the file the person picked. No link is followed, and
// the open of a pipe waits for no writer.
func openPicked(file string) (*os.File, error) {
	return os.OpenFile(file, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) //nolint:gosec // the person picked it
}
