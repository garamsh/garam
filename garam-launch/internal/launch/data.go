package launch

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/lib/versions"
)

// Copy is the data of a part as it was before a version's first start.
type Copy struct {
	ID     string    `json:"id"`
	Before string    `json:"before"`
	Made   time.Time `json:"made"`
	// Data is the form it is in, nil where that is not known.
	Data *versions.Form `json:"data,omitempty"`
}

// Restore is a copy being put back. It is written down before the first
// step and forgotten after the last, so that a start after a loss of
// power goes on with it.
type Restore struct {
	Copy string `json:"copy"`
	// Prepared says that what is put in place is whole beside it.
	Prepared bool `json:"prepared"`
	// Keep is what the newer data is kept as, nil where nothing was
	// written that is not in the copy.
	Keep *Kept `json:"keep,omitempty"`
}

// Kept is newer data that the version gone back to cannot read, and that
// the person deletes.
type Kept struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// From and To are between when it was written.
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// item is a file or a folder of a part's data.
type item struct{ name, path string }

func (l *Launcher) items(part Part) []item {
	if part == App {
		return []item{{"desktop", followed(l.places.AppData)}}
	}
	dir := followed(l.places.DaemonData)
	return []item{{"state.json", filepath.Join(dir, "state.json")}, {"messages", filepath.Join(dir, "messages")}}
}

// followed is where a folder the person made a link of really is.
func followed(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

func (l *Launcher) copyDir(part Part, id string) string {
	return filepath.Join(l.partDir(part), "copies", id)
}

func (l *Launcher) keptDir(part Part, name string) string {
	return filepath.Join(l.partDir(part), "kept", name)
}

// copyData copies the data before the first start of version, while no
// program writes it.
func (l *Launcher) copyData(part Part, p *PartState, version string) error {
	made := Copy{ID: fmt.Sprintf("%d-%s", l.now().UnixNano(), version), Before: version, Made: l.now(), Data: p.Data}
	dir := l.copyDir(part, made.ID)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	for _, i := range l.items(part) {
		if err := copyTree(i.path, filepath.Join(dir, i.name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return errors.Join(fmt.Errorf("copy %s: %w", i.path, err), os.RemoveAll(dir))
		}
		l.step()
	}
	if err := errors.Join(syncDir(dir), syncDir(filepath.Dir(dir))); err != nil {
		return err
	}
	p.Copies = append(p.Copies, made)
	return nil
}

// fit makes the data one that chosen reads. What a version that was
// never ready left is replaced by the copy: it only changed the form.
// Otherwise the data stays wherever chosen reads it.
func (l *Launcher) fit(s *State, part Part, chosen installed, undone *Refusal) error {
	p := s.part(part)
	reads := func(d *versions.Form) bool { return d == nil || d.ReadBy(chosen.form(part)) }
	unready := undone != nil && !undone.Ready
	if !unready && reads(p.Data) {
		return nil
	}
	for _, c := range slices.Backward(p.Copies) {
		if !reads(c.Data) {
			continue
		}
		p.Restore = &Restore{Copy: c.ID}
		if !unready || c.Before != undone.Version {
			p.Restore.Keep = &Kept{Name: fmt.Sprintf("%d-%s", l.now().Unix(), p.Current), Version: p.Current, From: c.Made, To: l.now()}
		}
		// The refusal and what follows from it are written at once.
		if err := l.save(s, part); err != nil {
			return err
		}
		return l.finishRestore(s, part)
	}
	// With no copy it reads, chosen says itself that it cannot.
	return nil
}

// finishRestore puts a copy back, from wherever that was cut off.
func (l *Launcher) finishRestore(s *State, part Part) error {
	p := s.part(part)
	if p.Restore == nil {
		return nil
	}
	if err := l.restore(s, part); err != nil {
		return fmt.Errorf("%w: %w", ErrData, err)
	}
	at := slices.IndexFunc(p.Copies, func(c Copy) bool { return c.ID == p.Restore.Copy })
	if at >= 0 {
		p.Data, p.Copies = p.Copies[at].Data, p.Copies[:at]
	}
	if p.Restore.Keep != nil {
		p.Kept = append(p.Kept, *p.Restore.Keep)
	}
	p.Restore = nil
	return l.save(s, part)
}

func (l *Launcher) restore(s *State, part Part) error {
	r := s.part(part).Restore
	from := l.copyDir(part, r.Copy)
	aside := filepath.Join(l.partDir(part), "undone")
	if r.Keep != nil {
		aside = l.keptDir(part, r.Keep.Name)
	}
	if !r.Prepared {
		if _, err := os.Stat(from); err != nil {
			return err
		}
		if r.Keep == nil {
			if err := os.RemoveAll(aside); err != nil {
				return err
			}
		}
		for _, i := range l.items(part) {
			if err := l.prepare(filepath.Join(from, i.name), i); err != nil {
				return err
			}
			l.step()
		}
		r.Prepared = true
		if err := l.save(s, part); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(aside, dirMode); err != nil {
		return err
	}
	for _, i := range l.items(part) {
		if err := l.swap(i, exists(filepath.Join(from, i.name)), filepath.Join(aside, i.name)); err != nil {
			return err
		}
	}
	return nil
}

// ready is where what is put in the place of an item is made: beside it,
// so that one rename puts it there.
func (i item) ready() string {
	return filepath.Join(filepath.Dir(i.path), "."+i.name+".garam-launch")
}

func (l *Launcher) prepare(from string, i item) error {
	if err := os.RemoveAll(i.ready()); err != nil {
		return err
	}
	if err := copyTree(from, i.ready()); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return errors.Join(err, os.RemoveAll(i.ready()))
	}
	return syncDir(filepath.Dir(i.path))
}

// swap moves an item aside and puts the prepared one in its place, or
// nothing where the copy held none. Done again after any of its steps
// it goes on from there.
func (l *Launcher) swap(i item, copied bool, aside string) error {
	if copied && !exists(i.ready()) {
		return nil
	}
	if exists(i.path) {
		if exists(aside) {
			// A move between file systems that was cut off after its copy.
			if err := os.RemoveAll(i.path); err != nil {
				return err
			}
		} else if err := move(i.path, aside); err != nil {
			return err
		}
		l.step()
	}
	if !copied {
		return nil
	}
	if err := os.Rename(i.ready(), i.path); err != nil {
		return err
	}
	defer l.step()
	return syncDir(filepath.Dir(i.path))
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// move renames, or copies and removes where the two are on different
// file systems.
func move(from, to string) error {
	err := os.Rename(from, to)
	if errors.Is(err, syscall.EXDEV) {
		part := to + ".part"
		if err := errors.Join(os.RemoveAll(part), copyTree(from, part), os.Rename(part, to), syncDir(filepath.Dir(to))); err != nil {
			return err
		}
		return os.RemoveAll(from)
	}
	if err != nil {
		return err
	}
	return errors.Join(syncDir(filepath.Dir(to)), syncDir(filepath.Dir(from)))
}

// copyTree copies a file or a folder. A database is copied whole, with
// its log. Every other file is linked, since the app and the daemon
// replace theirs by a rename and never write into one, which a test of
// each holds.
func copyTree(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	switch {
	case info.IsDir():
		if err := os.Mkdir(to, info.Mode().Perm()|0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyTree(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
				return err
			}
		}
		return errors.Join(os.Chmod(to, info.Mode().Perm()), syncDir(to))
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}
		return os.Symlink(target, to)
	case !info.Mode().IsRegular():
		// A socket is nobody's data.
		return nil
	case !isDatabase(from) && os.Link(from, to) == nil:
		return nil
	}
	return copyFile(from, to, info.Mode().Perm())
}

func isDatabase(path string) bool {
	return slices.ContainsFunc([]string{".db", ".db-wal", ".db-shm", ".db-journal"}, func(end string) bool { return strings.HasSuffix(path, end) })
}

func copyFile(from, to string, mode fs.FileMode) error {
	in, err := os.Open(from) //nolint:gosec // the person's own data
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode) //nolint:gosec // the launcher's own folder
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Chmod(mode), out.Sync(), out.Close())
}

// tidy takes away what the part and the versions on disk need no more,
// and marks which of the package's versions this person needs. What
// fails is done at a later start.
func (l *Launcher) tidy(s *State, part Part) {
	p := s.part(part)
	if p.Restore == nil {
		if p.Trial == nil && len(p.Copies) > 0 {
			p.Copies = nil
			if l.save(s, part) != nil {
				return
			}
		}
		_ = os.RemoveAll(filepath.Join(l.partDir(part), "undone"))
		empty(l.copyDir(part, ""), func(name string) bool {
			return slices.ContainsFunc(p.Copies, func(c Copy) bool { return c.ID == name })
		})
	}
	empty(filepath.Join(l.partDir(part), "runs"), func(name string) bool { return p.Run != nil && filepath.Base(p.Run.Marks) == name })
	l.markPassed(s, part)
	if err := l.brief(func() error { return l.tidyVersions("") }); err != nil {
		fmt.Fprintf(os.Stderr, "garam-launch: the versions are not tidied: %v\n", err)
	}
}

// empty removes from a folder what keep does not name.
func empty(dir string, keep func(name string) bool) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !keep(e.Name()) {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// gone is the front of the name of a version's folder being deleted, so
// that half of one is taken for no version.
const gone = ".gone-"

// tidyVersions takes away the versions nobody needs. brought is one
// that was just downloaded and checked, or "": the downloads below it
// that no press turned on wait for none any more.
func (l *Launcher) tidyVersions(brought string) error {
	s := l.read()
	if s.unread {
		// What the other part needs is not known.
		return nil
	}
	needed := map[string]bool{}
	for _, r := range l.allRunning() {
		needed[r.Version] = true
	}
	empty(l.runningDir(), func(name string) bool { return l.reads(name) != nil })
	for _, p := range []*PartState{&s.App, &s.Daemon} {
		for _, v := range p.needed() {
			needed[v] = true
		}
	}
	entries, err := os.ReadDir(l.places.Versions)
	if err != nil {
		return nil //nolint:nilerr // there is no version to tidy
	}
	for _, e := range entries {
		v := e.Name()
		path := filepath.Join(l.places.Versions, v)
		// What was begun of a version up to the one that runs is finished
		// by nobody.
		begun, partly := strings.CutPrefix(v, versions.Coming)
		if strings.HasPrefix(v, gone) || partly && s.App.Current != "" && versions.Compare(begun, s.App.Current) <= 0 {
			_ = os.RemoveAll(path)
			continue
		}
		if !versions.Valid(v) || needed[v] || !s.App.isPast(v) && !s.Daemon.isPast(v) && versions.Compare(v, brought) >= 0 {
			continue
		}
		to := filepath.Join(l.places.Versions, gone+v)
		if os.Rename(path, to) == nil {
			_ = os.RemoveAll(to)
		}
	}
	return nil
}

// needed are the versions the part runs or may go back to.
func (p *PartState) needed() []string {
	return append(p.onTrial(), p.On, p.Current, p.Passed, p.Before)
}

func (p *PartState) needs(v string) bool { return slices.Contains(p.needed(), v) }

// isPast says whether the part is through with a version that it does
// not need: one that was turned on, or one below what runs. A newer one
// is a download that waits for the press.
func (p *PartState) isPast(v string) bool {
	return slices.Contains(p.EverOn, v) || p.Current != "" && versions.Compare(v, p.Current) < 0
}

// Brought takes away the downloads below a version that lies whole on
// this PC, where no press turned them on.
func (l *Launcher) Brought(version string) error {
	d, err := l.look()
	if err != nil {
		return err
	}
	if _, err := d.owned(version); err != nil {
		return err
	}
	// One that ran here before, and was gone on from, waits for the press
	// once more.
	for _, part := range []Part{App, Daemon} {
		err := l.locked(part, func(s *State) error {
			p := s.part(part)
			if p.needs(version) || !slices.Contains(p.EverOn, version) {
				return nil
			}
			p.EverOn = slices.DeleteFunc(p.EverOn, func(v string) bool { return v == version })
			return l.save(s, part)
		})
		if err != nil {
			return err
		}
	}
	return l.brief(func() error { return l.tidyVersions(version) })
}
