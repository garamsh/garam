// Package install is what root does where a version needs a newer
// system part than the package installed (ADR-0395): it takes a package
// of garam's from an app and hands it to the PC's package manager. The
// app runs as the person, so nothing it says is believed.
// desktop-update.md §Packages and the system part is what it holds to.
package install

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/versions"
)

// Why nothing is installed.
var (
	// ErrOff is a PC whose administrator turned updates in the app off.
	ErrOff = errorx.New(errorx.KindPermissionDenied, "updates in the app are off on this PC")
	// ErrNoManager is a PC on which no package manager installed garam.
	ErrNoManager = errorx.New(errorx.KindFailedPrecondition, "no package manager of this PC installed garam")
	// ErrNotNewer is a package that is not above the one installed.
	ErrNotNewer = errorx.New(errorx.KindFailedPrecondition, "the package is not newer than the one installed")
	// ErrPackage is a file that is not the package its release lists.
	ErrPackage = errorx.New(errorx.KindDataLoss, "it is not the package the release lists")
)

const (
	name = "garam"
	// copies begins the name of a folder a package is copied into.
	copies = "install-"
)

// Places are the files and folders the helper goes by. Each is root's.
type Places struct {
	// Package is where the installed version lies.
	Package string
	// Keys is the file of the packages key, and Conf the administrator's.
	Keys, Conf string
	// Copies is where the package is copied to.
	Copies string
}

// SystemPlaces are those of an installed garam.
func SystemPlaces() Places {
	return Places{Package: "/usr/lib/garam", Keys: versions.KeysPath, Conf: versions.ConfPath, Copies: "/var/lib/garam"}
}

// Run runs a program and answers what it wrote to its output.
type Run func(ctx context.Context, program string, args ...string) ([]byte, error)

// Installer installs packages of garam.
type Installer struct {
	places Places
	run    Run
	now    func() time.Time
}

// New returns the Installer of a PC.
func New(places Places, run Run, now func() time.Time) *Installer {
	return &Installer{places: places, run: run, now: now}
}

// Exec is the Run of the PC's own programs, with nothing of the
// caller's environment. A signal that ends the helper leaves a package
// manager at its work.
func Exec(ctx context.Context, program string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, program, args...) //nolint:gosec // a package manager, with arguments made here
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C.UTF-8", "HOME=/root", "DEBIAN_FRONTEND=noninteractive"}
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var out, problem bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &problem
	err := cmd.Run()
	if err != nil {
		said := strings.TrimSpace(out.String() + problem.String())
		err = fmt.Errorf("%s: %w: %s", program, err, said[max(0, len(said)-2000):])
	}
	return out.Bytes(), err
}

// Format answers the format of the package that is installed. A PC can
// hold a second package manager, which knows nothing of garam.
func (i *Installer) Format(ctx context.Context) (string, error) {
	for _, m := range managers {
		if out, err := i.run(ctx, m.asks[0], m.asks[1:]...); err == nil && strings.TrimSpace(string(out)) == m.says {
			return m.format, nil
		}
	}
	return "", ErrNoManager
}

// Install installs the package that from holds as versions.Handed says,
// and answers its version.
func (i *Installer) Install(ctx context.Context, from io.Reader) (string, error) {
	if !versions.Allowed(i.places.Conf) {
		return "", ErrOff
	}
	handed, content, err := versions.ReadHanded(from)
	if err != nil {
		return "", err
	}
	unlock, err := i.alone()
	if err != nil {
		return "", err
	}
	defer unlock()
	release, err := i.release(handed)
	if err != nil {
		return "", err
	}
	format, err := i.Format(ctx)
	if err != nil {
		return "", err
	}
	listed, err := release.Of(format)
	if err != nil {
		return "", err
	}
	dir, err := i.folder()
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, listed.Name)
	if err := copied(path, content, listed); err != nil {
		return "", err
	}
	m := managerOf(format)
	if err := i.isGaram(ctx, m, path); err != nil {
		return "", err
	}
	if _, err := i.run(ctx, m.installs[0], append(m.installs[1:], path)...); err != nil {
		return "", errorx.Wrap(err, "install the package", errorx.KindUnavailable)
	}
	installed, err := versions.ReadManifest(i.places.Package)
	if err != nil {
		return "", errorx.Wrap(err, "read the version installed")
	}
	if installed.Version != release.Version {
		return "", errorx.New(errorx.KindUnavailable, "the package manager left "+installed.Version+" installed")
	}
	return release.Version, nil
}

// release reads the `packages.json` that was handed, held to the
// packages key as it is now and to the version installed.
func (i *Installer) release(handed versions.Handed) (versions.Packages, error) {
	keys, err := versions.ReadKeys(i.places.Keys)
	if err != nil {
		return versions.Packages{}, err
	}
	if err := versions.CheckNew(handed.Statement, handed.Signatures, keys, i.now()); err != nil {
		return versions.Packages{}, err
	}
	release, err := versions.ParsePackages(handed.Statement)
	if err != nil {
		return versions.Packages{}, err
	}
	installed, err := versions.ReadManifest(i.places.Package)
	if err != nil {
		return versions.Packages{}, errorx.Wrap(err, "read the version installed")
	}
	if versions.Compare(release.Version, installed.Version) <= 0 {
		return versions.Packages{}, fmt.Errorf("%w: %s, and %s is installed", ErrNotNewer, release.Version, installed.Version)
	}
	return release, nil
}

// alone waits for another install to end: one that was checked against
// the version before it would put an older package over a newer one.
func (i *Installer) alone() (unlock func(), err error) {
	// systemd-tmpfiles makes the folder (garam.conf).
	info, err := os.Lstat(i.places.Copies)
	if err != nil {
		return nil, errorx.Wrap(err, "read the folder to copy into", errorx.KindFailedPrecondition)
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || int(owner.Uid) != os.Geteuid() || info.Mode().Perm()&0o022 != 0 {
		return nil, errorx.New(errorx.KindFailedPrecondition, i.places.Copies+" is a folder others can write")
	}
	// Whoever can open a file can hold its lock, so it is root's to read.
	f, err := os.OpenFile(filepath.Join(i.places.Copies, "install.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil { //nolint:gosec // a descriptor fits
		return nil, errors.Join(err, f.Close())
	}
	return func() { _ = f.Close() }, nil
}

// folder makes a folder that root alone writes and reads, and takes
// away those a loss of power left.
func (i *Installer) folder() (string, error) {
	left, err := filepath.Glob(filepath.Join(i.places.Copies, copies+"*"))
	if err != nil {
		return "", err
	}
	for _, one := range left {
		if err := os.RemoveAll(one); err != nil {
			return "", err
		}
	}
	return os.MkdirTemp(i.places.Copies, copies)
}

// copyTime is how long a package may take to be read. The app hands a
// file that lies on the PC, and no other install goes on meanwhile.
var copyTime = 2 * time.Minute

// copied is copyOf for copyTime at most. A read that hangs ends with
// the helper.
func copied(path string, from io.Reader, listed versions.Package) error {
	done := make(chan error, 1)
	go func() { done <- copyOf(path, from, listed) }()
	select {
	case err := <-done:
		return err
	case <-time.After(copyTime):
		return fmt.Errorf("%w: it did not come within %s", ErrPackage, copyTime)
	}
}

// copyOf copies a package to path, and holds the copy to what is
// listed.
func copyOf(path string, from io.Reader, listed versions.Package) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // in a folder made here, by a signed base name
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(from, listed.Size+1))
	if err := errors.Join(err, f.Close()); err != nil {
		return errorx.Wrap(err, "copy the package")
	}
	if n != listed.Size {
		return fmt.Errorf("%w: it is of another size than %d bytes", ErrPackage, listed.Size)
	}
	if hex.EncodeToString(h.Sum(nil)) != listed.SHA256 {
		return fmt.Errorf("%w: it has another SHA-256", ErrPackage)
	}
	return nil
}

// isGaram holds a package to the name and the architecture that it says
// itself.
func (i *Installer) isGaram(ctx context.Context, m manager, path string) error {
	out, err := i.run(ctx, m.reads[0], append(m.reads[1:], append([]string{path}, m.then...)...)...)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrPackage, err)
	}
	if got := m.nameAndArch(string(out)); got != [2]string{name, m.arch} {
		return fmt.Errorf("%w: it is the package %q for %q", ErrPackage, got[0], got[1])
	}
	return nil
}
