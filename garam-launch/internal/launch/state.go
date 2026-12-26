package launch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/garamsh/garam/lib/versions"
)

const (
	stateName = "state.json"
	lockName  = "lock"
)

// State is what the launcher keeps of both parts. Each is a file of its
// own under a lock of its own, so that no start of the daemon or of a
// runner waits while the app's data is copied.
type State struct {
	App, Daemon PartState
	// unread says that one of the files was there and was not read.
	unread bool
}

func (s *State) part(p Part) *PartState {
	if p == App {
		return &s.App
	}
	return &s.Daemon
}

// PartState is what the launcher keeps of one part.
type PartState struct {
	// On is the version of the person's that a press turned on last, and
	// EverOn each that was turned on once.
	On     string   `json:"on,omitempty"`
	EverOn []string `json:"everOn,omitempty"`
	// Package is the package's version at the last start.
	Package string `json:"package,omitempty"`
	// Current ran last, Highest is the highest that ran, Passed is the
	// one that last passed its trial, and Before passed before that one.
	Current string    `json:"current,omitempty"`
	Highest string    `json:"highest,omitempty"`
	Passed  string    `json:"passed,omitempty"`
	Before  string    `json:"before,omitempty"`
	Refused []Refusal `json:"refused,omitempty"`
	// Data is the form the data is in, nil where a version from before
	// the launcher left it.
	Data  *versions.Form `json:"data,omitempty"`
	Trial *Trial         `json:"trial,omitempty"`
	Run   *Run           `json:"run,omitempty"`
	// Copies are the data as it was before a version's first start, the
	// oldest first.
	Copies  []Copy   `json:"copies,omitempty"`
	Restore *Restore `json:"restore,omitempty"`
	Kept    []Kept   `json:"kept,omitempty"`
	// Mark is the name of the file that tells the package which version
	// passed (previous.go).
	Mark string `json:"mark,omitempty"`
	// over is a version this start passes over, and no later one.
	over string
}

// Refusal is a version that was undone, and is not started again.
type Refusal struct {
	Version string    `json:"version"`
	At      time.Time `json:"at"`
	// Ready says whether it was ready once.
	Ready bool `json:"ready"`
}

// Trial is a version that has not passed yet.
type Trial struct {
	Version string `json:"version"`
	// Seconds it ran in all since its last bad end.
	Seconds int `json:"seconds"`
	BadEnds int `json:"badEnds"`
	// Ready says that it was ready once.
	Ready bool `json:"ready"`
	// Over is the trial that was going on as this one began, which goes
	// on where this version is undone.
	Over *Trial `json:"over,omitempty"`
}

func (t Trial) ran() time.Duration { return time.Duration(t.Seconds) * time.Second }

// Run is the last start of the part.
type Run struct {
	Version string `json:"version"`
	Boot    string `json:"boot"`
	Session string `json:"session"`
	// Marks is the folder it leaves its marks in, its alone.
	Marks string `json:"marks"`
}

func (p *PartState) refused(version string) bool {
	return version != "" && version == p.over || slices.ContainsFunc(p.Refused, func(r Refusal) bool { return r.Version == version })
}

// onTrial are the versions that did not pass, the last to begin first.
func (p *PartState) onTrial() []string {
	var all []string
	for t := p.Trial; t != nil; t = t.Over {
		all = append(all, t.Version)
	}
	return all
}

func (p *PartState) turnOn(version string) {
	p.On = version
	if !slices.Contains(p.EverOn, version) {
		p.EverOn = append(p.EverOn, version)
	}
}

// locked runs do with the launcher's state, alone among the starts of
// part. do saves what it changes of that part, and reads the other's as
// it was.
func (l *Launcher) locked(part Part, do func(*State) error) error {
	return alone(l.partDir(part), func() error {
		s := l.read()
		if err := l.putAside(part); err != nil {
			return err
		}
		return do(s)
	})
}

// brief runs do alone among all the person's launchers. It is held for a
// moment, over what one part may take from the other: the versions on
// disk, and who runs from them.
func (l *Launcher) brief(do func() error) error { return alone(l.places.State, do) }

func alone(dir string, do func() error) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	// The descriptor is closed as the launcher becomes the program.
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_CREATE|os.O_RDWR, fileMode) //nolint:gosec // the launcher's own folder
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("lock %s: %w", dir, err)
	}
	return do()
}

func (l *Launcher) statePath(part Part) string { return filepath.Join(l.partDir(part), stateName) }

// read reads the state of both parts, and changes nothing. One that
// cannot be read is begun anew, since the package's version can always
// run.
func (l *Launcher) read() *State {
	var s State
	for _, part := range []Part{App, Daemon} {
		if err := readState(l.statePath(part), s.part(part)); err != nil {
			*s.part(part), s.unread = PartState{}, true
		}
	}
	return &s
}

func readState(path string, into *PartState) error {
	raw, err := os.ReadFile(path) //nolint:gosec // the launcher's own file
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

// putAside keeps a state that cannot be read from being written over.
func (l *Launcher) putAside(part Part) error {
	path := l.statePath(part)
	err := readState(path, &PartState{})
	if err == nil {
		return nil
	}
	fmt.Fprintf(os.Stderr, "garam-launch: %s is put aside, since it cannot be read: %v\n", path, err)
	return os.Rename(path, path+".unread")
}

func (l *Launcher) save(s *State, part Part) error {
	raw, err := json.MarshalIndent(s.part(part), "", "  ")
	if err != nil {
		return err
	}
	defer l.step()
	return replace(l.statePath(part), raw)
}

// replace writes a file so that a loss of power leaves the old one or
// the new one whole.
func replace(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(data)
	if err := errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func syncDir(path string) error {
	d, err := os.Open(path) //nolint:gosec // one of the folders the launcher keeps
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
