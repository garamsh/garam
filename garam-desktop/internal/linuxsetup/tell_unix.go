//go:build !windows

package linuxsetup

import (
	"errors"
	"os"
	"syscall"
)

// tellEnd asks pid to end, which one that is gone needs not.
func tellEnd(pid int) error {
	process, err := os.FindProcess(pid)
	if err == nil {
		err = process.Signal(syscall.SIGTERM)
	}
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}
