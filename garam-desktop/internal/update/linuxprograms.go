package update

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ProtonMail/go-crypto/openpgp"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/versions"
)

// ErrNoPrograms is a Mac that holds no image of garam's programs that
// may start.
var ErrNoPrograms = errorx.NewWithCode(errorx.KindNotFound, "linux.programs", "garam's programs for its Linux are not on this Mac", nil)

const (
	// imageName is the image in the folder of its version.
	imageName = "programs.img"
	// lastName is the file that says of which version the image is whose
	// daemon answered last: the one image to go back to.
	lastName = "last"
)

// ErrPartly is a look that had the list of the system or of the programs
// and not both: what it had can be brought.
var ErrPartly = errors.New("one of the two lists of garam's Linux is not here")

// oldestPrograms is the oldest release whose image is gone back to: the
// first whose holder attaches one. A later app raises it past one that is
// not to run again.
const oldestPrograms = "0.1.6-dev.13"

// LinuxPrograms brings the image of garam's programs that garam's Linux
// runs them from, and checks it before each start (ADR-0501). An image
// is of one release of the app. Each lies in a folder of its version,
// beside the signed list it was taken by.
type LinuxPrograms struct {
	u           *Updater
	folder, app string
	// oldest is the oldest release that is gone back to.
	oldest string
	// keys reads the keys that a list is held to.
	keys func() (openpgp.EntityList, error)
}

// NewLinuxPrograms returns those that lie in folder and come from the
// releases at address, held to the armored keys key, for the app of
// version app. The folder is theirs alone.
func NewLinuxPrograms(address string, key []byte, folder, app string) *LinuxPrograms {
	s := NewLinuxSystems(address, key, folder, app)
	return &LinuxPrograms{u: s.u, folder: folder, app: app, oldest: oldestPrograms, keys: s.keys}
}

// LinuxImage is an image that was checked.
type LinuxImage struct {
	Path, Version string
	// Sum is the SHA-256 of the file, as its signed list names it. A
	// Windows PC's Linux is given the image and holds it to this.
	Sum string
	// Words are what the command line of the Linux gets, which opens this
	// image and no other.
	Words string
	// Passed is why the app's own image was passed over for this one.
	Passed error
	// Own is the app's image where it was passed over only for not having
	// started, to be tried where this one does not answer.
	Own *LinuxImage
}

// programsList is the names of the list of a release's programs for this
// PC, and of its signatures (ADR-0507).
func programsList() (list, signatures string) { return versions.ProgramsList(runtime.GOARCH) }

// listed reads the list of version in dir and holds it to the keys.
func (p *LinuxPrograms) listed(dir, version string, keys openpgp.EntityList) (versions.Programs, error) {
	list, signed := programsList()
	raw, err := os.ReadFile(filepath.Join(dir, list)) //nolint:gosec // in the folder of programs
	if err != nil {
		return versions.Programs{}, err
	}
	signatures, err := os.ReadFile(filepath.Join(dir, signed)) //nolint:gosec // in the folder of programs
	if err != nil {
		return versions.Programs{}, err
	}
	if err := versions.CheckSigned(raw, signatures, keys); err != nil {
		return versions.Programs{}, err
	}
	return versions.ParsePrograms(raw, version, runtime.GOARCH)
}

// check is the image of version, read whole and held to its list.
func (p *LinuxPrograms) check(version string, keys openpgp.EntityList) (LinuxImage, error) {
	dir := filepath.Join(p.folder, version)
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return LinuxImage{}, fmt.Errorf("%w: none of %s", ErrNoPrograms, version)
	}
	l, err := p.listed(dir, version, keys)
	if err != nil {
		return LinuxImage{}, fmt.Errorf("%w: %w", ErrChanged, err)
	}
	at := filepath.Join(dir, imageName)
	f, err := os.Open(at) //nolint:gosec // in the folder of programs
	if err != nil {
		return LinuxImage{}, fmt.Errorf("%w: %w", ErrChanged, err)
	}
	defer func() { _ = f.Close() }()
	if err := l.CheckImage(f); err != nil {
		return LinuxImage{}, fmt.Errorf("%w: %w", ErrChanged, err)
	}
	return LinuxImage{Path: at, Version: version, Sum: l.Image.SHA256, Words: l.KernelWords()}, nil
}

// wants is the version of the app, where it is one.
func (p *LinuxPrograms) wants() error {
	if !versions.Valid(p.app) {
		return fmt.Errorf("%w: %q is no version", ErrNoPrograms, p.app)
	}
	return nil
}

// making is the folder that the image of the app's release comes into.
func (p *LinuxPrograms) making() string { return filepath.Join(p.folder, versions.Coming+p.app) }

// whole says whether the image of the app's release is here and is the
// listed one.
func (p *LinuxPrograms) whole(keys openpgp.EntityList) bool {
	_, err := p.check(p.app, keys)
	return err == nil
}

// Look has the list of the app's release here, which says what is to
// come. A release's files are never replaced, so nothing is asked where
// the image is here.
func (p *LinuxPrograms) Look(ctx context.Context) error {
	if err := p.wants(); err != nil {
		return err
	}
	keys, err := p.keys()
	if err != nil {
		return err
	}
	unlock, err := alone(p.folder)
	if err != nil {
		return err
	}
	defer unlock()
	if p.whole(keys) {
		return nil
	}
	list, signed := programsList()
	raw, signatures, err := p.u.statement(ctx, p.app, list, signed, keys)
	if err != nil {
		return err
	}
	if _, err := versions.ParsePrograms(raw, p.app, runtime.GOARCH); err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	if err := forget(p.folder, p.making()); err != nil {
		return written(err)
	}
	if err := os.MkdirAll(p.making(), 0o700); err != nil {
		return written(err)
	}
	return written(errors.Join(
		put(filepath.Join(p.making(), list), raw),
		put(filepath.Join(p.making(), signed), signatures),
	))
}

// Bring has the image of the list that Look kept lie whole here.
func (p *LinuxPrograms) Bring(ctx context.Context) error {
	if err := p.wants(); err != nil {
		return err
	}
	keys, err := p.keys()
	if err != nil {
		return err
	}
	unlock, err := alone(p.folder)
	if err != nil {
		return err
	}
	defer unlock()
	if p.whole(keys) {
		return p.tidy()
	}
	making := p.making()
	l, err := p.listed(making, p.app, keys)
	if err != nil {
		return fmt.Errorf("read the list of garam's programs: %w", err)
	}
	at := filepath.Join(making, imageName)
	if err := p.room(at, l.Image.Size); err != nil {
		return err
	}
	// The file is at the releases by the name the list has it.
	from := filepath.Join(making, l.Image.Name)
	if err := os.Rename(at, from); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return written(err)
	}
	if err := p.u.download(ctx, p.app, l.Image, from); err != nil {
		if errors.Is(err, ErrDownload) || ctx.Err() != nil {
			return errors.Join(err, written(os.Rename(from, at))) // what came is where the next try goes on from
		}
		return errors.Join(err, os.RemoveAll(making))
	}
	dir := filepath.Join(p.folder, p.app)
	if err := errors.Join(os.Rename(from, at), syncDir(making), os.RemoveAll(dir)); err != nil {
		return written(err)
	}
	if err := os.Rename(making, dir); err != nil {
		return written(err)
	}
	if err := syncDir(p.folder); err != nil {
		return written(err)
	}
	return p.tidy()
}

// room holds the disk to what is still to come of the image at at, and
// as much again.
func (p *LinuxPrograms) room(at string, size int64) error {
	if info, err := os.Stat(at); err == nil {
		size -= min(info.Size(), size)
	}
	left, err := p.u.free(filepath.Dir(at))
	if err != nil {
		return errorx.Wrap(err, "read how much room the disk has")
	}
	if asks := 2 * uint64(size); left < asks { //nolint:gosec // it is not below 0
		return fmt.Errorf("%w: %d bytes are free and %d are asked for", ErrSpace, left, asks)
	}
	return nil
}

// Progress says how many bytes of the image of the app's release are
// here, of how many. Like LinuxSystems.Progress it holds no lock.
func (p *LinuxPrograms) Progress() (got, total int64, err error) {
	if err := p.wants(); err != nil {
		return 0, 0, err
	}
	keys, err := p.keys()
	if err != nil {
		return 0, 0, err
	}
	for _, dir := range []string{filepath.Join(p.folder, p.app), p.making()} {
		l, lerr := p.listed(dir, p.app, keys)
		if lerr != nil {
			err = lerr
			continue
		}
		if info, serr := os.Stat(filepath.Join(dir, imageName)); serr == nil {
			got = min(info.Size(), l.Image.Size)
		} else if info, serr := os.Stat(filepath.Join(dir, l.Image.Name)); serr == nil {
			got = min(info.Size(), l.Image.Size)
		}
		return got, l.Image.Size, nil
	}
	return 0, 0, fmt.Errorf("read the list of garam's programs: %w", err)
}

// last is the version whose daemon answered last, and "" where none is
// kept. The file is not signed: a version older than the oldest, or newer
// than the app, is none.
func (p *LinuxPrograms) last() string {
	content, err := os.ReadFile(filepath.Join(p.folder, lastName)) //nolint:gosec // in the folder of programs
	v := strings.TrimSpace(string(content))
	if err != nil || !versions.Valid(v) ||
		p.oldest != "" && versions.Compare(v, p.oldest) < 0 ||
		versions.Valid(p.app) && versions.Compare(v, p.app) > 0 {
		return ""
	}
	return v
}

// failedBeside says whether the image of version did not start with the
// system that is named.
func (p *LinuxPrograms) failedBeside(version, system string) bool {
	mark, err := os.ReadFile(filepath.Join(p.folder, version, failedName)) //nolint:gosec // in the folder of programs
	return err == nil && string(mark) == system
}

// Image is the image to start with the system that is named: that of
// the app's own release, and while that one is not here, is not the one
// signed or did not start with that system, the one whose daemon
// answered last. It is ErrNoPrograms where there is neither.
func (p *LinuxPrograms) Image(system string) (LinuxImage, error) {
	keys, err := p.keys()
	if err != nil {
		return LinuxImage{}, err
	}
	var own LinuxImage
	passed := p.wants()
	if passed == nil {
		own, passed = p.check(p.app, keys)
	}
	if passed == nil && !p.failedBeside(p.app, system) {
		return own, nil
	}
	if last := p.last(); last != "" && last != p.app {
		if got, err := p.check(last, keys); err == nil {
			got.Passed = passed
			if passed == nil {
				got.Passed, got.Own = errFailedBefore, &own
			}
			return got, nil
		}
	}
	// With no other to start, one that did not start is tried again.
	return own, passed
}

// Before is the image to go back to where got does not start: the one
// whose daemon answered last, and no other (ADR-0501 decision 4). It is
// ErrNoPrograms where that is got's or none is kept.
func (p *LinuxPrograms) Before(got LinuxImage) (LinuxImage, error) {
	last := p.last()
	if last == "" || last == got.Version {
		return LinuxImage{}, ErrNoPrograms
	}
	keys, err := p.keys()
	if err != nil {
		return LinuxImage{}, err
	}
	return p.check(last, keys)
}

// Runs keeps got from being removed until release is called or this
// process ends.
func (p *LinuxPrograms) Runs(got LinuxImage) (release func(), err error) {
	release, err = shared(filepath.Join(p.folder, got.Version, runningName))
	if err != nil {
		return nil, fmt.Errorf("keep the image of garam's programs: %w", err)
	}
	return release, nil
}

// Failed keeps that got did not start with the system that is named,
// where the one before it did.
func (p *LinuxPrograms) Failed(got LinuxImage, system string) error {
	return written(put(filepath.Join(p.folder, got.Version, failedName), []byte(system)))
}

// Answered keeps that the daemon of got answered, and removes the
// images of the releases before it.
func (p *LinuxPrograms) Answered(got LinuxImage) error {
	unlock, err := alone(p.folder)
	if err != nil {
		return err
	}
	defer unlock()
	if err := os.Remove(filepath.Join(p.folder, got.Version, failedName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return written(err)
	}
	if err := put(filepath.Join(p.folder, lastName), []byte(got.Version+"\n")); err != nil {
		return written(err)
	}
	return p.tidy()
}

// tidy removes the images of all releases but the app's own, those
// after it, which a newer app brought while this one's holder still
// runs, and the one to go back to. One that runs is not removed.
func (p *LinuxPrograms) tidy() error {
	entries, err := os.ReadDir(p.folder)
	if err != nil {
		return written(err)
	}
	last := p.last()
	for _, e := range entries {
		v := e.Name()
		if !e.IsDir() || !versions.Valid(v) || v == last || !versions.Valid(p.app) || versions.Compare(v, p.app) >= 0 {
			continue
		}
		dir := filepath.Join(p.folder, v)
		unlock, lerr := lock(filepath.Join(dir, runningName))
		if held(lerr) {
			continue
		}
		if lerr != nil {
			err = errors.Join(err, lerr)
			continue
		}
		err = errors.Join(err, os.RemoveAll(dir))
		unlock()
	}
	return written(err)
}

// Linux is garam's Linux as a Mac is set up with it: the system, and
// the image of the app's release that it runs garam's programs from.
// Both come in one set-up.
type Linux struct {
	Systems  *LinuxSystems
	Programs *LinuxPrograms
}

// Look is LinuxSystems.Look, and has the list of the programs here too.
// Each is asked for whether or not the other comes, and it is ErrPartly
// where one did.
func (l Linux) Look(ctx context.Context) (LinuxList, error) {
	list, err := l.Systems.Look(ctx)
	programs := l.Programs.Look(ctx)
	switch {
	case err == nil && programs == nil:
		return list, nil
	case err == nil:
		return list, fmt.Errorf("%w: %w", ErrPartly, programs)
	case programs == nil:
		return LinuxList{}, fmt.Errorf("%w: %w", ErrPartly, err)
	}
	return LinuxList{}, errors.Join(err, programs)
}

// Bring has both lie whole on the Mac. Each is brought whether or not
// the other is: a list of systems that is past its date holds back no
// image of a newer app.
func (l Linux) Bring(ctx context.Context) error {
	err := l.Systems.Bring(ctx)
	if ctx.Err() != nil {
		return err
	}
	return errors.Join(err, l.Programs.Bring(ctx))
}

// Progress is that of both, and of the one whose list is here where the
// other's is not.
func (l Linux) Progress() (got, total int64, err error) {
	got, total, err = l.Systems.Progress()
	if err != nil {
		got, total = 0, 0
	}
	more, of, programs := l.Programs.Progress()
	if programs != nil {
		if err != nil {
			return 0, 0, errors.Join(err, programs)
		}
		return got, total, nil
	}
	return got + more, total + of, nil
}

// System is LinuxSystems.System, where there is an image to start it
// with.
func (l Linux) System() (LinuxSystem, error) {
	system, err := l.Systems.System()
	if err != nil {
		return LinuxSystem{}, err
	}
	if _, err := l.Programs.Image(system.Snapshot); err != nil {
		return LinuxSystem{}, errors.Join(err, system.Close())
	}
	return system, nil
}
