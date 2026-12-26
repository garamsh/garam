package page

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	dirMode  = 0o700
	fileMode = 0o600
	// ext ends the name of every sealed file.
	ext = ".cw"
)

// dirBackend keeps the files in one folder, 0700, each 0600.
type dirBackend struct{ root string }

func (d dirBackend) read(name string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(d.root, name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, errorx.Wrap(err, "read a Cowork file")
	}
	return data, err
}

func (d dirBackend) write(name string, data []byte) (err error) {
	tmp, err := os.CreateTemp(d.root, ".tmp-*")
	if err != nil {
		return errorx.Wrap(err, "write a Cowork file")
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return errors.Join(errorx.Wrap(err, "write a Cowork file"), tmp.Close())
	}
	if err := tmp.Chmod(fileMode); err != nil {
		return errors.Join(errorx.Wrap(err, "write a Cowork file"), tmp.Close())
	}
	// The bytes reach the disk before the name does, and the name before
	// write returns: a caller may delete what it replaced after it.
	if err := tmp.Sync(); err != nil {
		return errors.Join(errorx.Wrap(err, "write a Cowork file"), tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return errorx.Wrap(err, "write a Cowork file")
	}
	if err := os.Rename(tmp.Name(), filepath.Join(d.root, name)); err != nil {
		return errorx.Wrap(err, "write a Cowork file")
	}
	return d.syncDir()
}

func (d dirBackend) remove(name string) error {
	if err := os.Remove(filepath.Join(d.root, name)); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return errorx.Wrap(err, "remove a Cowork file")
	}
	return d.syncDir()
}

// syncDir makes the folder's entries durable. Windows keeps no folder
// handle to sync, and its rename is already durable.
func (d dirBackend) syncDir() error {
	if runtime.GOOS == "windows" {
		return nil
	}
	dir, err := os.Open(d.root)
	if err != nil {
		return errorx.Wrap(err, "sync the Cowork folder")
	}
	return errors.Join(errorx.Wrap(dir.Sync(), "sync the Cowork folder"), dir.Close())
}

func (d dirBackend) names() ([]string, error) {
	entries, err := os.ReadDir(d.root)
	if err != nil {
		return nil, errorx.Wrap(err, "read the Cowork folder")
	}
	var out []string
	for _, e := range entries {
		if e.Type().IsRegular() &&
			(strings.HasSuffix(e.Name(), ext) || strings.HasSuffix(e.Name(), asideExt)) {
			out = append(out, e.Name())
		}
	}
	return out, nil
}
