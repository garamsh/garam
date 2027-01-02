// Package conversationfolder says where a body keeps each conversation, and which one is open: what the
// adapter writes and the programs beside it read (ADR 0160 decisions 5 and 6).
package conversationfolder

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"golang.org/x/sys/unix"
)

const (
	// Parent is the folder of the conversations' in the body's.
	Parent = "conversations"
	// Hold is the folder in the body's whose one file names the open conversation. Of a body's containers
	// the adapter's alone can write there.
	Hold = "hold"
	// currentName is the file that names the open conversation.
	currentName = "current"
	// most is the most bytes that file is read for: one more than a name has.
	most = int64(len(Parent) + 1 + sha256.Size*2 + 1)
)

// ErrName is a name that is no conversation's folder's in the one form.
var ErrName = errors.New("this is not the name of a conversation's folder")

var form = regexp.MustCompile(`^` + Parent + `/[0-9a-f]{64}$`)

// Of is the name of the folder of the conversation garam calls by name, which the folder does not show.
func Of(name string) string {
	sum := sha256.Sum256([]byte(name))

	return Parent + "/" + hex.EncodeToString(sum[:])
}

// Current is the folder that is open in body, "" where none is. ErrName says that what is there is no
// folder's name.
func Current(body string) (string, error) {
	file, err := os.Open(filepath.Join(body, Hold, currentName))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	raw, err := io.ReadAll(io.LimitReader(file, most))
	if err != nil {
		return "", err
	}
	if len(raw) == 0 {
		return "", nil
	}
	if !form.Match(raw) {
		return "", fmt.Errorf("%s: %w", currentName, ErrName)
	}

	return string(raw), nil
}

// SetCurrent names folder as the open one of body, and none where it is "", on the disk. A reader sees the
// name before or this one, whole.
func SetCurrent(body, folder string) error {
	if folder != "" && !form.MatchString(folder) {
		return ErrName
	}
	hold := filepath.Join(body, Hold)
	if err := os.MkdirAll(hold, 0o700); err != nil {
		return err
	}

	return Replace(filepath.Join(hold, currentName), []byte(folder))
}

// Replace puts content in the place of the file at path, and returns once it is on the disk. A reader sees
// what was there or this, whole.
func Replace(path string, content []byte) error {
	next := path + ".next"
	file, err := os.OpenFile(next, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	if err := os.Rename(next, path); err != nil {
		return err
	}

	return SyncFolder(filepath.Dir(path))
}

// SyncFolder returns once what was made, renamed and removed in the folder at path is on the disk.
func SyncFolder(path string) error {
	folder, err := os.Open(path)
	if err != nil {
		return err
	}

	return errors.Join(folder.Sync(), folder.Close())
}

// IsName is whether name is a folder's in the one form.
func IsName(name string) bool { return form.MatchString(name) }

// Check answers the path of folder in body, and an error where its name has another form, or a step of it
// is no folder or a link.
func Check(body, folder string) (string, error) {
	if !form.MatchString(folder) {
		return "", ErrName
	}
	root, err := unix.Open(body, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", fmt.Errorf("open the body's folder: %w", err)
	}
	defer func() { _ = unix.Close(root) }()
	found, err := unix.Openat2(root, folder, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_BENEATH,
	})
	if err != nil {
		return "", fmt.Errorf("open the conversation's folder: %w", err)
	}
	_ = unix.Close(found)

	return filepath.Join(body, folder), nil
}
