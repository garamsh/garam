//go:build !linux

package guestfile

import (
	"fmt"
	"io"
)

// Read is Linux's alone, as Write is: no other system offers the resolution with no link followed
// that READ-1 needs.
func Read(string, int64, io.Writer) error {
	return fmt.Errorf("%w: a guest helper reads on Linux alone", ErrUnsupported)
}
