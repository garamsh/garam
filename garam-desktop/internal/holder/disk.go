package holder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// LoginsSize is the size of the disk of the logins, which holds some files
// of a few KiB for each account.
const LoginsSize = 1 << 30

// What the last block of a disk says from when it is made until the Linux gave
// it its file system. The Linux makes one on no other disk, so one that lost
// its start is never made anew (packaging/linux-system/README.md).
const (
	isNew = "garam-data: making"
	block = 4096
)

// unformatted says whether the disk at path is as makeDisk left it, which
// no Linux has opened.
func unformatted(path string) (making bool, err error) {
	f, err := os.Open(path) //nolint:gosec // a disk of garam's Linux
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil || info.Size() < block {
		return false, err
	}
	at := make([]byte, len(isNew))
	if _, err := f.ReadAt(at, info.Size()-block); err != nil {
		return false, err
	}
	return string(at) == isNew, nil
}

// MakeWork makes the disk of the work at path, new and of size bytes at most,
// where there is none. It takes room on the PC as it is written.
func MakeWork(path string, size int64) error { return makeDisk(path, size, nil) }

// MakeLogins makes the disk of the logins at path, new, where there is
// none. A backup leaves it out: a login put back from one is refused by its
// provider and stops every bot of the account.
func MakeLogins(path string) error { return makeDisk(path, LoginsSize, noBackup) }

// makeDisk has a disk at path that is whole once it is there, and leaves one
// that is there as it is, whatever it holds.
func makeDisk(path string, size int64, ready func(path string) error) (err error) {
	if size < block || size%block != 0 {
		return fmt.Errorf("make a disk of garam's Linux: %d bytes are no whole blocks", size)
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".new-*"+filepath.Ext(path))
	if err != nil {
		return fmt.Errorf("make a disk of garam's Linux: %w", err)
	}
	defer func() {
		if err = errors.Join(err, os.Remove(f.Name())); err != nil {
			err = fmt.Errorf("make a disk of garam's Linux: %w", err)
		}
	}()
	err = f.Truncate(size)
	if err == nil {
		_, err = f.WriteAt([]byte(isNew), size-block)
	}
	err = errors.Join(err, f.Sync(), f.Close())
	if err == nil && ready != nil {
		err = ready(f.Name())
	}
	if err != nil {
		return err
	}
	if err := os.Link(f.Name(), path); !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil // another made it meanwhile
}
