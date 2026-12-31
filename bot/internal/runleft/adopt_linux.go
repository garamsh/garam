package runleft

import "golang.org/x/sys/unix"

// adopt makes this process the child subreaper of its descendants, and has the kernel refuse the other
// programs of its user its memory and its environment, whatever the node lets one attach to. What it
// starts is readable again once its program is in place.
func adopt() (bool, error) {
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
		return false, err
	}
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		return false, err
	}

	return true, nil
}
