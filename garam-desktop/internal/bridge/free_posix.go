//go:build !windows

package bridge

import "os"

// freeAt says whether nobody has the file at path locked.
func freeAt(path string) (bool, error) {
	file, err := os.Open(path) //nolint:gosec // the disk that the holder's lock names
	if err != nil {
		return false, err
	}
	defer func() { _ = file.Close() }()
	return tryLock(file, together)
}
