package update

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// The Store updates the app on Windows. What is brought to a folder here is
// garam's Linux, which WSL imports.

// free answers what the account may still write.
func free(folder string) (uint64, error) {
	path, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		return 0, err
	}
	var available uint64
	if err := windows.GetDiskFreeSpaceEx(path, &available, nil, nil); err != nil {
		return 0, err
	}
	return available, nil
}

func full(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}

// held says whether err is that of a lock that another has.
func held(err error) bool { return errors.Is(err, windows.ERROR_LOCK_VIOLATION) }

// shared locks the file at path, which it makes, along with all who lock it
// so, and does not wait where lock has it.
func shared(path string) (unlock func(), err error) { return lockFile(path, 0) }

// lock keeps a second garam of the person's from the same folder, and
// does not wait for it.
func lock(path string) (unlock func(), err error) {
	return lockFile(path, windows.LOCKFILE_EXCLUSIVE_LOCK)
}

func lockFile(path string, how uint32) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // in the folder of versions
	if err != nil {
		return nil, err
	}
	err = windows.LockFileEx(windows.Handle(f.Fd()), how|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return func() { _ = f.Close() }, nil
}

// syncDir does nothing: Windows opens no folder to be synchronized.
func syncDir(string) error { return nil }

// openUnchanging opens the file at path, which no program can write or
// remove until it is closed.
func openUnchanging(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}
