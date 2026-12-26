package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/garamsh/garam/lib/versions"
)

// Helper is the program that root runs to install a package
// (garam-launch's cmd/garam-install), under the package's polkit
// action.
const Helper = "/usr/lib/garam/garam-install"

// handed is the file a package lies in on the PC, just as the helper
// reads it.
const handed = "handed"

// action is what the package's policy names the helper's install.
const action = "sh.garam.update"

// pkcheckNever is pkcheck's answer for an action that is not authorized
// and that no password would authorize (pkcheck(1)).
const pkcheckNever = 1

// pkexec answers so where the dialog was dismissed, and where no
// administrator could be asked (pkexec(1)).
const (
	pkexecDismissed     = 126
	pkexecNotAuthorized = 127
)

// BringPackage has the package of version lie whole in the PC's folder,
// for InstallPackage. It answers ErrSystemPart where this PC cannot
// install one from the app.
func (u *Updater) BringPackage(ctx context.Context, pc PC, version string) error {
	if _, err := exec.LookPath("pkexec"); err != nil {
		return fmt.Errorf("%w: %w", ErrSystemPart, err)
	}
	if err := mayAsk(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrSystemPart, err)
	}
	format, err := exec.CommandContext(ctx, u.helper, "format").Output() //nolint:gosec // the package's own
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSystemPart, err)
	}
	keys, err := versions.ReadKeys(u.keys)
	if err != nil {
		return err
	}
	raw, signatures, err := u.statement(ctx, version, versions.PackagesName, versions.PackagesSignatureName, keys)
	if err != nil {
		return err
	}
	release, err := versions.ParsePackages(raw)
	if err == nil && release.Version != version {
		err = fmt.Errorf("%s was asked for and it is %s", version, release.Version)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	listed, err := release.Of(strings.TrimSpace(string(format)))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSystemPart, err)
	}
	unlock, err := alone(pc.Folder)
	if err != nil {
		return err
	}
	defer unlock()
	return u.fetchPackage(ctx, pc.Folder, version, listed, versions.Handed{Statement: raw, Signatures: signatures})
}

// mayAsk fails where polkit would let nobody install from this session,
// even with a password: the package's policy has it so for one that is
// not at the PC's own screen.
func mayAsk(ctx context.Context) error {
	err := exec.CommandContext(ctx, "pkcheck", "--action-id", action, "--process", strconv.Itoa(os.Getpid())).Run() //nolint:gosec // this process's number
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == pkcheckNever {
		return errors.New("polkit installs no package from this session")
	}
	// It answers otherwise where a password is needed. pkexec decides
	// where there is no pkcheck.
	return nil
}

func (u *Updater) fetchPackage(ctx context.Context, folder, version string, listed versions.Package, h versions.Handed) error {
	dir := filepath.Join(folder, versions.Coming+version)
	if err := forget(folder, dir); err != nil {
		return err
	}
	if lies(filepath.Join(dir, handed), listed, h) {
		return nil
	}
	if err := u.room(folder, []versions.File{{Path: listed.Name, Size: listed.Size}}); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return written(err)
	}
	path := filepath.Join(dir, "package")
	err := u.download(ctx, version, listed.Archive, path)
	if err == nil {
		err = hand(path, filepath.Join(dir, handed), h)
	}
	if err != nil && (errors.Is(err, ErrDownload) || ctx.Err() != nil) {
		// What came is where the next try goes on from.
		return err
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(dir))
	}
	return written(os.Remove(path))
}

// lies says whether a file holds h and the package that is listed.
func lies(path string, listed versions.Package, h versions.Handed) bool {
	f, err := os.Open(path) //nolint:gosec // in the folder of versions
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	found, content, err := versions.ReadHanded(f)
	if err != nil || !bytes.Equal(found.Statement, h.Statement) || !bytes.Equal(found.Signatures, h.Signatures) {
		return false
	}
	sum := sha256.New()
	_, err = io.Copy(sum, content)
	return err == nil && hex.EncodeToString(sum.Sum(nil)) == listed.SHA256
}

// hand writes what the helper reads: h, and the package at path.
func hand(path, to string, h versions.Handed) error {
	from, err := os.Open(path) //nolint:gosec // in the folder of versions
	if err != nil {
		return written(err)
	}
	defer func() { _ = from.Close() }()
	making := to + ".new"
	f, err := os.OpenFile(making, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // in the folder of versions
	if err != nil {
		return written(err)
	}
	err = h.Write(f)
	if err == nil {
		_, err = io.Copy(f, from)
	}
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return written(err)
	}
	return written(os.Rename(making, to))
}

// InstallPackage has root install the package that BringPackage
// brought, for which an administrator is asked for their password.
func (u *Updater) InstallPackage(ctx context.Context, pc PC, version string) error {
	if !versions.Valid(version) {
		return fmt.Errorf("%w: %q is no version", ErrRefused, version)
	}
	dir := filepath.Join(pc.Folder, versions.Coming+version)
	f, err := os.Open(filepath.Join(dir, handed)) //nolint:gosec // in the folder of versions
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInstall, err)
	}
	defer func() { _ = f.Close() }()
	var said bytes.Buffer
	cmd := exec.CommandContext(ctx, "pkexec", u.helper, "install") //nolint:gosec // the package's own
	cmd.Stdin, cmd.Stderr = f, &said
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		if err := os.RemoveAll(dir); err != nil {
			slog.WarnContext(ctx, "the package that was installed stays in the folder of versions", "error", err)
		}
		return nil
	case errors.As(err, &exit) && (exit.ExitCode() == pkexecDismissed || exit.ExitCode() == pkexecNotAuthorized):
		return ErrPassword
	}
	return fmt.Errorf("%w: %w: %.2000s", ErrInstall, err, strings.TrimSpace(said.String()))
}
