package hostworkspace

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// placeLogin writes the files into the folder rel below root, 0700 and 0600, where root is a folder
// the provider made and rel is a path of the workspace's own tree, which its process changes while
// the daemon works. Every step is relative to a descriptor of the folder before it, opened without
// following a link, so a path the workspace swaps for a link between two steps is never followed: a
// link or a file in the place of a folder on the way is removed as itself and made a folder, a link
// at a file's name is replaced by the new file, and nothing a link points at is read, made or
// removed. A folder at a file's name is refused rather than removed.
func placeLogin(root, rel string, files map[string][]byte) error {
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", root, err)
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		next, err := descend(fd, part)
		_ = unix.Close(fd)
		if err != nil {
			return fmt.Errorf("open %s: %w", part, err)
		}
		fd = next
	}
	defer unix.Close(fd)
	for name, raw := range files {
		if err := putAt(fd, name, raw); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}

	return nil
}

// descend opens the folder name of the folder parent, making it where it is not there and replacing
// a link or a file that stands in its place.
func descend(parent int, name string) (int, error) {
	const flags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	for range 3 {
		fd, err := unix.Openat(parent, name, flags, 0)
		switch {
		case err == nil:
			return fd, nil
		case errors.Is(err, unix.ENOENT):
		case errors.Is(err, unix.ELOOP), errors.Is(err, unix.ENOTDIR):
			// unlinkat names the entry itself: a link is removed, and what it points at is not touched.
			if err := unix.Unlinkat(parent, name, 0); err != nil && !errors.Is(err, unix.ENOENT) {
				return -1, err
			}
		default:
			return -1, err
		}
		if err := unix.Mkdirat(parent, name, 0o700); err != nil && !errors.Is(err, unix.EEXIST) {
			return -1, err
		}
	}

	return -1, errors.New("the folder changed while it was opened")
}

// putAt writes one file of the folder dir: to a name of its own made with O_EXCL and no link
// followed, then renamed over name, which replaces a link at name as itself.
func putAt(dir int, name string, raw []byte) error {
	var nonce [6]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	tmp := "." + name + "." + hex.EncodeToString(nonce[:])
	fd, err := unix.Openat(dir, tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return err
	}
	for off := 0; off < len(raw); {
		n, err := unix.Write(fd, raw[off:])
		if err != nil {
			_ = unix.Close(fd)
			_ = unix.Unlinkat(dir, tmp, 0)
			return err
		}
		off += n
	}
	if err := unix.Close(fd); err != nil {
		_ = unix.Unlinkat(dir, tmp, 0)
		return err
	}
	if err := unix.Renameat(dir, tmp, dir, name); err != nil {
		_ = unix.Unlinkat(dir, tmp, 0)
		return err
	}

	return nil
}
