//go:build !linux

package handover

import (
	"errors"
	"os"
)

// pair is not made here: only garam for Linux updates itself.
func pair() (one, other *os.File, err error) { return nil, nil, errors.ErrUnsupported }
