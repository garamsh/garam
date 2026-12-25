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

// State is what the launcher keeps of both parts.
type State struct {
	App    PartState `json:"app"`
	Daemon PartState `json:"daemon"`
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
	// Current ran last, Highest is the highest that ran, and Passed is
	// the one that last passed its trial.
	Current string    `json:"current,omitempty"`
	Highest string    `json:"highest,omitempty"`
	Passed  string    `json:"passed,omitempty"`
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
}

func (t Trial) ran() time.Duration { return time.Duration(t.Seconds) * time.Second }

// Run is the last start of the part.
type Run struct {
	Version string `json:"version"`
	Boot    string `json:"boot"`
	Session string `json:"session"`
}

func (p *PartState) refused(version string) bool {
	return slices.ContainsFunc(p.Refused, func(r Refusal) bool { return r.Version == version })
}

func (p *PartState) turnOn(version string) {
	p.On = version
	if !slices.Contains(p.EverOn, version) {
		p.EverOn = append(p.EverOn, version)
	}
}

// locked runs do with the launcher's state, alone among the person's
// launchers. do saves what it changes.
func (l *Launcher) locked(do func(*State) error) error {
	if err := os.MkdirAll(l.places.State, dirMode); err != nil {
		return err
	}
	// The descriptor is closed as the launcher becomes the program.
	f, err := os.OpenFile(filepath.Join(l.places.State, lockName), os.O_CREATE|os.O_RDWR, fileMode)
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
		return fmt.Errorf("lock the launcher's state: %w", err)
	}
	s, err := l.load()
	if err != nil {
		return err
	}
	return do(s)
}

// load reads the state. One that cannot be read is put aside and begun
// anew, since the package's version can always run.
func (l *Launcher) load() (*State, error) {
	path := filepath.Join(l.places.State, stateName)
	raw, err := os.ReadFile(path) //nolint:gosec // the launcher's own file
	if errors.Is(err, fs.ErrNotExist) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(raw, &s); err != nil {
		fmt.Fprintf(os.Stderr, "garam-launch: %s is put aside, since it cannot be read: %v\n", path, err)
		return &State{}, os.Rename(path, path+".unread")
	}
	return &s, nil
}

func (l *Launcher) save(s *State) error {
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	defer l.step()
	return replace(filepath.Join(l.places.State, stateName), raw)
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
