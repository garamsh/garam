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
	// currentName is the file that names the open conversation.
	currentName = "current"
	// most is the most bytes that file is read for: one more than a name has.
	most = int64(len(Parent) + 1 + sha256.Size*2 + 1)
)

var form = regexp.MustCompile(`^` + Parent + `/[0-9a-f]{64}$`)

// Of is the name of the folder of the conversation garam calls by name, which the folder does not show.
func Of(name string) string {
	sum := sha256.Sum256([]byte(name))

	return Parent + "/" + hex.EncodeToString(sum[:])
}

// Current is the folder that hold names as open, "" where it names none. Anything but a name in the
// one form is an error.
func Current(hold string) (string, error) {
	file, err := os.Open(filepath.Join(hold, currentName))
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
		return "", fmt.Errorf("%s does not hold the name of a conversation's folder", currentName)
	}

	return string(raw), nil
}

// SetCurrent names folder as the open one, and none where it is "". A reader sees the name before or
// this one, whole.
func SetCurrent(hold, folder string) error {
	if folder != "" && !form.MatchString(folder) {
		return errors.New("this is not the name of a conversation's folder")
	}
	next := filepath.Join(hold, currentName+".next")
	if err := os.WriteFile(next, []byte(folder), 0o600); err != nil {
		return err
	}

	return os.Rename(next, filepath.Join(hold, currentName))
}

// Check answers the path of folder in body, and an error where its name has another form, or a step of it
// is no folder or a link.
func Check(body, folder string) (string, error) {
	if !form.MatchString(folder) {
		return "", errors.New("this is not the name of a conversation's folder")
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
