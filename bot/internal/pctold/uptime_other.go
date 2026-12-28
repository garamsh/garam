//go:build !linux

package pctold

import (
	"errors"
	"time"
)

// uptime is Linux's alone: no other system is told of a PC around it.
func uptime() (time.Duration, error) {
	return 0, errors.ErrUnsupported
}
