package bridge

import (
	"time"

	"golang.org/x/sys/unix"
)

// now is this Linux's clocks now.
func now() (clocks, error) {
	var up unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &up); err != nil {
		return clocks{}, err
	}
	return clocks{up: time.Duration(up.Nano()), wall: time.Duration(time.Now().UnixNano())}, nil
}
