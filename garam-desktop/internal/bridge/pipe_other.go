//go:build !windows

package bridge

import "os"

// pipe is a pipe whose end ours this program keeps, and reads where toUs,
// and whose other end another program takes. Closing a pipe of os.Pipe
// ends what waits on it here, so both says nothing.
func pipe(toUs, both bool) (ours, theirs *os.File, err error) {
	r, w, err := os.Pipe()
	if toUs {
		return r, w, err
	}
	return w, r, err
}
