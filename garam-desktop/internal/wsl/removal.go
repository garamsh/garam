package wsl

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// RemoveAll unregisters every distribution that garam made here, with all
// that is on its disk. One that only has such a name is left as it is and
// answered in left. One whose mark cannot be read is left too, and is an
// error: it may hold the work. So is a disk that an unregistering left, which
// no later list names.
func (d Distributions) RemoveAll(ctx context.Context) (left []string, err error) {
	if _, err := d.folder(); err != nil {
		return nil, err
	}
	names, err := registered(ctx, d.WSL)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if !d.ours(name) {
			continue
		}
		switch e := d.Remove(ctx, name); {
		case errors.Is(e, ErrNotOurs):
			left = append(left, name)
		case e != nil:
			err = errors.Join(err, e)
		}
	}
	return left, errors.Join(err, d.unnamed(names))
}

// unnamed is an error for each disk in a folder of a name of this kind of
// build that Windows has registered none of.
func (d Distributions) unnamed(registered []string) error {
	entries, err := os.ReadDir(d.Folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the folder of the disks: %w", err)
	}
	var left error
	for _, e := range entries {
		cut := strings.LastIndexByte(e.Name(), '-')
		if !e.IsDir() || cut < 0 {
			continue
		}
		name := e.Name()[:cut]
		if !d.ours(name) || !madeFor(name, e.Name()) || slices.ContainsFunc(registered, func(r string) bool { return strings.EqualFold(r, name) }) {
			continue
		}
		dir := filepath.Join(d.Folder, e.Name())
		switch _, err := os.Lstat(filepath.Join(dir, diskFile)); {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			left = errors.Join(left, fmt.Errorf("look for the disk of %s: %w", name, err))
		default:
			left = errors.Join(left, fmt.Errorf("%w: %s", ErrDiskLeft, dir))
		}
	}
	return left
}
