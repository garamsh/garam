package launch

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
	path, version string
	part          Part
	owner         uint32
	made          time.Time
}

func (l *Launcher) passMarks() []passMark {
	entries, _ := os.ReadDir(l.places.Passed)
	var all []passMark
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		owner, ok := info.Sys().(*syscall.Stat_t)
		name := strings.Split(e.Name(), "_")
		if !ok || len(name) != 3 || !versions.Valid(name[1]) || name[0] != string(App) && name[0] != string(Daemon) {
			continue
		}
		all = append(all, passMark{filepath.Join(l.places.Passed, e.Name()), name[1], Part(name[0]), owner.Uid, info.ModTime()})
	}
	return all
}

// markPassed leaves which version last passed for this person.
func (l *Launcher) markPassed(part Part, passed string) {
	there := false
	var old []string
	for _, m := range l.passMarks() {
		if m.part != part || int(m.owner) != os.Getuid() {
			continue
		}
		if m.version == passed && !there {
			there = true
		} else {
			old = append(old, m.path)
		}
	}
	if !there && passed != "" {
		// A name of its own each time, so that no other person can take it
		// first.
		f, err := os.CreateTemp(l.places.Passed, string(part)+"_"+passed+"_*")
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				fmt.Fprintf(os.Stderr, "garam-launch: the package is not told to keep %s: %v\n", passed, err)
			}
			return
		}
		_ = f.Close()
	}
	for _, path := range old {
		_ = os.Remove(path)
	}
}

// passed reads the versions that passed for someone. Of each person's
// part one mark counts, the last one made, so that nobody has root keep
// more than two versions.
func (l *Launcher) passed() map[string]bool {
	type whose struct {
		owner uint32
		part  Part
	}
	last := map[whose]passMark{}
	for _, m := range l.passMarks() {
		if of := (whose{m.owner, m.part}); last[of].path == "" || m.made.After(last[of].made) {
			last[of] = m
		}
	}
	named := map[string]bool{}
	for _, m := range last {
		named[m.version] = true
	}
	return named
}

// PrunePrevious takes away the versions before that nobody needs. The
// package's postinstall calls it once its files are in place. What stays
// is each version that last passed for someone, and the one just
// replaced: bots may work on from it, and for a person who did not start
// it yet nothing says how it does. One that failed for a person is among
// them for at most one more package, and their launcher does not go back
// to it. The same version installed again changes nothing.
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
	replaced, named := strings.TrimSpace(string(raw)), l.passed()
	var all []error
	for _, v := range l.previous() {
		if v.Version != pkg.Version && (replaced == pkg.Version || replaced == v.Version || named[v.Version]) {
			continue
		}
		all = append(all, os.RemoveAll(v.dir))
	}
	return errors.Join(append(all, os.Remove(note))...)
}
