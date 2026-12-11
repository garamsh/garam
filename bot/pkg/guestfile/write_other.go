//go:build !linux

package guestfile

import (
	"fmt"
	"io"
)

// Write is Linux's alone, where a guest helper runs in a workspace: no other system offers the
// resolution with no link followed that FILE-3 needs.
func Write(string, io.Reader) error {
	return fmt.Errorf("%w: a guest helper writes on Linux alone", ErrUnsupported)
}
