package wsl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	// ErrNotOurs is a distribution that lacks the mark of this build on
	// this setup, which garam does not touch (ADR-0477 decision 12).
	ErrNotOurs = errors.New("garam did not make this distribution")
	// ErrExists is a name that a distribution has already.
	ErrExists = errors.New("a distribution of this name is there already")
	// ErrNotBroken is a distribution that did not start for a reason that
	// may pass, or that is not known to be its own.
	ErrNotBroken = errors.New("nothing says that the distribution itself is broken")
	// ErrDiskLeft is a disk file that stayed after its registration went.
	ErrDiskLeft = errors.New("a disk of garam's Linux is still there")
)

// Loss is what goes with a distribution, which a screen says before a person
// decides.
type Loss string

const (
	// LostWork is the bots' folders and histories, with the work that was
	// not sent on.
	LostWork Loss = "work"
	// LostSignIns is the engines' sign-ins.
	LostSignIns Loss = "sign-ins"
)

// diskFile is the file that WSL keeps a distribution's disk in.
const diskFile = "ext4.vhdx"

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
	// Locations answers the folder that each registration of name has its
	// disk file in, as Windows records it. Without it RemoveBroken removes
	// nothing.
	Locations func(name string) ([]string, error)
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

// Snapshot is the date of the system that name was made of, and false where
// name is none that garam gives.
func (d Distributions) Snapshot(name string) (string, bool) {
	if !d.ours(name) {
		return "", false
	}
	return name[len(d.prefix()):], true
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
		// One that an import of this setup did not come to the end of, as
		// where its holder was killed, holds nothing of the person's.
		m, whole, err := d.read(ctx, name)
		if err != nil {
			return "", err
		}
		if whole || m != d.mineBy(id) {
			return "", fmt.Errorf("%w: %s", ErrExists, name)
		}
		if err := d.unregister(ctx, name); err != nil {
			return "", err
		}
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
	limited, cancel := context.WithTimeout(ctx, importLimit)
	defer cancel()
	if _, err := d.WSL.Run(limited, tarred, "--import", name, dir, "-", "--version", "2"); err != nil {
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
		// The folder of a disk that stayed is removed below.
		if err := d.Remove(ctx, name); err != nil && !errors.Is(err, ErrDiskLeft) {
			return err
		}
	}
	return os.RemoveAll(dir)
}

// read is the mark of name, in a file that root alone writes, and whether
// the import that wrote it came to its end. A distribution with no such file
// has the zero mark. It starts the distribution.
func (d Distributions) read(ctx context.Context, name string) (m mark, whole bool, err error) {
	// No quotation mark, which wsl.exe would read for itself.
	const file, last = "/" + markFile, "/" + wholeFile
	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()
	out, err := d.WSL.Run(ctx, nil, "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-c",
		"if test -f "+file+" && test ! -L "+file+" && test $(stat -c %u:%a "+file+") = 0:644; then cat "+file+"; if test -f "+last+"; then echo; echo "+wholeSaid+"; fi; fi")
	if err != nil {
		return mark{}, false, fmt.Errorf("read the mark of %s: %w", name, err)
	}
	said, whole := bytes.CutSuffix(out, []byte("\n"+wholeSaid+"\n"))
	if json.Unmarshal(said, &m) != nil {
		return mark{}, false, nil
	}
	return m, whole, nil
}

// mineBy is the mark of this build on the setup of id.
func (d Distributions) mineBy(id string) mark {
	return mark{Product: markProduct, Form: markForm, Build: d.build(), Setup: id}
}

// made says whether name holds the mark of this build on this setup, whether
// or not it was imported to the end: garam made it either way.
func (d Distributions) made(ctx context.Context, name, id string) (bool, error) {
	m, _, err := d.read(ctx, name)
	return err == nil && m == d.mineBy(id), err
}

// ErrOtherSetup is a distribution in the folder of the disks whose mark is of
// another setup, as after the file of the setup's identity was lost.
var ErrOtherSetup = errors.New("a Linux of garam's is of another setup")

// ofAnotherSetup says whether name, with the mark m, is a distribution of
// this build whose disk is here and that another identity of this setup
// marked.
func (d Distributions) ofAnotherSetup(name, id string, m mark) (bool, error) {
	other := d.mineBy(m.Setup)
	if d.Locations == nil || m != other || m.Setup == id {
		return false, nil
	}
	at, err := d.Locations(name)
	if err != nil {
		return false, fmt.Errorf("find where %s is registered: %w", name, err)
	}
	return len(at) == 1 && d.holds(name, at[0]), nil
}

// Made answers the names of the distributions that garam made here and
// imported to the end. With an error it answers those it could read. One of
// another setup with its disk here is an error: it may hold the work, and
// another made beside it would take its place.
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
		m, whole, err := d.read(ctx, name)
		failed = errors.Join(failed, err)
		switch {
		case err != nil:
		case m == d.mineBy(id):
			if whole {
				made = append(made, name)
			}
		default:
			other, err := d.ofAnotherSetup(name, id, m)
			failed = errors.Join(failed, err)
			if other {
				failed = errors.Join(failed, fmt.Errorf("%w: %s", ErrOtherSetup, name))
			}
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
	return d.unregister(ctx, name)
}

// Broken says what RemoveBroken would take with name, and removes nothing.
// It is for a distribution too broken to start, so that its mark cannot be
// read: its name is one this kind of build gives, Windows has it registered
// once, with its disk in a folder that an import of that name made here, and
// the failure is one of the distribution itself. A mark that can be read
// decides as in Remove.
func (d Distributions) Broken(ctx context.Context, name string) ([]Loss, error) {
	_, losses, err := d.inspect(ctx, name)
	return losses, err
}

// RemoveBroken removes what [Distributions.Broken] allows, and answers what
// went with it. It is for a person's own word alone.
func (d Distributions) RemoveBroken(ctx context.Context, name string) ([]Loss, error) {
	there, losses, err := d.inspect(ctx, name)
	if err != nil {
		return nil, err
	}
	if !there {
		return nil, d.sweep(name)
	}
	if err := d.unregister(ctx, name); err != nil {
		return nil, err
	}
	return losses, nil
}

// inspect says whether name is registered, and what removing it would take.
func (d Distributions) inspect(ctx context.Context, name string) (bool, []Loss, error) {
	if !d.ours(name) {
		return false, nil, fmt.Errorf("%w: %s", ErrNotOurs, name)
	}
	id, err := d.folder()
	if err != nil {
		return false, nil, err
	}
	names, err := registered(ctx, d.WSL)
	if err != nil {
		return false, nil, err
	}
	if !slices.Contains(names, name) {
		return false, nil, nil
	}
	all := []Loss{LostWork, LostSignIns}
	ok, unread := d.made(ctx, name, id)
	if unread == nil {
		if !ok {
			return false, nil, fmt.Errorf("%w: %s", ErrNotOurs, name)
		}
		return true, all, nil
	}
	if err := ctx.Err(); err != nil {
		return false, nil, err
	}
	if d.Locations == nil {
		return false, nil, unread
	}
	at, err := d.Locations(name)
	if err != nil {
		return false, nil, fmt.Errorf("find where %s is registered: %w", name, err)
	}
	if len(at) != 1 || !d.holds(name, at[0]) {
		return false, nil, fmt.Errorf("%w: %s is not registered in the folder of the disks: %w", ErrNotOurs, name, unread)
	}
	switch _, err := os.Stat(filepath.Join(plain(at[0]), diskFile)); {
	case errors.Is(err, fs.ErrNotExist):
		// A registration without its disk holds nothing.
		return true, nil, nil
	case err != nil:
		return false, nil, fmt.Errorf("look for the disk of %s: %w", name, err)
	case !ownFault(unread):
		return false, nil, fmt.Errorf("%w: %s: %w", ErrNotBroken, name, unread)
	}
	return true, all, nil
}

// faults are how a run in a distribution fails where it is the distribution
// that is broken: WSL's code for its disk, and the words of WSL's own init,
// which are not translated, for a system without its shell. A failure that
// is none of these may pass: virtualization off, too little memory, WSL
// being updated.
var faults = []string{"WSL_E_DISK_CORRUPTED", "execvpe(/bin/sh) failed: No such file or directory"}

func ownFault(err error) bool {
	var failed *Error
	return errors.As(err, &failed) && slices.ContainsFunc(faults, func(f string) bool { return strings.Contains(failed.Said, f) })
}

// plain is at without the form that Windows may record a long path in.
func plain(at string) string { return filepath.Clean(strings.TrimPrefix(at, `\\?\`)) }

// holds says whether at is a folder that an import of name made here, and
// no link to another place.
func (d Distributions) holds(name, at string) bool {
	// Windows heeds no case.
	at = plain(at)
	if !strings.EqualFold(filepath.Dir(at), filepath.Clean(d.Folder)) || !madeFor(name, filepath.Base(at)) {
		return false
	}
	info, err := os.Lstat(at)
	return errors.Is(err, fs.ErrNotExist) || err == nil && info.IsDir()
}

// madeFor says whether folder is named as one made for the disk of name.
func madeFor(name, folder string) bool {
	digits, found := strings.CutPrefix(folder, name+"-")
	return found && digits != "" && strings.Trim(digits, "0123456789") == ""
}

func (d Distributions) unregister(ctx context.Context, name string) error {
	if _, err := d.WSL.Run(ctx, nil, "--unregister", name); err != nil {
		return fmt.Errorf("unregister %s: %w", name, err)
	}
	return d.sweep(name)
}

// sweep removes the folders of the disks of name that unregistering left
// empty. One that holds anything stays, and one that holds a disk is an
// error: WSL ends with success where it could not delete it.
func (d Distributions) sweep(name string) error {
	entries, err := os.ReadDir(d.Folder)
	if err != nil {
		return fmt.Errorf("read the folder of the disks: %w", err)
	}
	var left error
	for _, e := range entries {
		if !e.IsDir() || !madeFor(name, e.Name()) {
			continue
		}
		dir := filepath.Join(d.Folder, e.Name())
		held, err := os.ReadDir(dir)
		if err != nil {
			return fmt.Errorf("read the folder of a disk: %w", err)
		}
		if slices.ContainsFunc(held, func(h os.DirEntry) bool { return h.Name() == diskFile }) {
			left = errors.Join(left, fmt.Errorf("%w: %s", ErrDiskLeft, dir))
		}
		if len(held) > 0 {
			continue
		}
		if err := os.Remove(dir); err != nil {
			return fmt.Errorf("remove the folder of a disk: %w", err)
		}
	}
	return left
}
