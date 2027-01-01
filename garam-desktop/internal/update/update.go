// Package update brings a version of garam to this PC (ADR-0395): it
// downloads what a release published, holds it to the packages key and
// to what runs, and puts it whole into the person's folder of versions.
// It turns nothing on. desktop-update.md §What is downloaded and what
// is checked is what it holds to.
package update

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/versions"
)

// Why a version is not brought. ErrBetween and ErrNone leave an older
// release to try. With the four after them the PC takes the package's
// update.
var (
	// ErrBetween is a release that what runs may not be followed by.
	ErrBetween = errorx.New(errorx.KindFailedPrecondition, "a release between has to run first")
	// ErrNone is a release that published nothing an app takes.
	ErrNone = errorx.New(errorx.KindNotFound, "the release has no update for an app")
	// ErrSystemPart needs a newer system part than the package installed.
	ErrSystemPart = errorx.New(errorx.KindFailedPrecondition, "it needs a newer system part")
	// ErrKey is signed by a key that is good no more on this PC.
	ErrKey = versions.ErrExpired
	// ErrRuns is a version that did not say what it is, and ErrBarred one
	// that the PC let nobody run from the person's folder.
	ErrRuns   = errorx.New(errorx.KindFailedPrecondition, "it does not run on this PC")
	ErrBarred = errorx.New(errorx.KindFailedPrecondition, "this PC runs no program from the person's folder")

	// ErrClock is a release that was signed later than this PC says it is.
	ErrClock = errorx.WrapWithCode(versions.ErrClock, "update.clock", "the release was signed later than this PC's date", nil)
	// ErrRefused is what no release of garam's looks like.
	ErrRefused = errorx.NewWithCode(errorx.KindDataLoss, "update.refused", "the update is not what garam released", nil)
	// ErrSpace is a disk with too little room.
	ErrSpace = errorx.NewWithCode(errorx.KindResourceExhausted, "update.space", "the disk has too little room for the update", nil)
	// ErrPassword is a package that no administrator let be installed, and
	// ErrInstall one that was not installed though one did.
	ErrPassword = errorx.NewWithCode(errorx.KindPermissionDenied, "update.password", "no administrator's password was given", nil)
	ErrInstall  = errorx.NewWithCode(errorx.KindUnavailable, "update.install", "the package was not installed", nil)
	// ErrDownload is a download that did not end. What came is kept.
	ErrDownload = errorx.NewWithCode(errorx.KindUnavailable, "update.download", "the update was not downloaded", nil)
)

// PC is what a version has to fit.
type PC struct {
	// Folder is where the person's versions lie.
	Folder string
	// Running is the version that runs, and SystemPart the number of the
	// system part installed.
	Running    versions.Manifest
	SystemPart int
}

// Updater brings versions from the releases at an address.
type Updater struct {
	releases, keys string
	client         *http.Client
	now            func() time.Time
	// free answers the bytes a person may still write to a folder's disk.
	free func(folder string) (uint64, error)
	// stall is how long a download may bring nothing.
	stall time.Duration
	// helper is root's part of a package's install.
	helper string
}

// New returns an Updater for the releases at an address, held to the
// keys in a file.
func New(releases, keys string) *Updater {
	// The archive takes what it takes, so only silence ends a download.
	return &Updater{releases: releases, keys: keys, client: &http.Client{}, now: time.Now, free: free, stall: time.Minute, helper: Helper}
}

// Bring has version lie whole in the PC's folder, and answers what its
// update.json says, also with ErrSystemPart. A version that is there
// already is checked again and not downloaded.
func (u *Updater) Bring(ctx context.Context, pc PC, version string) (versions.Manifest, error) {
	if !versions.Valid(version) {
		return versions.Manifest{}, fmt.Errorf("%w: %q is no version", ErrRefused, version)
	}
	keys, err := versions.ReadKeys(u.keys)
	if err != nil {
		return versions.Manifest{}, err
	}
	signed, err := u.manifest(ctx, version, keys)
	if err != nil {
		return versions.Manifest{}, err
	}
	if err := pc.takes(signed.Manifest); err != nil {
		return signed.Manifest, err
	}
	unlock, err := alone(pc.Folder)
	if err != nil {
		return versions.Manifest{}, err
	}
	defer unlock()
	dir := filepath.Join(pc.Folder, version)
	if _, err := versions.CheckFolder(dir, version, keys); err != nil {
		if err := u.fetch(ctx, pc.Folder, dir, signed, keys); err != nil {
			return versions.Manifest{}, err
		}
	}
	return signed.Manifest, runs(ctx, dir, version)
}

// alone makes the folder of versions and keeps every other garam from
// bringing one to it.
func alone(folder string) (unlock func(), err error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, errorx.Wrap(err, "make the folder of versions")
	}
	unlock, err = lock(filepath.Join(folder, ".lock"))
	if err != nil {
		return nil, fmt.Errorf("%w: another garam brings one: %w", ErrDownload, err)
	}
	return unlock, nil
}

// signed is a manifest with the bytes it was signed as.
type signed struct {
	versions.Manifest
	raw, signatures []byte
}

func (u *Updater) manifest(ctx context.Context, version string, keys openpgp.EntityList) (signed, error) {
	raw, signatures, err := u.statement(ctx, version, versions.ManifestName, versions.SignatureName, keys)
	if err != nil {
		return signed{}, err
	}
	s := signed{raw: raw, signatures: signatures}
	if s.Manifest, err = versions.ParseManifest(s.raw); err != nil {
		return signed{}, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	if s.Version != version {
		return signed{}, fmt.Errorf("%w: %s was asked for and it is %s", ErrRefused, version, s.Version)
	}
	name := s.Archive.Name
	if name != filepath.Base(name) || strings.HasPrefix(name, ".") || s.Archive.Size < 1 {
		return signed{}, fmt.Errorf("%w: its archive is %q of %d bytes", ErrRefused, name, s.Archive.Size)
	}
	return s, nil
}

// statement downloads a file of a release that the packages key signed,
// and its signatures.
func (u *Updater) statement(ctx context.Context, version, name, signature string, keys openpgp.EntityList) (raw, signatures []byte, err error) {
	if raw, err = u.small(ctx, version, name); err != nil {
		return nil, nil, err
	}
	if signatures, err = u.small(ctx, version, signature); err != nil {
		return nil, nil, err
	}
	if err := u.signedNow(raw, signatures, keys); err != nil {
		return nil, nil, err
	}
	return raw, signatures, nil
}

// signedNow holds what is new to the PC to keys as they are now.
func (u *Updater) signedNow(raw, signatures []byte, keys openpgp.EntityList) error {
	switch err := versions.CheckNew(raw, signatures, keys, u.now()); {
	case errors.Is(err, ErrKey):
		return err
	case errors.Is(err, versions.ErrClock):
		return fmt.Errorf("%w: %w", ErrClock, err)
	case err != nil:
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return nil
}

// takes says why the PC does not take a version, and nil where it does.
// The launcher judges again as it is turned on and at each start.
func (pc PC) takes(m versions.Manifest) error {
	runs := pc.Running
	spoken, speaks := runs.RunnerProtocols, m.RunnerProtocols
	switch {
	case versions.Compare(m.Version, runs.Version) <= 0:
		return fmt.Errorf("%w: %s is not above %s, which runs", ErrRefused, m.Version, runs.Version)
	case versions.Compare(runs.Version, m.Follows) < 0:
		return fmt.Errorf("%w: %s follows none below %s", ErrBetween, m.Version, m.Follows)
	case !m.Data.App.ReadBy(runs.Data.App), !m.Data.Daemon.ReadBy(runs.Data.Daemon):
		return fmt.Errorf("%w: %s would leave data that %s cannot read", ErrBetween, m.Version, runs.Version)
	case spoken.Newest < speaks.Oldest, spoken.Newest > speaks.Newest:
		return fmt.Errorf("%w: %s does not take over the runners of %s", ErrBetween, m.Version, runs.Version)
	case m.SystemPart > pc.SystemPart:
		return fmt.Errorf("%w: %d, and %d is installed", ErrSystemPart, m.SystemPart, pc.SystemPart)
	}
	return nil
}

// fetch downloads a version, unpacks it beside its place and moves it
// there once it is whole.
func (u *Updater) fetch(ctx context.Context, folder, dir string, s signed, keys openpgp.EntityList) error {
	making := filepath.Join(folder, versions.Coming+s.Version)
	if err := forget(folder, making); err != nil {
		return err
	}
	if err := u.room(folder, s.Files); err != nil {
		return err
	}
	if err := os.MkdirAll(making, 0o700); err != nil {
		return written(err)
	}
	archive := filepath.Join(making, "archive")
	err := u.download(ctx, s.Version, s.Archive, archive)
	if err == nil {
		whole := filepath.Join(making, "version")
		if err = unpack(archive, whole, s); err == nil {
			err = place(whole, dir, s.Version, keys)
		}
	}
	if err != nil && (errors.Is(err, ErrDownload) || ctx.Err() != nil) {
		// What came is where the next try goes on from.
		return err
	}
	return errors.Join(err, os.RemoveAll(making))
}

// forget removes what was begun of any other version.
func forget(folder, keep string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if path := filepath.Join(folder, e.Name()); strings.HasPrefix(e.Name(), versions.Coming) && path != keep {
			if err := os.RemoveAll(path); err != nil {
				return err
			}
		}
	}
	return nil
}

// room holds the disk to three times what the version takes unpacked:
// its archive, its files, and as much again for the data copied before
// its first start.
func (u *Updater) room(folder string, files []versions.File) error {
	var size uint64
	for _, f := range files {
		if f.Size > math.MaxInt32 {
			return fmt.Errorf("%w: %s has %d bytes", ErrRefused, f.Path, f.Size)
		}
		size += uint64(f.Size) //nolint:gosec // a manifest's sizes are above 0
	}
	left, err := u.free(folder)
	if err != nil {
		return errorx.Wrap(err, "read how much room the disk has")
	}
	if left < 3*size {
		return fmt.Errorf("%w: %d bytes are free and %d are asked for", ErrSpace, left, 3*size)
	}
	return nil
}

// place checks a version as the launcher does and gives it its name.
// One of that name that was damaged goes first.
func place(whole, dir, version string, keys openpgp.EntityList) error {
	if _, err := versions.CheckFolder(whole, version, keys); err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	if err := errors.Join(syncDir(whole), os.RemoveAll(dir)); err != nil {
		return written(err)
	}
	if err := os.Rename(whole, dir); err != nil {
		return written(err)
	}
	return written(syncDir(filepath.Dir(dir)))
}

func syncDir(path string) error {
	d, err := os.Open(path) //nolint:gosec // a folder of the person's versions
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// written is an error of the disk, told apart where it is full.
func written(err error) error {
	switch {
	case err == nil:
		return nil
	case full(err):
		return fmt.Errorf("%w: %w", ErrSpace, err)
	}
	return errorx.Wrap(err, "write the update")
}

// address is where the folder of a release, below the releases, has a file.
func (u *Updater) address(folder, name string) string {
	at := u.releases
	for _, part := range append(strings.Split(folder, "/"), name) {
		if part != "" {
			at += "/" + url.PathEscape(part)
		}
	}
	return at
}

// listed finds a file of a manifest by its name.
func listed(files []versions.File, name string) (versions.File, bool) {
	i := slices.IndexFunc(files, func(f versions.File) bool { return f.Path == name })
	if i < 0 {
		return versions.File{}, false
	}
	return files[i], true
}
