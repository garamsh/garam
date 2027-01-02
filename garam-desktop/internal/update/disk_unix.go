//go:build linux || darwin

package update

import (
	"errors"
	"os"
	"syscall"
)

// free answers what the person, and not root, may still write.
func free(folder string) (uint64, error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(folder, &fs); err != nil {
		return 0, err
	}
	return fs.Bavail * uint64(fs.Bsize), nil //nolint:gosec // a block's size is above 0
}

func full(err error) bool { return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) }

// held says whether err is that of a lock that another has.
func held(err error) bool { return errors.Is(err, syscall.EWOULDBLOCK) }

// shared locks the file at path, which it makes, along with all who lock it
// so, and does not wait where lock has it.
func shared(path string) (unlock func(), err error) { return flock(path, syscall.LOCK_SH) }

// lock keeps a second garam of the person's from the same folder, and
// does not wait for it.
func lock(path string) (unlock func(), err error) { return flock(path, syscall.LOCK_EX) }

func flock(path string, how int) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // in the folder of versions
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return func() { _ = f.Close() }, nil
}

func syncDir(path string) error {
	d, err := os.Open(path) //nolint:gosec // a folder of the person's versions
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// openUnchanging opens the file at path. Only Windows can keep it from
// being written meanwhile, and only Windows reads a system this way.
func openUnchanging(path string) (*os.File, error) {
	return os.Open(path) //nolint:gosec // in the folder of systems
}
