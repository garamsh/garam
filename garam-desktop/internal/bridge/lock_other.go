//go:build !unix && !windows

package bridge

import (
	"errors"
	"os"
)

const alone, together = 0, 1

// tryLock locks nothing on a system that no holder runs on.
func tryLock(*os.File, int) (bool, error) { return false, errors.ErrUnsupported }

func openItself(path string, how int) (*os.File, error) {
	return os.OpenFile(path, how, 0o600) //nolint:gosec // a lock in the holder's folder
}
