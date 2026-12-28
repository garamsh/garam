package isolation

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// turnedOff is what TurnOff writes.
const turnedOff = `{"version":1,"isolation":"off"}` + "\n"

// TurnOff writes the entry of each Bot of identities, making the folders above them. Either every
// entry is written or none this call made is left. It fails where a folder is not root's alone, since
// Off takes no entry below one.
func (e Entries) TurnOff(identities []string) error {
	if err := canonical(identities); err != nil {
		return err
	}
	dir, err := e.folder()
	if err != nil {
		return err
	}
	var made []string
	for _, identity := range identities {
		path := filepath.Join(dir, identity)
		_, before := os.Lstat(path)
		if err := put(dir, path); err != nil {
			for _, p := range made {
				err = errors.Join(err, os.Remove(p))
			}

			return fmt.Errorf("turn off the isolation of %s: %w", identity, err)
		}
		if errors.Is(before, fs.ErrNotExist) {
			made = append(made, path)
		}
	}

	return nil
}

// TurnOn removes the entry of each Bot of identities, and writes nothing. One that has none is as
// asked.
func (e Entries) TurnOn(identities []string) error {
	if err := canonical(identities); err != nil {
		return err
	}
	var failed []error
	for _, identity := range identities {
		err := os.Remove(filepath.Join(e.dir, strconv.Itoa(e.user), identity))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = append(failed, fmt.Errorf("turn on the isolation of %s: %w", identity, err))
		}
	}

	return errors.Join(failed...)
}

// canonical fails for an identity that is not a UUID in the form the daemon gives, which is also
// what keeps one from naming a path.
func canonical(identities []string) error {
	for _, identity := range identities {
		if id, err := uuid.Parse(identity); err != nil || id.String() != identity {
			return fmt.Errorf("%q is no Bot's identity", identity)
		}
	}

	return nil
}

// folder is the account's folder, made where it is not there, with each folder from top down to it
// seen to be root's alone.
func (e Entries) folder() (string, error) {
	dir := filepath.Join(e.dir, strconv.Itoa(e.user))
	rest, err := filepath.Rel(e.top, dir)
	if err != nil {
		return "", fmt.Errorf("find the folder of the entries: %w", err)
	}
	at := e.top
	for _, part := range append([]string{""}, strings.Split(rest, string(filepath.Separator))...) {
		at = filepath.Join(at, part)
		switch err := os.Mkdir(at, 0o755); {
		case err == nil:
			// Whatever the umask took is given back: the daemon, which is not root, reads here.
			if err := os.Chmod(at, 0o755); err != nil { //nolint:gosec // G302: root writes it, and all read it
				return "", fmt.Errorf("open %s to be read: %w", at, err)
			}
		case !errors.Is(err, fs.ErrExist):
			return "", fmt.Errorf("make %s: %w", at, err)
		}
		if !e.rootsAlone(at, fs.ModeDir) {
			return "", fmt.Errorf("%s is not a folder that root alone writes", at)
		}
	}

	return dir, nil
}

// put puts an entry at path whole, so that no reader finds a part of one.
func put(dir, path string) (err error) {
	file, err := os.CreateTemp(dir, ".new-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(file.Name()))
		}
	}()
	_, werr := file.WriteString(turnedOff)
	if err := errors.Join(werr, file.Chmod(0o644), file.Sync(), file.Close()); err != nil {
		return err
	}

	return os.Rename(file.Name(), path)
}
