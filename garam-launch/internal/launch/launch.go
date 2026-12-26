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
	"slices"
	"strconv"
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
	// Package holds the version the package installed, and Previous a
	// folder for each version it replaced that is still kept. Both are
	// root's.
	Package, Previous string
	// Passed is where each person's launcher leaves which of the
	// package's versions passed for them (previous.go).
	Passed string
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
		Passed: "/var/lib/garam/passed",
		Keys:   versions.KeysPath, Conf: versions.ConfPath,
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
	step    func()
	follows handover
	// sleep waits for a program that is ending.
	sleep func(time.Duration)
}

// NewLauncher returns the launcher of the person places are of.
func NewLauncher(places Places, system System, now func() time.Time) *Launcher {
	return &Launcher{places: places, system: system, now: now, step: func() {}, sleep: time.Sleep}
}

// handover is the app that started the launcher for the one after it.
type handover struct {
	// from is its process, and undoes EnvUndoes.
	from   int
	undoes string
}

// Follows has the start of the app take over from the one that runs as
// the process from, which wrote the last of its data and ends once the
// new one is shown. undoes is as EnvUndoes says.
func (l *Launcher) Follows(from int, undoes string) { l.follows = handover{from, undoes} }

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
	places Places
	pkg    installed
	// previous are the package's versions from before that are kept.
	previous []installed
	own      bool
	keys     openpgp.EntityList
	checked  map[string]error
	found    map[string]installed
}

// look reads the package's version and whether the person's may run.
func (l *Launcher) look() (*disk, error) {
	pkg, err := ofPackage(l.places.Package)
	if err != nil {
		return nil, fmt.Errorf("read the package's version: %w", err)
	}
	return &disk{places: l.places, pkg: pkg, previous: l.previous(), own: versions.Allowed(l.places.Conf), checked: map[string]error{}, found: map[string]installed{}}, nil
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

// find answers a version wherever it is: the package's, one the package
// replaced, or one of the person's that was turned on once.
func (d *disk) find(version string, everOn []string) (installed, error) {
	if version == d.pkg.Version {
		return d.pkg, nil
	}
	for _, one := range d.previous {
		if one.Version == version {
			return one, nil
		}
	}
	for _, v := range everOn {
		if v == version {
			return d.owned(version)
		}
	}
	return installed{}, fmt.Errorf("%w: %s", errGone, version)
}

// PackageProgram is the package's own program, which runs where nothing
// is picked: for root, and where the package's own folder cannot be read.
func (l *Launcher) PackageProgram(name string) Program {
	return Program{Path: filepath.Join(l.places.Package, name)}
}

// Runner answers the program of a workspace's runner: the daemon's
// version named, if it was turned on once.
func (l *Launcher) Runner(version string) (Program, error) { return l.beside(Daemon, version) }

// Keeper answers the program of the egress gateway's keeper: the app's
// version named, as Runner does.
func (l *Launcher) Keeper(version string) (Program, error) { return l.beside(App, version) }

// beside answers the program of what goes on while its part is
// replaced: the part's version that started it.
func (l *Launcher) beside(part Part, version string) (Program, error) {
	if version == "" {
		return l.PackageProgram(string(part)), nil
	}
	d, err := l.look()
	if err != nil {
		return Program{}, err
	}
	found, err := d.find(version, l.read().part(part).EverOn)
	if err != nil {
		return Program{}, err
	}
	program := found.program(string(part))
	if err := l.runs("", program); err != nil {
		// The bot is served all the same.
		fmt.Fprintf(os.Stderr, "garam-launch: that %s of %s runs beside its part is not written down: %v\n", part, version, err)
	}
	return program, nil
}

// Start answers what a start of part runs, once the data fits it. The
// caller becomes that program at once.
func (l *Launcher) Start(part Part) (Program, error) {
	d, err := l.look()
	if err != nil {
		return Program{}, err
	}
	var program Program
	err = l.locked(part, func(s *State) error {
		program, err = l.start(s, part, d)
		return err
	})
	if err != nil && !errors.Is(err, ErrData) {
		fmt.Fprintf(os.Stderr, "garam-launch: nothing can be written down, so what runs is on no trial: %v\n", err)
		return l.unkept(part, d)
	}
	return program, err
}

func (l *Launcher) start(s *State, part Part, d *disk) (Program, error) {
	p := s.part(part)
	if err := l.finishRestore(s, part); err != nil {
		return Program{}, err
	}
	p.notePackage(d.pkg.Version)
	if running := l.staying(part, p.Run); len(running) > 0 {
		return p.join(d, part, running[0])
	}
	l.endRun(part, p)
	undone := l.judge(part, p)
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

// staying answers what runs of part and is not about to end: an app that
// is opened again just after it was closed is a start of its own.
func (l *Launcher) staying(part Part, run *Run) []running {
	const most, step = 10 * time.Second, 100 * time.Millisecond
	for range most / step {
		all := l.running(part)
		if len(all) == 0 || run == nil {
			return all
		}
		if _, ending := run.mark(markEnded); !ending {
			return all
		}
		l.sleep(step)
	}
	return l.running(part)
}

// join answers what is run beside one that runs. It writes the data, so
// nothing is moved, and the app that is opened opens none (EnvJoins).
func (p *PartState) join(d *disk, part Part, other running) (Program, error) {
	found, err := d.find(other.Version, p.EverOn)
	if part == Daemon {
		if err != nil {
			return Program{}, fmt.Errorf("another start of %s runs: %w: %w", part, ErrData, err)
		}
		return found.program(string(part)), nil
	}
	if err != nil {
		// Two packages later its version is on disk no more. Any other can
		// hand over to it.
		found = d.pkg
	}
	program := found.program(string(part))
	program.Env = []string{EnvJoins + "=1"}
	return program, nil
}

// unkept answers what a start runs where the launcher can write nothing
// down, as on a full disk: a version known to run on the data as it is.
// One that did not pass yet would be on no trial and have no copy of the
// data, so it comes after those that did, and one that was undone does
// not run.
func (l *Launcher) unkept(part Part, d *disk) (Program, error) {
	p := l.read().part(part)
	if p.Restore != nil {
		return Program{}, fmt.Errorf("%w: a copy was being put back", ErrData)
	}
	p.notePackage(d.pkg.Version)
	if running := l.running(part); len(running) > 0 {
		return p.join(d, part, running[0])
	}
	l.endRun(part, p)
	l.judge(part, p)
	for v := range p.known(d) {
		if p.Data == nil || p.Data.ReadBy(v.form(part)) {
			return v.program(string(part)), nil
		}
	}
	return Program{}, fmt.Errorf("%w: no version on disk that was not undone reads it", ErrData)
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
		p.pass(chosen.Version)
	default:
		if err := l.copyData(part, p, chosen.Version); err != nil {
			fmt.Fprintf(os.Stderr, "garam-launch: %s %s is not started, since the data was not copied: %v\n", part, chosen.Version, err)
			return *back, l.fit(s, part, *back, nil)
		}
		p.Trial = &Trial{Version: chosen.Version, Over: p.Trial}
	}
	return chosen, nil
}

// begin writes down that a version runs from now on, and answers it.
func (l *Launcher) begin(s *State, part Part, chosen installed, back *installed) (Program, error) {
	p := s.part(part)
	// Each run has a folder of its own for its marks: the ones of the run
	// before count until the state says that they were read.
	marks := filepath.Join(l.partDir(part), "runs", strconv.FormatInt(l.now().UnixNano(), 10))
	if err := os.MkdirAll(marks, dirMode); err != nil {
		return Program{}, err
	}
	program := chosen.program(string(part))
	program.Env = []string{EnvRun + "=" + marks, EnvTool + "=" + filepath.Join(l.places.Package, toolName)}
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
	p.Run = &Run{Version: chosen.Version, Boot: l.system.Boot(), Session: l.system.Session(), Marks: marks}
	if err := l.runs(part, program); err != nil {
		return Program{}, err
	}
	if err := l.save(s, part); err != nil {
		return Program{}, err
	}
	l.tidy(s, part)
	return program, nil
}

// runs writes down that this process becomes a program, from when on the
// cleaner keeps its version. The other part's may have been here since
// it was chosen.
func (l *Launcher) runs(part Part, program Program) error {
	return l.brief(func() error {
		if _, err := os.Stat(program.Path); err != nil {
			return err
		}
		return l.register(part, program.Version)
	})
}

// takesOver says whether the daemon of a speaks to the runners of b.
func takesOver(a, b installed) bool {
	return a.RunnerProtocols.Oldest <= b.RunnerProtocols.Newest && b.RunnerProtocols.Newest <= a.RunnerProtocols.Newest
}

// Settle writes down that a trial passed while its program runs on, and
// takes away what is needed no more.
func (l *Launcher) Settle() error {
	var all []error
	for _, part := range []Part{App, Daemon} {
		all = append(all, l.locked(part, func(s *State) error {
			s.part(part).notePassed()
			if err := l.save(s, part); err != nil {
				return err
			}
			l.tidy(s, part)
			return nil
		}))
	}
	return errors.Join(all...)
}

// Report answers what the app goes by as it looks for a version.
func (l *Launcher) Report() (versions.Report, error) {
	d, err := l.look()
	if err != nil {
		return versions.Report{}, err
	}
	report := versions.Report{Allowed: d.own, Folder: l.places.Versions, Package: d.pkg.Version, SystemPart: d.pkg.SystemPart}
	s := l.read()
	report.App, report.Daemon = s.App.report(d), s.Daemon.report(d)
	return report, nil
}

func (p *PartState) report(d *disk) versions.PartReport {
	r := versions.PartReport{On: p.On, Highest: p.Highest, Current: p.Current, Refused: []string{}, Undone: p.wentBackFrom(d)}
	for _, one := range p.Refused {
		r.Refused = append(r.Refused, one.Version)
	}
	// The package may be another than at the last start. The state is this
	// report's own, and is not kept.
	p.notePackage(d.pkg.Version)
	next, _ := p.choose(d)
	r.Next = next.Version
	return r
}

// wentBackFrom answers the version that was undone and would else run
// in place of what ran last, "" for none.
func (p *PartState) wentBackFrom(d *disk) string {
	from := ""
	for _, v := range []string{d.pkg.Version, p.On} {
		if v == "" || !p.refused(v) || versions.Compare(v, p.Current) <= 0 || from != "" && versions.Compare(v, from) <= 0 {
			continue
		}
		if _, err := d.find(v, p.EverOn); err == nil {
			from = v
		}
	}
	return from
}

// TryAgain forgets that version was undone, so that the next start of
// part picks it as before, on a trial and a copy of the data of its
// own. A person's press is what calls it.
func (l *Launcher) TryAgain(part Part, version string) error {
	return l.locked(part, func(s *State) error {
		p := s.part(part)
		if !p.refused(version) {
			return nil
		}
		p.Refused = slices.DeleteFunc(p.Refused, func(r Refusal) bool { return r.Version == version })
		return l.save(s, part)
	})
}

// TurnOn has version run from the next start of part. A person's press
// is what calls it. The package's is turned on by being installed.
func (l *Launcher) TurnOn(part Part, version string) error {
	d, err := l.look()
	if err != nil {
		return err
	}
	return l.locked(part, func(s *State) error {
		p := s.part(part)
		p.notePackage(d.pkg.Version)
		if chosen, _ := p.choose(d); version == d.pkg.Version && chosen.Version == version {
			return nil
		}
		found, err := d.owned(version)
		if err != nil {
			return err
		}
		if why := p.refuses(found); why != "" {
			return errorx.New(errorx.KindFailedPrecondition, version+" is not turned on: "+why)
		}
		return l.brief(func() error {
			if _, err := os.Stat(found.dir); err != nil {
				return err
			}
			p.turnOn(version)
			return l.save(s, part)
		})
	})
}
