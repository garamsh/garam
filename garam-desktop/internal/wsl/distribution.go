package wsl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

var (
	// ErrNotOurs is a distribution that lacks the mark of this build on
	// this setup, which garam does not touch (ADR-0477 decision 12).
	ErrNotOurs = errors.New("garam did not make this distribution")
	// ErrExists is a name that a distribution has already.
	ErrExists = errors.New("a distribution of this name is there already")
)

// cleanLimit is how long removing a distribution that was not made whole
// may take.
const cleanLimit = time.Minute

// Distributions are those garam makes on one PC.
type Distributions struct {
	WSL Runner
	// Folder holds the disk file of each, and is the account's alone. It
	// lies outside the app's package, which Windows empties as the app is
	// removed.
	Folder string
	// Development is a build that is no release. Neither kind of build
	// touches the other's.
	Development bool
}

// DiskFolder is where the disk files of the account of home lie.
func DiskFolder(home string) string { return filepath.Join(home, ".garam", "linux") }

func (d Distributions) build() string {
	if d.Development {
		return "development"
	}
	return "release"
}

func (d Distributions) prefix() string {
	if d.Development {
		return "garam-linux-dev-"
	}
	return "garam-linux-"
}

var snapshotForm = regexp.MustCompile(`^\d{8}T\d{6}Z$`)

// ours says whether name is one that this kind of build gives.
func (d Distributions) ours(name string) bool {
	return len(name) > len(d.prefix()) && name[:len(d.prefix())] == d.prefix() && snapshotForm.MatchString(name[len(d.prefix()):])
}

// Name is that of the distribution of the system of snapshot.
func (d Distributions) Name(snapshot string) (string, error) {
	if !snapshotForm.MatchString(snapshot) {
		return "", fmt.Errorf("%q is no date of a snapshot", snapshot)
	}
	return d.prefix() + snapshot, nil
}

// folder makes the folder of the disks and answers the identity of the
// setup.
func (d Distributions) folder() (string, error) {
	if err := os.MkdirAll(d.Folder, 0o700); err != nil {
		return "", fmt.Errorf("make the folder of the disks: %w", err)
	}
	if err := private(d.Folder); err != nil {
		return "", err
	}
	return setup(d.Folder)
}

// Import makes the distribution of the system of snapshot from its tar,
// which the caller has checked against the signed list, and answers its
// name. One that was not made whole is removed again.
func (d Distributions) Import(ctx context.Context, snapshot string, system io.Reader) (string, error) {
	name, err := d.Name(snapshot)
	if err != nil {
		return "", err
	}
	id, err := d.folder()
	if err != nil {
		return "", err
	}
	names, err := registered(ctx, d.WSL)
	if err != nil {
		return "", err
	}
	if slices.Contains(names, name) {
		return "", fmt.Errorf("%w: %s", ErrExists, name)
	}
	tarred, err := marked(system, mark{Product: markProduct, Form: markForm, Build: d.build(), Setup: id})
	if err != nil {
		return "", err
	}
	defer func() { _ = tarred.Close() }()
	// A folder of its own, so that nothing that lies there already is
	// written over or removed.
	dir, err := os.MkdirTemp(d.Folder, name+"-*")
	if err != nil {
		return "", fmt.Errorf("make the folder of the disk: %w", err)
	}
	if _, err := d.WSL.Run(ctx, tarred, "--import", name, dir, "-", "--version", "2"); err != nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanLimit)
		defer cancel()
		return "", errors.Join(fmt.Errorf("import %s: %w", name, err), d.clean(ctx, name, dir))
	}
	return name, nil
}

// clean removes what an import of name into dir left.
func (d Distributions) clean(ctx context.Context, name, dir string) error {
	names, err := registered(ctx, d.WSL)
	if err != nil {
		return err
	}
	if slices.Contains(names, name) {
		if err := d.Remove(ctx, name); err != nil {
			return err
		}
	}
	return os.RemoveAll(dir)
}

// made says whether name holds the mark of this build on this setup, in a
// file that root alone writes. It starts the distribution.
func (d Distributions) made(ctx context.Context, name, id string) (bool, error) {
	// No quotation mark, which wsl.exe would read for itself.
	const file = "/" + markFile
	out, err := d.WSL.Run(ctx, nil, "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-c",
		"if test -f "+file+" && test ! -L "+file+" && test $(stat -c %u:%a "+file+") = 0:644; then cat "+file+"; fi")
	if err != nil {
		return false, fmt.Errorf("read the mark of %s: %w", name, err)
	}
	var m mark
	if json.Unmarshal(out, &m) != nil {
		return false, nil
	}
	return m == mark{Product: markProduct, Form: markForm, Build: d.build(), Setup: id}, nil
}

// Made answers the names of the distributions that garam made here. With an
// error it answers those it could read.
func (d Distributions) Made(ctx context.Context) ([]string, error) {
	id, err := d.folder()
	if err != nil {
		return nil, err
	}
	names, err := registered(ctx, d.WSL)
	if err != nil {
		return nil, err
	}
	var made []string
	var failed error
	for _, name := range names {
		if !d.ours(name) {
			continue
		}
		ok, err := d.made(ctx, name, id)
		failed = errors.Join(failed, err)
		if ok {
			made = append(made, name)
		}
	}
	return made, failed
}

// Remove unregisters name, which removes its disk with all that is in it.
// It refuses one that garam did not make.
func (d Distributions) Remove(ctx context.Context, name string) error {
	if !d.ours(name) {
		return fmt.Errorf("%w: %s", ErrNotOurs, name)
	}
	id, err := d.folder()
	if err != nil {
		return err
	}
	ok, err := d.made(ctx, name, id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotOurs, name)
	}
	if _, err := d.WSL.Run(ctx, nil, "--unregister", name); err != nil {
		return fmt.Errorf("unregister %s: %w", name, err)
	}
	return nil
}
