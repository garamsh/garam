package bridge

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// lockName is the file in a Folder that is locked while the Linux may
// run.
const lockName = "linux.lock"

// Runs says in f, until release is called or this process ends, that the
// Linux may run. The process that holds the Linux calls it before the
// Linux starts, and release once it saw it stop.
func (f Folder) Runs(ctx context.Context) (release func() error, err error) {
	if err := Ours(string(f), 0o077); err != nil {
		return nil, fmt.Errorf("the folder of the lock: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(string(f), lockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the lock of garam's Linux: %w", err)
	}
	for {
		// An app that looks has it for a moment.
		locked, err := tryLock(file, alone)
		if locked {
			return file.Close, nil
		}
		if err == nil {
			select {
			case <-time.After(10 * time.Millisecond):
				continue
			case <-ctx.Done():
				err = ctx.Err()
			}
		}
		_ = file.Close()
		return nil, fmt.Errorf("lock that garam's Linux runs: %w", err)
	}
}

// Off says that the Linux is known not to run, and with it nothing that
// any app gave it is left there. It is false where that is not known, as
// in a folder with no lock, which may have been emptied while the Linux
// ran.
func (f Folder) Off() bool {
	if Ours(string(f), 0o077) != nil {
		return false
	}
	file, err := os.Open(filepath.Join(string(f), lockName))
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	free, err := tryLock(file, together)
	return err == nil && free
}
