// Package launch picks the version of garam that a start runs, makes the
// person's data fit it, and undoes a version that does not start
// (ADR-0395). desktop-update.md §Versions on disk and the launcher and
// the two sections on a version that does not start and on data are what
// it holds to.
package launch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/versions"
)

// Part is a program that is versioned, tried and undone on its own.
type Part string

// The two parts.
const (
	App    Part = versions.App
	Daemon Part = versions.Daemon
)

// ErrData is data that could not be made to fit the version that would
// run. Nothing is started on it.
var ErrData = errorx.New(errorx.KindUnavailable, "the data was not made to fit the version to run")

// errGone is a version whose program is on disk no more, or not as it
// was signed.
var errGone = errorx.New(errorx.KindNotFound, "the version is not on this PC")

// Places are the folders and files a launcher reads and writes.
type Places struct {
	// Package holds the version the package installed, and Previous the
	// one it replaced. Both are root's.
	Package, Previous string
	// Keys is the file of the packages key, and Conf the one an
	// administrator turns in-app updates off in.
	Keys, Conf string
	// Versions holds a folder for each version of the person's, and
	// State what the launcher keeps.
	Versions, State string
	// AppData is the app's folder, and DaemonData the daemon's.
	AppData, DaemonData string
}

// SystemPlaces are those of an installed garam for the person whose
// $XDG_DATA_HOME and $XDG_STATE_HOME are data and state.
func SystemPlaces(data, state string) Places {
	return Places{
		Package: "/usr/lib/garam", Previous: "/usr/lib/garam-previous",
		Keys: versions.KeysPath, Conf: "/etc/garam/update.conf",
		Versions: filepath.Join(data, "garam", "versions"), State: filepath.Join(data, "garam", "launcher"),
		AppData: filepath.Join(data, "garam", "desktop"), DaemonData: filepath.Join(state, "garam-bot"),
	}
}

// Launcher starts one person's versions.
type Launcher struct {
	places Places
	system System
	now    func() time.Time
	// step is called after each step that a loss of power can come after.
	step func()
}

// NewLauncher returns the launcher of the person places are of.
func NewLauncher(places Places, system System, now func() time.Time) *Launcher {
	return &Launcher{places: places, system: system, now: now, step: func() {}}
}

// Program is what the launcher becomes: a program, and what is added to
// its environment.
type Program struct {
	Path    string
	Version string
	Env     []string
}

// installed is a version found on disk.
type installed struct {
	versions.Manifest
	dir string
}

func (i installed) program(name string) Program {
	return Program{Path: filepath.Join(i.dir, name), Version: i.Version}
}

func (i installed) form(part Part) versions.Form {
	if part == App {
		return i.Data.App
	}
	return i.Data.Daemon
}

// ofPackage is a version root installed, which is not checked again.
func ofPackage(dir string) (installed, error) {
	m, err := versions.ReadManifest(dir)
	return installed{m, dir}, err
}

// disk finds versions, and checks each of the person's once.
type disk struct {
	places  Places
	pkg     installed
	own     bool
	keys    openpgp.EntityList
	checked map[string]error
	found   map[string]installed
}

// look reads the package's version and whether the person's may run.
func (l *Launcher) look() (*disk, error) {
	pkg, err := ofPackage(l.places.Package)
	if err != nil {
		return nil, fmt.Errorf("read the package's version: %w", err)
	}
	return &disk{places: l.places, pkg: pkg, own: allowed(l.places.Conf), checked: map[string]error{}, found: map[string]installed{}}, nil
}

// owned answers a version of the person's, held to its signature, its
// files and what it needs of the package.
func (d *disk) owned(version string) (installed, error) {
	if err, done := d.checked[version]; done {
		return d.found[version], err
	}
	found, err := d.check(version)
	d.checked[version], d.found[version] = err, found
	return found, err
}

func (d *disk) check(version string) (installed, error) {
	if !d.own {
		return installed{}, fmt.Errorf("%w: updates in the app are off on this PC", errGone)
	}
	if !versions.Valid(version) {
		return installed{}, fmt.Errorf("%w: %q is no version", errGone, version)
	}
	if d.keys == nil {
		keys, err := versions.ReadKeys(d.places.Keys)
		if err != nil {
			return installed{}, err
		}
		d.keys = keys
	}
	dir := filepath.Join(d.places.Versions, version)
	m, err := versions.CheckFolder(dir, version, d.keys)
	if err != nil {
		return installed{}, err
	}
	if m.SystemPart > d.pkg.SystemPart {
		return installed{}, fmt.Errorf("%w: it needs the package's system part %d, and %d is installed", errGone, m.SystemPart, d.pkg.SystemPart)
	}
	return installed{m, dir}, nil
}

// find answers a version wherever it is: the package's, the one the
// package replaced, or one of the person's that was turned on once.
func (d *disk) find(version string, everOn []string) (installed, error) {
	if version == d.pkg.Version {
		return d.pkg, nil
	}
	if previous, err := ofPackage(d.places.Previous); err == nil && previous.Version == version {
		return previous, nil
	}
	for _, v := range everOn {
		if v == version {
			return d.owned(version)
		}
	}
	return installed{}, fmt.Errorf("%w: %s", errGone, version)
}

// PackageProgram is the package's own program, which runs where nothing
// is picked: for root, and where what the launcher keeps cannot be read.
func (l *Launcher) PackageProgram(name string) Program {
	return Program{Path: filepath.Join(l.places.Package, name)}
}

// Runner answers the program of a workspace's runner: the daemon's
// version named, if it was turned on once.
func (l *Launcher) Runner(version string) (Program, error) {
	if version == "" {
		return l.PackageProgram(versions.Daemon), nil
	}
	d, err := l.look()
	if err != nil {
		return Program{}, err
	}
	var found installed
	// The lock keeps the cleaner off a version until it is written down as
	// one that runs.
	if err := l.locked(func(s *State) error {
		if found, err = d.find(version, s.part(Daemon).EverOn); err != nil {
			return err
		}
		return l.register("", version)
	}); err != nil {
		return Program{}, err
	}
	return found.program(versions.Daemon), nil
}

// Start answers what a start of part runs, once the data fits it. The
// caller becomes that program at once.
func (l *Launcher) Start(part Part) (Program, error) {
	d, err := l.look()
	if err != nil {
		return Program{}, err
	}
	var program Program
	err = l.locked(func(s *State) error {
		program, err = l.start(s, part, d)
		return err
	})
	return program, err
}

func (l *Launcher) start(s *State, part Part, d *disk) (Program, error) {
	p := s.part(part)
	if err := l.finishRestore(s, part); err != nil {
		return Program{}, err
	}
	p.notePackage(d.pkg.Version)
	running := l.running(part)
	if len(running) > 0 {
		// One that runs still writes the data, so nothing is moved and
		// another opening joins it.
		found, err := d.find(running[0].Version, p.EverOn)
		if err != nil {
			return Program{}, fmt.Errorf("another start of %s runs: %w: %w", part, ErrData, err)
		}
		if err := errors.Join(l.register(part, found.Version), l.save(s)); err != nil {
			return Program{}, err
		}
		return found.program(string(part)), nil
	}
	l.endRun(part, p)
	undone := p.judge(l.now())
	chosen, back := p.choose(d)
	if err := l.fit(s, part, chosen, undone); err != nil {
		return Program{}, err
	}
	chosen, err := l.try(s, part, chosen, back)
	if err != nil {
		return Program{}, err
	}
	return l.begin(s, part, chosen, back)
}

// try puts a version that did not pass yet on trial, with a copy of the
// data as the version before left it. Without that copy it is not
// started, and the version to go back to is.
func (l *Launcher) try(s *State, part Part, chosen installed, back *installed) (installed, error) {
	p := s.part(part)
	switch {
	case chosen.Version == p.Passed:
		p.Trial = nil
	case p.Trial != nil && p.Trial.Version == chosen.Version:
	case back == nil:
		// With no other to go back to, a trial would decide nothing.
		p.Trial, p.Passed = nil, chosen.Version
	default:
		if err := l.copyData(part, p, chosen.Version); err != nil {
			fmt.Fprintf(os.Stderr, "garam-launch: %s %s is not started, since the data was not copied: %v\n", part, chosen.Version, err)
			return *back, l.fit(s, part, *back, nil)
		}
		p.Trial = &Trial{Version: chosen.Version}
	}
	return chosen, nil
}

// begin writes down that a version runs from now on, and answers it.
func (l *Launcher) begin(s *State, part Part, chosen installed, back *installed) (Program, error) {
	p := s.part(part)
	dir := l.runDir(part)
	if err := errors.Join(os.RemoveAll(dir), os.MkdirAll(dir, dirMode)); err != nil {
		return Program{}, err
	}
	program := chosen.program(string(part))
	program.Env = []string{EnvRun + "=" + dir, EnvTool + "=" + filepath.Join(l.places.Package, toolName)}
	if t := p.Trial; t != nil && t.Version == chosen.Version {
		program.Env = append(program.Env, fmt.Sprintf("%s=%d", EnvTrial, int((trialTime-t.ran()).Seconds())))
		if t.Ready {
			program.Env = append(program.Env, EnvWasReady+"=1")
		}
		if part == Daemon && back != nil && takesOver(chosen, *back) {
			program.Env = append(program.Env, EnvBefore+"="+back.Version, EnvBeforeDir+"="+back.dir)
		}
	}
	p.Current = chosen.Version
	if p.Highest == "" || versions.Compare(chosen.Version, p.Highest) > 0 {
		p.Highest = chosen.Version
	}
	if form := chosen.form(part); p.Data == nil || form.Writes > p.Data.Writes {
		p.Data = &form
	}
	p.Run = &Run{Version: chosen.Version, Boot: l.system.Boot(), Session: l.system.Session()}
	if err := errors.Join(l.register(part, chosen.Version), l.save(s)); err != nil {
		return Program{}, err
	}
	l.tidy(s)
	return program, nil
}

// takesOver says whether the daemon of a speaks to the runners of b.
func takesOver(a, b installed) bool {
	return a.RunnerProtocols.Oldest <= b.RunnerProtocols.Newest && b.RunnerProtocols.Newest <= a.RunnerProtocols.Newest
}

// Settle writes down that a trial passed while its program runs on, and
// takes away what is needed no more.
func (l *Launcher) Settle() error {
	return l.locked(func(s *State) error {
		for _, part := range []Part{App, Daemon} {
			l.notePassed(part, s.part(part))
		}
		if err := l.save(s); err != nil {
			return err
		}
		l.tidy(s)
		return nil
	})
}

// TurnOn has version run from the next start of part. A person's press
// is what calls it.
func (l *Launcher) TurnOn(part Part, version string) error {
	d, err := l.look()
	if err != nil {
		return err
	}
	return l.locked(func(s *State) error {
		p := s.part(part)
		p.notePackage(d.pkg.Version)
		found, err := d.owned(version)
		if err != nil {
			return err
		}
		if why := p.refuses(found); why != "" {
			return errorx.New(errorx.KindFailedPrecondition, version+" is not turned on: "+why)
		}
		p.turnOn(version)
		return l.save(s)
	})
}
