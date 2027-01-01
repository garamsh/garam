package holder

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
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

// GrowWork makes the disk of the work at work size bytes, which is to
// be larger than it is, and keeps what it holds. The Linux grows its
// file system as it next starts. It is bridge.ErrRuns while a holder is
// there.
func GrowWork(ctx context.Context, folder bridge.Folder, work string, size int64) (err error) {
	release, err := folder.Alone(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	p := &Program{Holder: &Holder{Folder: folder, Work: work}}
	return p.changes(ctx, func() error { return growDisk(work, size) })
}

// growDisk lengthens the disk at path to size bytes, in one step, so
// that one whose growing was cut off is whole at either size.
func growDisk(path string, size int64) (err error) {
	// The Linux knows a disk it is still to make by its last block,
	// which would no longer be the last.
	making, err := unformatted(path)
	if err != nil {
		return fmt.Errorf("grow a disk of garam's Linux: %w", err)
	}
	if making {
		return errors.New("grow a disk of garam's Linux: the Linux has not made its file system yet")
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // a disk of garam's Linux
	if err != nil {
		return fmt.Errorf("grow a disk of garam's Linux: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("grow a disk of garam's Linux: %w", err)
	}
	if size <= info.Size() || size%block != 0 {
		return fmt.Errorf("grow a disk of garam's Linux: %d bytes are not more whole blocks than %d", size, info.Size())
	}
	return errors.Join(f.Truncate(size), f.Sync())
}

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
