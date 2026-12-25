package launch

import (
	"encoding/json"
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

// The package keeps versions it replaced for the people of the PC to go
// back to, and only a person's launcher knows which one passed for them.
// So each launcher leaves that as the name of an empty file in a folder
// anyone may add to, /var/lib/garam/passed: `<part>_<version>_<random>`,
// whose owner says for whom. The package's preinstall adds the version it
// replaces to Previous, and its postinstall has PrunePrevious take away
// those nobody named. A name can keep a version on disk and does nothing
// else: a launcher goes by its own state.

// replacedName is the file in which the preinstall leaves the version it
// added.
const replacedName = ".replaced"

// missingName is the file in which root keeps whose accounts were not
// found as it last pruned.
const missingName = ".missing"

// previous reads the versions the package kept.
func (l *Launcher) previous() []installed {
	entries, _ := os.ReadDir(l.places.Previous)
	var all []installed
	for _, e := range entries {
		if v, err := ofPackage(filepath.Join(l.places.Previous, e.Name())); err == nil && v.Version == e.Name() {
			all = append(all, v)
		}
	}
	return all
}

// passMark is one name in the folder.
type passMark struct {
	name, version string
	whose
	made time.Time
}

// whose is the part of a person that a mark is of.
type whose struct {
	owner int
	part  Part
}

func (l *Launcher) readPassMark(name string) (passMark, bool) {
	info, err := os.Lstat(filepath.Join(l.places.Passed, name))
	if err != nil || !info.Mode().IsRegular() {
		return passMark{}, false
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	is := strings.Split(name, "_")
	if !ok || len(is) != 3 || !versions.Valid(is[1]) || is[0] != string(App) && is[0] != string(Daemon) {
		return passMark{}, false
	}
	return passMark{name, is[1], whose{int(owner.Uid), Part(is[0])}, info.ModTime()}, true
}

// markPassed leaves which version last passed for this person. It goes
// by the name it left before and reads no folder that others fill.
func (l *Launcher) markPassed(s *State, part Part) {
	p := s.part(part)
	m, there := l.readPassMark(p.Mark)
	there = there && m.whose == whose{os.Getuid(), part}
	if p.Passed == "" || there && m.version == p.Passed {
		return
	}
	// A name of its own each time, so that no other person can take it
	// first.
	f, err := os.CreateTemp(l.places.Passed, string(part)+"_"+p.Passed+"_*")
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "garam-launch: the package is not told to keep %s: %v\n", p.Passed, err)
		}
		return
	}
	_ = f.Close()
	p.Mark = filepath.Base(f.Name())
	if l.save(s, part) != nil {
		_ = os.Remove(f.Name())
		return
	}
	if there {
		_ = os.Remove(filepath.Join(l.places.Passed, m.name))
	}
}

// Each person has two marks. mostMarks is how many names are read at a
// time, and mostFolders how many folders are passed over on the way:
// root empties no folder of another's, so one that holds something
// stays and counts as no name.
const mostMarks, mostFolders = 10_000, 1_000_000

// passed reads the versions that passed for someone, and says whether
// that is all of them. Of each person's part one mark counts, the last
// one made, so that nobody has root keep more than two versions, and
// none of an account that is gone (goneTwice). Every other name is
// taken away: a folder with more than can be read holds less the next
// time.
func (l *Launcher) passed(pkg string) (named map[string]bool, all bool) {
	names, all := readNames(l.places.Passed, mostMarks, mostFolders)
	last := map[whose]passMark{}
	for _, name := range names {
		if m, ok := l.readPassMark(name); ok && (last[m.whose].name == "" || m.made.After(last[m.whose].made)) {
			last[m.whose] = m
		}
	}
	var owners []int
	for of := range last {
		if !slices.Contains(owners, of.owner) {
			owners = append(owners, of.owner)
		}
	}
	gone := l.goneTwice(pkg, owners)
	named, counts := map[string]bool{}, map[string]bool{}
	for of, m := range last {
		if !gone[of.owner] {
			named[m.version], counts[m.name] = true, true
		}
	}
	for _, name := range names {
		if !counts[name] {
			_ = os.Remove(filepath.Join(l.places.Passed, name))
		}
	}
	return named, all
}

// missing are the accounts that were not found at a package's upgrade.
type missing struct {
	Package string `json:"package"`
	UIDs    []int  `json:"uids"`
}

// goneTwice answers those of the uids that are no account's now and
// were none's at the package before pkg. A server of accounts that does
// not answer looks like one that knows nobody, so once is not enough.
func (l *Launcher) goneTwice(pkg string, uids []int) map[int]bool {
	path := filepath.Join(l.places.Previous, missingName)
	var before missing
	if raw, err := os.ReadFile(path); err == nil { //nolint:gosec // root's own file
		_ = json.Unmarshal(raw, &before)
	}
	if before.Package == pkg {
		return nil
	}
	now := missing{Package: pkg}
	twice := map[int]bool{}
	for uid := range l.system.Gone(uids) {
		if slices.Contains(before.UIDs, uid) {
			twice[uid] = true
		}
		now.UIDs = append(now.UIDs, uid)
	}
	err := os.Remove(path)
	if len(now.UIDs) > 0 {
		var raw []byte
		if raw, err = json.Marshal(now); err == nil {
			err = replace(path, raw)
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "garam-launch: whose accounts were not found is not kept: %v\n", err)
	}
	return twice
}

// readNames reads a folder's names that are no folders, at most a
// number of them, and says whether those are all. It takes away each
// folder that is empty.
func readNames(dir string, most, mostFolders int) (names []string, all bool) {
	f, err := os.Open(dir) //nolint:gosec // the launcher's own folder
	if err != nil {
		return nil, errors.Is(err, fs.ErrNotExist)
	}
	defer func() { _ = f.Close() }()
	for folders := 0; folders <= mostFolders; {
		const some = 1000
		entries, err := f.ReadDir(some)
		for _, e := range entries {
			if e.IsDir() {
				folders++
				_ = os.Remove(filepath.Join(dir, e.Name()))
				continue
			}
			if len(names) == most {
				return names, false
			}
			names = append(names, e.Name())
		}
		if err != nil {
			return names, errors.Is(err, io.EOF)
		}
	}
	return names, false
}

// PrunePrevious takes away the versions before that nobody needs. The
// package's postinstall calls it once its files are in place. What
// stays is each version that last passed for someone, and the one just
// replaced: bots may work on from it, and for a person who did not
// start it yet nothing says how it does. One that failed for a person
// is among them for at most one more package, and their launcher does
// not go back to it. Where not all the marks could be read, every
// version stays, since one of those unread may be someone's. The same
// version installed again changes nothing.
func (l *Launcher) PrunePrevious() error {
	pkg, err := ofPackage(l.places.Package)
	if err != nil {
		return err
	}
	note := filepath.Join(l.places.Previous, replacedName)
	raw, err := os.ReadFile(note) //nolint:gosec // root's own file
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	replaced := strings.TrimSpace(string(raw))
	named, whole := l.passed(pkg.Version)
	if !whole {
		fmt.Fprintf(os.Stderr, "garam-launch: every version before is kept, since %s holds more than was read\n", l.places.Passed)
	}
	var all []error
	for _, v := range l.previous() {
		if v.Version != pkg.Version && (replaced == pkg.Version || replaced == v.Version || named[v.Version] || !whole) {
			continue
		}
		all = append(all, os.RemoveAll(v.dir))
	}
	return errors.Join(append(all, os.Remove(note))...)
}
