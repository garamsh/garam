package update

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/versions"
)

// Why garam's Linux is not brought or not started.
var (
	// ErrListExpired is a list past its date, from which no new system is
	// taken.
	ErrListExpired = errorx.NewWithCode(errorx.KindFailedPrecondition, "linux.expired", "the list of garam's Linux is past its date", nil)
	// ErrTooOld is a system that a signed list no longer lets start.
	ErrTooOld = errorx.NewWithCode(errorx.KindFailedPrecondition, "linux.old", "garam's Linux is too old to start", nil)
	// ErrNoSystem is a PC that no system was brought to.
	ErrNoSystem = errorx.NewWithCode(errorx.KindNotFound, "linux.none", "garam's Linux is not on this PC", nil)
	// ErrAppTooOld is a system that needs a newer app than this one.
	ErrAppTooOld = errorx.NewWithCode(errorx.KindFailedPrecondition, "linux.app", "garam's Linux needs a newer version of the app", nil)
	// ErrChanged is a system on the PC that is not the one signed.
	ErrChanged = errorx.NewWithCode(errorx.KindDataLoss, "linux.changed", "garam's Linux on this PC is not the one that was signed", nil)
)

// listName is the one file that says which system a PC is to have
// (ADR-0487), at the release storage and beside what was taken by it.
const listName = "list.json"

// The files of a system on macOS.
const (
	kernelFile  = "vmlinuz"
	initrdFile  = "initrd.img"
	systemFile  = "system.img"
	cmdlineFile = "cmdline"
)

// rootfsFile is the one file of a system on Windows: the file system that
// WSL imports, once unpacked.
const rootfsFile = "system.tar.zst"

// largest is the most that each file of a system may be, whatever a list
// says, by the system of the PC.
var largest = map[string]map[string]int64{
	"macos":   {kernelFile: 256 << 20, initrdFile: 512 << 20, systemFile: 8 << 30, cmdlineFile: 4 << 10},
	"windows": {rootfsFile: 4 << 30},
}

// product is what the list is of. The same key signs other manifests.
const product = "garam-linux-system"

// ahead is how far past the PC's clock a list may be numbered. One from much
// later would have every list until then refused.
const ahead = 24 * time.Hour

// LinuxList is what the signed list says that this PC reads of it.
// packaging/linux-system/README.md is authoritative for its members.
type LinuxList struct {
	Form    int    `json:"form"`
	Product string `json:"product"`
	// Number is above that of every list before: the time it was signed, in
	// seconds since 1970.
	Number  int64     `json:"number"`
	Expires time.Time `json:"expires"`
	// Snapshot is the date the system is of, and Oldest that of the oldest
	// that may start. They order as text.
	Snapshot string `json:"snapshot"`
	Oldest   string `json:"oldest"`
	Release  string `json:"release"`
	// OldestApp is the oldest app that can run the system.
	OldestApp     string                     `json:"oldestApp"`
	Architectures map[string]linuxFilesOfOne `json:"architectures"`
}

type linuxFilesOfOne struct {
	Files []linuxFile `json:"files"`
}

type linuxFile struct {
	System string `json:"system"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// LinuxSystem is a system that was checked: what its machine starts with.
type LinuxSystem struct {
	// Kernel and Initrd name copies that were made as they were checked and
	// have no path, for this program and until Close. Whatever is written to
	// the files on the PC since is not in them.
	Kernel, Initrd      string
	System, CommandLine string
	// Snapshot is the date it is of.
	Snapshot string

	// Passed is why a newer system on the PC was passed over for this one.
	Passed error
	// DidNotStart is one that once did not start, whatever the list and the
	// app were then.
	DidNotStart bool

	// name is its folder among the systems, and number that of its list.
	name   string
	number int64

	open []*os.File
}

// Close ends what Kernel and Initrd name.
func (s LinuxSystem) Close() error {
	var err error
	for _, f := range s.open {
		err = errors.Join(err, f.Close())
	}
	return err
}

// LinuxSystems brings garam's Linux to a Mac or a Windows PC and checks it
// before it is used (ADR-0477 decisions 6 to 8, ADR-0487).
type LinuxSystems struct {
	u           *Updater
	folder, app string
	// windows is a PC that takes the system as WSL does.
	windows bool
	// unpacked is the most that the file system of a Windows PC may be once
	// unpacked.
	unpacked int64
	// keys reads the keys that a list is held to.
	keys func() (openpgp.EntityList, error)
}

// NewLinuxSystems returns those that lie in folder and come from address,
// held to the armored keys key, for the app of version app. The folder is
// theirs alone: what is left half done in it is removed.
func NewLinuxSystems(address string, key []byte, folder, app string) *LinuxSystems {
	return &LinuxSystems{u: New(address, ""), folder: folder, app: app, windows: runtime.GOOS == "windows", unpacked: largestUnpacked, keys: func() (openpgp.EntityList, error) {
		keys, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(key))
		if err != nil {
			return nil, errorx.Wrap(err, "read the packages key", errorx.KindFailedPrecondition)
		}
		return keys, nil
	}}
}

// runs says whether this app can run the system of l.
func (s *LinuxSystems) runs(l LinuxList) error {
	if versions.Compare(s.app, l.OldestApp) < 0 {
		return fmt.Errorf("%w: this is %s, and %s is the oldest that runs it", ErrAppTooOld, s.app, l.OldestApp)
	}
	return nil
}

var (
	snapshotForm = regexp.MustCompile(`^\d{8}T\d{6}Z$`)
	sha256Form   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func (l LinuxList) name() string { return l.Snapshot + "-" + l.Release }

// system is the name the list has for what this PC takes.
func (s *LinuxSystems) system() string {
	if s.windows {
		return "windows"
	}
	return "macos"
}

// files are those of system, by name.
func (l LinuxList) files(system string) (map[string]linuxFile, error) {
	of := map[string]linuxFile{}
	for _, f := range l.Architectures[runtime.GOARCH].Files {
		if f.System == system {
			of[f.Name] = f
		}
	}
	for name, most := range largest[system] {
		f, ok := of[name]
		if !ok || f.Path != path.Join(l.name(), runtime.GOARCH, system, name) || f.Size < 1 || f.Size > most || !sha256Form.MatchString(f.SHA256) {
			return nil, fmt.Errorf("it names no %s for %s", name, runtime.GOARCH)
		}
	}
	return of, nil
}

// openList reads a published list that signed lets pass.
func openList(published []byte, signed func(list, signatures []byte) error) (LinuxList, error) {
	var sealed struct {
		Signed    []byte `json:"signed"`
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal(published, &sealed); err != nil {
		return LinuxList{}, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	block, err := armor.Decode(strings.NewReader(sealed.Signature))
	if err != nil {
		return LinuxList{}, fmt.Errorf("%w: its signature is none: %w", ErrRefused, err)
	}
	signatures, err := io.ReadAll(block.Body)
	if err != nil {
		return LinuxList{}, fmt.Errorf("%w: its signature is none: %w", ErrRefused, err)
	}
	if err := signed(sealed.Signed, signatures); err != nil {
		return LinuxList{}, err
	}
	var l LinuxList
	if err := json.Unmarshal(sealed.Signed, &l); err != nil {
		return LinuxList{}, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	if l.Form != 1 || l.Product != product || l.Number < 1 || l.Expires.IsZero() || !snapshotForm.MatchString(l.Snapshot) || !snapshotForm.MatchString(l.Oldest) || !versions.Valid(l.Release) || !versions.Valid(l.OldestApp) {
		return LinuxList{}, fmt.Errorf("%w: it is no list of garam's Linux that this app reads", ErrRefused)
	}
	return l, nil
}

// kept reads the list in dir, which was held to the keys as they were then.
func (s *LinuxSystems) kept(dir string, keys openpgp.EntityList) (LinuxList, error) {
	published, err := os.ReadFile(filepath.Join(dir, listName)) //nolint:gosec // in the folder of systems
	if err != nil {
		return LinuxList{}, err
	}
	return openList(published, func(list, signatures []byte) error { return versions.CheckSigned(list, signatures, keys) })
}

// Look asks which system the PC is to have, and keeps the answer. A list
// that is older than one it kept is refused.
func (s *LinuxSystems) Look(ctx context.Context) (LinuxList, error) {
	keys, err := s.keys()
	if err != nil {
		return LinuxList{}, err
	}
	published, err := s.u.small(ctx, "", listName)
	if err != nil {
		return LinuxList{}, err
	}
	l, err := openList(published, func(list, signatures []byte) error { return s.u.signedNow(list, signatures, keys) })
	if err != nil {
		return LinuxList{}, err
	}
	unlock, err := alone(s.folder)
	if err != nil {
		return LinuxList{}, err
	}
	defer unlock()
	if l.Number > s.u.now().Add(ahead).Unix() {
		return LinuxList{}, fmt.Errorf("%w: list %d is of a time to come", ErrClock, l.Number)
	}
	before, err := s.highest(keys)
	if err != nil {
		return LinuxList{}, err
	}
	if l.Number < before {
		return LinuxList{}, fmt.Errorf("%w: list %d came, after %d", ErrRefused, l.Number, before)
	}
	taken, err := json.Marshal(highest{Number: l.Number, Key: fingerprint(keys[0])})
	if err != nil {
		return LinuxList{}, err
	}
	// The number is kept first: a list whose number is not could be followed
	// by an older one.
	if err := put(filepath.Join(s.folder, highestName), taken); err != nil {
		return LinuxList{}, written(err)
	}
	return l, written(put(filepath.Join(s.folder, listName), published))
}

// highestName is the file of the highest number that a list was taken with.
const highestName = "highest.json"

type highest struct {
	Number int64 `json:"number"`
	// Key is the fingerprint of the packages key it was taken by.
	Key string `json:"key"`
}

func fingerprint(key *openpgp.Entity) string { return hex.EncodeToString(key.PrimaryKey.Fingerprint) }

// highest is the highest number taken by one of keys: the one on record, or
// that of the kept list where it is higher. It is 0 where none was taken: an
// app that holds another packages key begins anew, and a new subkey of the
// same changes nothing. Where something was taken and neither can be read, no
// list is.
func (s *LinuxSystems) highest(keys openpgp.EntityList) (int64, error) {
	l, unlisted := s.kept(s.folder, keys)
	content, err := os.ReadFile(filepath.Join(s.folder, highestName))
	var h highest
	if err == nil {
		err = json.Unmarshal(content, &h)
	}
	if err == nil && (h.Number < 1 || h.Key == "") {
		err = errors.New("it holds no number")
	}
	switch {
	case err == nil && !slices.ContainsFunc(keys, func(k *openpgp.Entity) bool { return fingerprint(k) == h.Key }):
		return 0, nil
	case err == nil || unlisted == nil:
		return max(h.Number, l.Number), nil
	case errors.Is(err, fs.ErrNotExist) && errors.Is(unlisted, fs.ErrNotExist):
		return 0, nil
	}
	return 0, fmt.Errorf("%w: which list was taken last cannot be read: %w", ErrChanged, errors.Join(err, unlisted))
}

// Bring has the system of the list that Look kept lie whole on the PC.
func (s *LinuxSystems) Bring(ctx context.Context) error {
	keys, err := s.keys()
	if err != nil {
		return err
	}
	unlock, err := alone(s.folder)
	if err != nil {
		return err
	}
	defer unlock()
	l, err := s.kept(s.folder, keys)
	if err != nil {
		return fmt.Errorf("read the list of garam's Linux: %w", err)
	}
	if !s.u.now().Before(l.Expires) {
		return fmt.Errorf("%w: it was good until %s", ErrListExpired, l.Expires.Format(time.DateOnly))
	}
	if err := s.runs(l); err != nil {
		return err
	}
	files, err := l.files(s.system())
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	dir := filepath.Join(s.folder, l.name())
	published, err := os.ReadFile(filepath.Join(s.folder, listName))
	if err != nil {
		return written(err)
	}
	if s.whole(dir, files) == nil {
		// The same system may have been signed again, by another key too, and
		// the list beside it may be damaged.
		if held, err := os.ReadFile(filepath.Join(dir, listName)); err != nil || !bytes.Equal(held, published) { //nolint:gosec // in the folder of systems
			if err := put(filepath.Join(dir, listName), published); err != nil {
				return written(err)
			}
		}
		return s.tidy(l, keys)
	}
	making := filepath.Join(s.folder, versions.Coming+l.name())
	if err := forget(s.folder, making); err != nil {
		return written(err)
	}
	if err := os.MkdirAll(making, 0o700); err != nil {
		return written(err)
	}
	if err := s.room(making, files); err != nil {
		return err
	}
	from := path.Join(l.name(), runtime.GOARCH, s.system())
	for name, f := range files {
		if err := s.u.download(ctx, from, versions.Archive{Name: name, Size: f.Size, SHA256: f.SHA256}, filepath.Join(making, name)); err != nil {
			if errors.Is(err, ErrDownload) || ctx.Err() != nil {
				return err // what came is where the next try goes on from
			}
			return errors.Join(err, os.RemoveAll(making))
		}
	}
	if err := errors.Join(put(filepath.Join(making, listName), published), syncDir(making), os.RemoveAll(dir)); err != nil {
		return written(err)
	}
	if err := os.Rename(making, dir); err != nil {
		return written(err)
	}
	if err := syncDir(s.folder); err != nil {
		return written(err)
	}
	return s.tidy(l, keys)
}

const (
	// answeredName marks a system whose daemon answered.
	answeredName = "answered"
	// failedName marks a system that did not start, and says for which
	// newest list and which app that holds.
	failedName = "failed"
	// runningName is the file of a system that is locked while a machine
	// runs it.
	runningName = "running"
)

// tidy removes the systems before the one of l, but for one of them to
// go back to (ADR-0477 decision 10): the last whose daemon answered,
// and where none did, the last. One that is older than l lets start is
// none to go back to. A system that runs and what is not named as a
// system are not touched.
func (s *LinuxSystems) tidy(l LinuxList, keys openpgp.EntityList) error {
	entries, err := os.ReadDir(s.folder)
	if err != nil {
		return written(err)
	}
	var old []string
	before, number, answered := "", int64(0), false
	for _, e := range entries {
		if e.Name() == l.name() || !named(e) {
			continue
		}
		old = append(old, e.Name())
		k, err := s.kept(filepath.Join(s.folder, e.Name()), keys)
		if err != nil || k.Snapshot < max(l.Oldest, k.Oldest) {
			continue
		}
		_, unmarked := os.Stat(filepath.Join(s.folder, e.Name(), answeredName))
		if did := unmarked == nil; did && !answered || did == answered && k.Number > number {
			before, number, answered = e.Name(), k.Number, did
		}
	}
	for _, name := range old {
		if name != before {
			err = errors.Join(err, s.remove(name))
		}
	}
	return written(err)
}

// named says whether e is named as a system.
func named(e fs.DirEntry) bool {
	snapshot, release, _ := strings.Cut(e.Name(), "-")
	return e.IsDir() && snapshotForm.MatchString(snapshot) && versions.Valid(release)
}

// remove removes the system of the folder name, unless a machine runs it.
func (s *LinuxSystems) remove(name string) error {
	dir := filepath.Join(s.folder, name)
	unlock, err := lock(filepath.Join(dir, runningName))
	if held(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if s.windows {
		// WSL imports a copy, so nothing runs from here, and Windows
		// removes no folder that holds an open file.
		unlock()
	} else {
		defer unlock()
	}
	return os.RemoveAll(dir)
}

// Runs keeps got from being removed until release is called or this
// process ends.
func (s *LinuxSystems) Runs(got LinuxSystem) (release func(), err error) {
	dir := filepath.Join(s.folder, got.name)
	// It cannot be made in the folder of one that was removed.
	release, err = shared(filepath.Join(dir, runningName))
	if err != nil {
		return nil, fmt.Errorf("keep the system of garam's Linux: %w", err)
	}
	return release, nil
}

// Failed keeps that got did not start, where the one before it did:
// System passes over it until a newer list is kept or the app is another
// (ADR-0477 decision 10).
func (s *LinuxSystems) Failed(got LinuxSystem) error {
	keys, err := s.keys()
	if err != nil {
		return err
	}
	latest, err := s.kept(s.folder, keys)
	if err != nil {
		return err
	}
	return written(put(filepath.Join(s.folder, got.name, failedName), s.failure(latest)))
}

// failure is what the mark of a system that did not start says while the
// newest list is latest.
func (s *LinuxSystems) failure(latest LinuxList) []byte {
	return fmt.Appendf(nil, "%d %s", latest.Number, s.app)
}

// Answered keeps that the daemon of got answered, and removes the
// systems before it: nothing goes back past it. The mark is kept even
// where the removal fails, as it does while another brings a system, and
// is then tried again.
func (s *LinuxSystems) Answered(got LinuxSystem) error {
	keys, err := s.keys()
	if err != nil {
		return err
	}
	dir := filepath.Join(s.folder, got.name)
	if err := put(filepath.Join(dir, answeredName), nil); err != nil {
		return written(err)
	}
	if err := os.Remove(filepath.Join(dir, failedName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return written(err)
	}
	unlock, err := alone(s.folder)
	if err != nil {
		return err
	}
	defer unlock()
	entries, err := os.ReadDir(s.folder)
	if err != nil {
		return written(err)
	}
	for _, e := range entries {
		if e.Name() == got.name || !named(e) {
			continue
		}
		if k, kerr := s.kept(filepath.Join(s.folder, e.Name()), keys); kerr != nil || k.Number < got.number {
			err = errors.Join(err, s.remove(e.Name()))
		}
	}
	return written(err)
}

// room holds the disk to what is still to come of files, and as much again,
// which the person's other programs may want meanwhile.
func (s *LinuxSystems) room(making string, files map[string]linuxFile) error {
	var asks uint64
	for name, f := range files {
		left := f.Size
		if info, err := os.Stat(filepath.Join(making, name)); err == nil {
			left -= min(info.Size(), left)
		}
		asks += 2 * uint64(left) //nolint:gosec // it is not below 0
	}
	left, err := s.u.free(making)
	if err != nil {
		return errorx.Wrap(err, "read how much room the disk has")
	}
	if left < asks {
		return fmt.Errorf("%w: %d bytes are free and %d are asked for", ErrSpace, left, asks)
	}
	return nil
}

// whole holds every file in dir to its size and hash.
func (s *LinuxSystems) whole(dir string, files map[string]linuxFile) error {
	for name, want := range files {
		f, err := opened(filepath.Join(dir, name), want)
		if err != nil {
			return err
		}
		if err := errors.Join(holds(f, versions.Archive{Name: want.Name, Size: want.Size, SHA256: want.SHA256}), f.Close()); err != nil {
			return err
		}
	}
	return nil
}

// opened is the file at path, held to its size.
func opened(path string, want linuxFile) (*os.File, error) {
	f, err := os.Open(path) //nolint:gosec // in the folder of systems
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Size() != want.Size) {
		err = fmt.Errorf("%s is no file of %d bytes", want.Name, want.Size)
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// private is a copy of the file at path, open at its beginning, held to the
// hash as it was made. It has no path by then, and had one that nobody may
// open for the moment before, so the person's other programs do not write to
// it as they can to the file.
func (s *LinuxSystems) private(path string, want linuxFile) (_ *os.File, err error) {
	from, err := opened(path, want)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrChanged, err)
	}
	defer func() { _ = from.Close() }()
	name := filepath.Join(s.folder, versions.Coming+rand.Text())
	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0) //nolint:gosec // in the folder of systems
	if err != nil {
		return nil, written(err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, f.Close())
		}
	}()
	// A Bring removes what is left half done, and may be before this.
	if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, written(err)
	}
	if err := f.Chmod(0o600); err != nil {
		return nil, written(err)
	}
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(from, want.Size)); err != nil {
		return nil, written(err)
	}
	if hex.EncodeToString(sum.Sum(nil)) != want.SHA256 {
		return nil, fmt.Errorf("%w: %s has another SHA-256", ErrChanged, want.Name)
	}
	// On macOS all who open it by its number read on from one place.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, written(err)
	}
	return f, nil
}

// System is the system to start, which the caller closes once it did: the
// one of the list Look last kept, or before that is brought, the newest that
// is here. What starts it was checked against the list it was taken by. The
// disk of the system was checked as it came, and the Linux checks each block
// of it as it reads it, by the command line.
func (s *LinuxSystems) System() (LinuxSystem, error) { return s.newest(math.MaxInt64) }

// Before is the newest system before got, to go back to where got does
// not start (ADR-0477 decision 10). It is held to what System holds one
// to, and is ErrNoSystem where there is none.
func (s *LinuxSystems) Before(got LinuxSystem) (LinuxSystem, error) { return s.newest(got.number - 1) }

// errFailedBefore is a system that did not start when it was last tried.
var errFailedBefore = errors.New("it did not start when it was last tried")

// newest is the newest system here whose list has the number most, or a
// lower one. One that is not the one signed gives way to the one before,
// and so does one that did not start, while there is another that may.
func (s *LinuxSystems) newest(most int64) (LinuxSystem, error) {
	keys, err := s.keys()
	if err != nil {
		return LinuxSystem{}, err
	}
	latest, err := s.latest(keys)
	if err != nil {
		return LinuxSystem{}, err
	}
	entries, err := os.ReadDir(s.folder)
	if err != nil {
		return LinuxSystem{}, errorx.Wrap(err, "read the folder of garam's Linux")
	}
	type found struct {
		name   string
		number int64
	}
	var here, failed []found
	var unread error
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		l, err := s.kept(filepath.Join(s.folder, e.Name()), keys)
		switch {
		case err != nil:
			unread = fmt.Errorf("%w: %w", ErrChanged, err)
		case s.runs(l) != nil:
			// A newer app brought it.
			unread = cmp.Or(unread, s.runs(l))
		case l.Number <= min(most, latest.Number):
			here = append(here, found{e.Name(), l.Number})
		}
	}
	slices.SortFunc(here, func(a, b found) int { return cmp.Compare(b.number, a.number) })
	// tooOld is kept apart: beside another reason it does not say that there
	// is nothing to start.
	var passed, tooOld error
	try := func(f found) (LinuxSystem, error, bool) {
		got, err := s.check(filepath.Join(s.folder, f.name), latest.Oldest, keys)
		if err == nil {
			got.Passed = cmp.Or(passed, tooOld)
			return got, nil, true
		}
		switch {
		case errors.Is(err, ErrTooOld):
			tooOld = cmp.Or(tooOld, err)
		case errors.Is(err, ErrChanged):
			passed = cmp.Or(passed, err)
		default:
			return LinuxSystem{}, errors.Join(passed, err), true
		}
		return LinuxSystem{}, nil, false
	}
	for _, f := range here {
		mark, err := os.ReadFile(filepath.Join(s.folder, f.name, failedName)) //nolint:gosec // in the folder of systems
		if err == nil && bytes.Equal(mark, s.failure(latest)) {
			failed = append(failed, f)
			passed = cmp.Or(passed, errFailedBefore)
			continue
		}
		if got, err, done := try(f); done {
			return got, err
		}
	}
	for _, f := range failed {
		if got, err, done := try(f); done {
			got.Passed = nil
			return got, err
		}
	}
	if why := cmp.Or(passed, unread); why != nil && tooOld != nil {
		return LinuxSystem{}, fmt.Errorf("%w, and the one before: %v", why, tooOld) //nolint:errorlint // see tooOld
	}
	return LinuxSystem{}, cmp.Or(passed, unread, tooOld, error(ErrNoSystem))
}

// latest is the list that was kept last. One that is numbered below a list
// that was taken since is another put in its place.
func (s *LinuxSystems) latest(keys openpgp.EntityList) (latest LinuxList, err error) {
	for tries := 0; ; tries++ {
		latest, err = s.kept(s.folder, keys)
		if errors.Is(err, fs.ErrNotExist) {
			return LinuxList{}, ErrNoSystem
		}
		if err != nil {
			return LinuxList{}, fmt.Errorf("%w: %w", ErrChanged, err)
		}
		top, err := s.highest(keys)
		if err != nil {
			return LinuxList{}, err
		}
		if latest.Number >= top {
			return latest, nil
		}
		// Look keeps the number a moment before the list.
		if tries == 2 {
			return LinuxList{}, fmt.Errorf("%w: list %d is kept, after %d was taken", ErrChanged, latest.Number, top)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (s *LinuxSystems) check(dir, oldest string, keys openpgp.EntityList) (LinuxSystem, error) {
	l, err := s.kept(dir, keys)
	if err != nil {
		return LinuxSystem{}, fmt.Errorf("%w: %w", ErrChanged, err)
	}
	files, err := l.files(s.system())
	if err != nil {
		return LinuxSystem{}, fmt.Errorf("%w: %w", ErrChanged, err)
	}
	if l.Snapshot < max(oldest, l.Oldest) {
		return LinuxSystem{}, fmt.Errorf("%w: it is of %s, and the oldest that may start is of %s", ErrTooOld, l.Snapshot, oldest)
	}
	// What is checked of the command line is what is given to the machine.
	line, err := os.ReadFile(filepath.Join(dir, cmdlineFile)) //nolint:gosec // in the folder of systems
	if sum := sha256.Sum256(line); err == nil && hex.EncodeToString(sum[:]) != files[cmdlineFile].SHA256 {
		err = errors.New("its command line has another SHA-256")
	}
	if err != nil {
		return LinuxSystem{}, fmt.Errorf("%w: %w", ErrChanged, err)
	}
	system := LinuxSystem{System: filepath.Join(dir, systemFile), CommandLine: string(bytes.TrimSpace(line)), Snapshot: l.Snapshot, name: filepath.Base(dir), number: l.Number}
	// A mark that cannot be looked at counts as one.
	_, err = os.Lstat(filepath.Join(dir, failedName))
	system.DidNotStart = !errors.Is(err, fs.ErrNotExist)
	for name, at := range map[string]*string{kernelFile: &system.Kernel, initrdFile: &system.Initrd} {
		f, err := s.private(filepath.Join(dir, name), files[name])
		if err != nil {
			return LinuxSystem{}, errors.Join(err, system.Close())
		}
		system.open = append(system.open, f)
		*at = fmt.Sprintf("/dev/fd/%d", f.Fd())
	}
	return system, nil
}

// put writes content to path whole, or leaves what was there.
func put(path string, content []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), versions.Coming+"*")
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	err = errors.Join(err, f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return syncDir(filepath.Dir(path))
}
