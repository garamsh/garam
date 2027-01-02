package bridge

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

const (
	alone    = windows.LOCKFILE_EXCLUSIVE_LOCK
	together = 0
)

// beyond is where the locked byte lies, past all that a lock's file
// says: a lock of Windows keeps others from reading what it covers.
const beyond = 1 << 30

// tryLock locks file until it is closed, and is false where another has
// it.
func tryLock(file *os.File, how int) (bool, error) {
	err := windows.LockFileEx(windows.Handle(file.Fd()), uint32(how)|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{OffsetHigh: beyond})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}

// openItself opens the file at path, and refuses a link of its name.
// The folder it lies in is the account's alone.
func openItself(path string, how int) (*os.File, error) {
	info, err := os.Lstat(path)
	if err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is no file", path)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return os.OpenFile(path, how, 0o600) //nolint:gosec // a lock in the holder's folder
}

// freeAt says whether nobody has the file at path open. The machine of
// WSL holds the disk it runs from open, and takes no lock of this
// program's.
func freeAt(path string) (bool, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return false, nil
	}
	if err != nil {
		return false, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return true, windows.CloseHandle(h)
}
