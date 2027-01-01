//go:build !unix

package bridge

import (
	"errors"
	"os"
)

const alone, together, itself = 0, 1, 0

// tryLock locks nothing: a distribution of WSL goes on for a while after
// the process that held it, so a lock of that process says nothing.
func tryLock(*os.File, int) (bool, error) { return false, errors.ErrUnsupported }
