package runleft

import "golang.org/x/sys/unix"

// adopt makes this process the child subreaper of its descendants.
func adopt() (bool, error) {
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		return false, err
	}

	return true, nil
}
