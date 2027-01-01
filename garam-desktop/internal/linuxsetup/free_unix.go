//go:build unix

package linuxsetup

import "syscall"

// FreeAt is the room that is free for this person where path is, for
// Setup.Free.
func FreeAt(path string) (int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil //nolint:gosec,unconvert // no disk is that large, and the types differ by system
}
