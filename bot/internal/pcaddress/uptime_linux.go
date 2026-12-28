package pcaddress

import (
	"time"

	"golang.org/x/sys/unix"
)

func uptime() (time.Duration, error) {
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &now); err != nil {
		return 0, err
	}

	return time.Duration(now.Nano()), nil
}
