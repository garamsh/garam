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

// TurnOff writes the entry of each Bot of identities, making the folders above them. Where one fails,
// the entries this call made are removed; where the call is cut short, those written stay, which are
// of Bots the call named and no others. It fails where a folder is not root's alone, since Off takes
// no entry below one.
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

			return fmt.Errorf("turn off the isolation of %s: %w", identity, errors.Join(err, syncFolder(dir)))
		}
		if errors.Is(before, fs.ErrNotExist) {
			made = append(made, path)
		}
	}

	return syncFolder(dir)
}

// TurnOn removes the entry of each Bot of identities, and writes nothing. One that has none is as
// asked.
func (e Entries) TurnOn(identities []string) error {
	if err := canonical(identities); err != nil {
		return err
	}
	dir := filepath.Join(e.dir, strconv.Itoa(e.user))
	var failed []error
	for _, identity := range identities {
		err := os.Remove(filepath.Join(dir, identity))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = append(failed, fmt.Errorf("turn on the isolation of %s: %w", identity, err))
		}
	}

	if err := syncFolder(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		failed = append(failed, err)
	}

	return errors.Join(failed...)
}

// syncFolder has what was renamed into dir, or removed from it, stay so through a loss of power.
func syncFolder(dir string) error {
	folder, err := os.Open(dir) //nolint:gosec // G304: the folder of the entries
	if err != nil {
		return fmt.Errorf("open %s to sync it: %w", dir, err)
	}

	return errors.Join(folder.Sync(), folder.Close())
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
		if err := e.readable(at); err != nil {
			return "", err
		}
	}

	return dir, nil
}

// readable opens at, a folder that root alone writes, to the daemon, which is not root, where it is
// one of the entries' own: from the one that holds Dir down. One above those is the system's, and is
// left as it is.
func (e Entries) readable(at string) error {
	info, err := os.Stat(at)
	if err != nil {
		return fmt.Errorf("read %s: %w", at, err)
	}
	if info.Mode().Perm()&0o005 == 0o005 {
		return nil
	}
	if at != filepath.Dir(e.dir) && !strings.HasPrefix(at, filepath.Dir(e.dir)+string(filepath.Separator)) {
		return fmt.Errorf("the daemon cannot read %s", at)
	}
	if err := os.Chmod(at, 0o755); err != nil { //nolint:gosec // G302: root writes it, and all read it
		return fmt.Errorf("open %s to be read: %w", at, err)
	}

	return nil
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
