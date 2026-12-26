package handover

import (
	"os"
	"syscall"
)

// pair answers the two ends of a pair of sockets.
func pair() (one, other *os.File, err error) {
	ends, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	return os.NewFile(uintptr(ends[0]), "handover"), os.NewFile(uintptr(ends[1]), "handover"), nil //nolint:gosec // two descriptors
}
