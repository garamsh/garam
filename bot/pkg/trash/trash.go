// Package trash moves a file or folder into the person's trash, as the freedesktop.org Trash
// specification 1.0 lays it out: the home trash for what is on its filesystem, and a trash at the
// top of another filesystem for what is there. It copies nothing: a move is a rename.
package trash

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ErrUnavailable is that a path's filesystem has no trash it can be renamed into.
var ErrUnavailable = errors.New("there is no trash for this folder")

// Available reports, as ErrUnavailable, that path cannot be moved to the trash. It tries the move
// with an empty file made beside path, since two folders of one device can still refuse a rename
// between them, as two bind mounts of one filesystem do. It makes the trash's folders where they are
// missing.
func Available(path string) error {
	b, err := binFor(path)
	if err != nil {
		return err
	}
	probe, err := emptyFile(filepath.Dir(path))
	if err != nil {
		return err
	}
	moved := filepath.Join(b.dir, "files", filepath.Base(probe))
	if err := os.Rename(probe, moved); err != nil {
		return errors.Join(fmt.Errorf("%w: %v", ErrUnavailable, err), os.Remove(probe))
	}
	if err := os.Remove(moved); err != nil {
		return err
	}
	// A move records the file too, so the records have to take one.
	record, err := emptyFile(filepath.Join(b.dir, "info"))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}

	return os.Remove(record)
}

// emptyFile makes an empty file of a name nothing has in the folder dir.
func emptyFile(dir string) (string, error) {
	f, err := os.CreateTemp(dir, ".trash-probe-*")
	if err != nil {
		return "", err
	}

	return f.Name(), f.Close()
}

// Move moves path into the trash of its filesystem, saying it was deleted at now.
func Move(path string, now time.Time) error {
	b, err := binFor(path)
	if err != nil {
		return err
	}
	original := path
	if b.top != "" {
		if original, err = filepath.Rel(b.top, path); err != nil {
			return err
		}
	}
	info := "[Trash Info]\nPath=" + (&url.URL{Path: original}).EscapedPath() +
		"\nDeletionDate=" + now.Format("2006-01-02T15:04:05") + "\n"
	base := filepath.Base(path)
	for n := 1; ; n++ {
		name := base
		if n > 1 {
			name = base + "." + strconv.Itoa(n)
		}
		record := filepath.Join(b.dir, "info", name+".trashinfo")
		// Making the record claims the name, as the specification has it.
		f, err := os.OpenFile(record, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // a name in the person's own trash
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, werr := f.WriteString(info)
		if err := errors.Join(werr, f.Close()); err != nil {
			return errors.Join(err, os.Remove(record))
		}
		target := filepath.Join(b.dir, "files", name)
		if _, err := os.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
			// A file with no record holds the name: the next one is tried.
			if err := os.Remove(record); err != nil {
				return err
			}
			continue
		}
		if err := os.Rename(path, target); err != nil {
			return errors.Join(fmt.Errorf("move %s to the trash: %w", path, err), os.Remove(record))
		}

		return nil
	}
}

// bin is a trash folder: dir holds files and info, and top is what a record's path is relative to,
// empty for the home trash, whose records name the whole path.
type bin struct {
	dir string
	top string
}

func binFor(path string) (bin, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return bin{}, fmt.Errorf("%q is not a clean absolute path", path)
	}
	// What is renamed is an entry of the folder above, so that folder's filesystem is the one.
	device, err := deviceOf(filepath.Dir(path))
	if err != nil {
		return bin{}, err
	}
	if home, err := homeTrash(); err == nil {
		if on, err := deviceOfNearest(home); err == nil && on == device {
			return made(bin{dir: home})
		}
	}
	top, err := topOf(filepath.Dir(path), device)
	if err != nil {
		return bin{}, err
	}
	uid := strconv.Itoa(os.Getuid())
	// An administrator's shared .Trash is used only where it is a folder, no link, with the sticky bit.
	shared := filepath.Join(top, ".Trash")
	if info, err := os.Lstat(shared); err == nil && info.IsDir() && info.Mode()&fs.ModeSticky != 0 {
		if b, err := made(bin{dir: filepath.Join(shared, uid), top: top}); err == nil {
			return b, nil
		}
	}

	return made(bin{dir: filepath.Join(top, ".Trash-"+uid), top: top})
}

// made is b with its folders, or ErrUnavailable where they cannot be made or are not folders of the
// account's own.
func made(b bin) (bin, error) {
	for _, dir := range []string{b.dir, filepath.Join(b.dir, "files"), filepath.Join(b.dir, "info")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return bin{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return bin{}, fmt.Errorf("%w: %s is not a folder", ErrUnavailable, dir)
		}
	}

	return b, nil
}

func homeTrash() (string, error) {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		data = filepath.Join(home, ".local", "share")
	}

	return filepath.Join(data, "Trash"), nil
}

// topOf is the highest folder above dir that is still on device.
func topOf(dir string, device uint64) (string, error) {
	for parent := filepath.Dir(dir); parent != dir; dir, parent = parent, filepath.Dir(parent) {
		on, err := deviceOf(parent)
		if err != nil {
			return "", err
		}
		if on != device {
			break
		}
	}

	return dir, nil
}

// deviceOfNearest is the device of path, or of the nearest folder above it that is there.
func deviceOfNearest(path string) (uint64, error) {
	for {
		on, err := deviceOf(path)
		if !errors.Is(err, fs.ErrNotExist) || strings.TrimRight(path, string(filepath.Separator)) == "" {
			return on, err
		}
		path = filepath.Dir(path)
	}
}

// deviceOf is the filesystem path is on, which a test makes another one.
var deviceOf = statDevice

func statDevice(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("%s: its filesystem is not known", path)
	}

	return uint64(stat.Dev), nil //nolint:unconvert,gosec // Dev is int32 on darwin
}
