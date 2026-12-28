//go:build !linux

package pcaddress

import (
	"errors"
	"time"
)

// uptime is Linux's alone: no other system is told the addresses of a PC around it.
func uptime() (time.Duration, error) {
	return 0, errors.ErrUnsupported
}
