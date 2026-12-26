package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/garamsh/garam/lib/versions"
)

// unpack writes the programs of an archive into dir with the manifest
// that lists them. Only a regular file that is listed, at its size and
// mode and once, is taken, and each is on the disk at the end.
func unpack(archive, dir string, s signed) error {
	if err := errors.Join(os.RemoveAll(dir), os.Mkdir(dir, 0o700)); err != nil {
		return written(err)
	}
	f, err := os.Open(archive) //nolint:gosec // under the person's folder of versions
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	packed, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	files := tar.NewReader(packed)
	taken := map[string]bool{}
	for {
		h, err := files.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrRefused, err)
		}
		// A listed name is a name alone, so none leads out of the folder.
		want, ok := listed(s.Files, h.Name)
		switch {
		case !ok:
			return fmt.Errorf("%w: its archive holds %q", ErrRefused, h.Name)
		case taken[h.Name]:
			return fmt.Errorf("%w: its archive holds %s twice", ErrRefused, h.Name)
		case h.Typeflag != tar.TypeReg:
			return fmt.Errorf("%w: %s is no regular file", ErrRefused, h.Name)
		case h.Size != want.Size || fmt.Sprintf("%04o", h.Mode) != want.Mode:
			return fmt.Errorf("%w: %s has %d bytes and mode %04o", ErrRefused, h.Name, h.Size, h.Mode)
		}
		taken[h.Name] = true
		if err := write(filepath.Join(dir, h.Name), files, os.FileMode(h.Mode).Perm()); err != nil { //nolint:gosec // held to the manifest's above
			return err
		}
	}
	for _, f := range s.Files {
		if !taken[f.Path] {
			return fmt.Errorf("%w: its archive holds no %s", ErrRefused, f.Path)
		}
	}
	for name, content := range map[string][]byte{versions.ManifestName: s.raw, versions.SignatureName: s.signatures} {
		if err := write(filepath.Join(dir, name), bytes.NewReader(content), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// write makes a new file, on the disk before it returns.
func write(path string, from io.Reader, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // a listed name in the version's folder
	if err != nil {
		return written(err)
	}
	to := &disk{f: f}
	_, err = io.Copy(to, from)
	switch {
	case to.err != nil:
		err = written(to.err)
	case err != nil:
		err = fmt.Errorf("%w: %w", ErrRefused, err)
	default:
		// The umask would take from the mode the manifest names.
		err = written(errors.Join(f.Chmod(mode), f.Sync()))
	}
	return errors.Join(err, written(f.Close()))
}
