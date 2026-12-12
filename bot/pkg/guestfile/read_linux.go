package guestfile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// Read copies the file at path to out, at most limit bytes of it, and follows no symbolic link at
// any component of the path, the last included (interface 3, READ-1). The path is opened in one
// openat2 with no link resolved, and what it opens is a regular file or nothing. Nothing is written
// to out when the file is longer than limit, since the length is read before the content is.
// A path that holds no regular file is fs.ErrNotExist, a link is ErrLink, and a file past limit is ErrTooLarge.
func Read(path string, limit int64, out io.Writer) error {
	if limit <= 0 {
		return fmt.Errorf("limit %d is not above zero", limit)
	}
	// O_NONBLOCK keeps the open of a FIFO that has no writer from blocking before the type is checked.
	how := &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NONBLOCK | unix.O_NOCTTY, Resolve: unix.RESOLVE_NO_SYMLINKS}
	fd, err := openat2(unix.AT_FDCWD, path, how)
	switch {
	case errors.Is(err, unix.ELOOP):
		return fmt.Errorf("%w: %s", ErrLink, path)
	case errors.Is(err, unix.ENOSYS):
		return fmt.Errorf("%w: openat2 is not offered here, and Linux 5.6 or later offers it", ErrUnsupported)
	case errors.Is(err, unix.ENOTDIR):
		return fmt.Errorf("%w: a component of %s is no directory", fs.ErrNotExist, path)
	case err != nil:
		return &os.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %s is no regular file", fs.ErrNotExist, path)
	}
	if info.Size() > limit {
		return fmt.Errorf("%w: %s is %d bytes, past %d", ErrTooLarge, path, info.Size(), limit)
	}
	// The file may grow after the stat: read one byte past the limit to see it.
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return fmt.Errorf("%w: %s grew past %d", ErrTooLarge, path, limit)
	}
	_, err = out.Write(data)

	return err
}
