//go:build !linux

package pctold

import (
	"errors"
	"io/fs"
	"time"
)

// uptime is Linux's alone: no other system is told of a PC around it.
func uptime() (time.Duration, error) {
	return 0, errors.ErrUnsupported
}

func owner(fs.FileInfo) (int, bool) { return 0, false }
