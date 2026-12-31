//go:build !linux

package bridge

import "errors"

// now is a Linux's alone, the side that takes lists.
func now() (clocks, error) { return clocks{}, errors.ErrUnsupported }
