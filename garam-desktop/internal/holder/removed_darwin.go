package holder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// ThisApp is the app that this process was started from.
func ThisApp() (App, error) {
	program, err := os.Executable()
	if err != nil {
		return App{}, fmt.Errorf("find the app of this program: %w", err)
	}
	bundle := program
	for !strings.HasSuffix(bundle, ".app") {
		if bundle = filepath.Dir(bundle); bundle == filepath.Dir(bundle) {
			return App{}, fmt.Errorf("%s is in no app", program)
		}
	}
	f, err := os.Open(program) //nolint:gosec // this program
	if err != nil {
		return App{}, fmt.Errorf("follow the app of this program: %w", err)
	}
	return App{bundle: bundle, now: func() (string, error) { return placeOf(f) }, look: removedLook, removedFor: removedFor}, nil
}

// placeOf is the path f has now, wherever it was moved.
func placeOf(f *os.File) (string, error) {
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if s, ok := info.Sys().(*syscall.Stat_t); ok && s.Nlink == 0 {
		return "", fs.ErrNotExist
	}
	var path [1024]byte // MAXPATHLEN
	if _, _, e := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_GETPATH, uintptr(unsafe.Pointer(&path))); e != 0 {
		return "", e
	}
	name, _, ended := strings.Cut(string(path[:]), "\x00")
	if !ended {
		return "", errors.New("the path is too long")
	}
	return name, nil
}
