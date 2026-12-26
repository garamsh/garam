package launch_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-launch/internal/launch"
	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

// pc is a person's PC: its folders, and a program that runs or not.
type pc struct {
	t      *testing.T
	places launch.Places
	key    *openpgp.Entity
	// boot and session are those of now, pid the next process, and alive
	// those that run.
	boot, session string
	pid           int
	alive         map[int]bool
	now           time.Time
	after         func()
	// waits is called where the launcher waits.
	waits func()
	// gone are the accounts there are no more.
	gone map[int]bool
}

func (p *pc) Boot() string    { return p.boot }
func (p *pc) Session() string { return p.session }
func (p *pc) Self() (launch.Process, error) {
	return launch.Process{PID: p.pid, Start: "1", Boot: p.boot}, nil
}
func (p *pc) Gone([]int) map[int]bool     { return p.gone }
func (p *pc) Alive(r launch.Process) bool { return p.alive[r.PID] && r.Boot == p.boot }

func newPC(t *testing.T) *pc {
	t.Helper()
	dir := t.TempDir()
	p := &pc{t: t, boot: "boot 1", session: "1", pid: 100, alive: map[int]bool{}, now: time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)}
	p.places = launch.SystemPlaces(filepath.Join(dir, "share"), filepath.Join(dir, "state"))
	p.places.Package, p.places.Previous = filepath.Join(dir, "lib", "garam"), filepath.Join(dir, "lib", "garam-previous")
	p.places.Passed = filepath.Join(dir, "passed")
	require.NoError(t, os.Mkdir(p.places.Passed, 0o700))
	p.places.Keys, p.places.Conf = filepath.Join(dir, "key.asc"), filepath.Join(dir, "update.conf")
	p.key = versionstest.Key(t, p.now.Add(-time.Hour), 0)
	versionstest.WriteKeys(t, p.places.Keys, p.key)
	require.NoError(t, os.MkdirAll(p.places.AppData, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(p.places.DaemonData, "messages", "bot"), 0o700))
	return p
}

func (p *pc) launcher() *launch.Launcher {
	p.pid++
	p.alive[p.pid] = true
	p.now = p.now.Add(time.Second)
	l := launch.NewLauncher(p.places, p, func() time.Time { return p.now })
	if p.after != nil {
		l.AfterStep(p.after)
	}
	if p.waits != nil {
		l.Sleep(p.waits)
	}
	return l
}

type edit func(*versions.Manifest)

// forms gives the app's and the daemon's data one form.
func forms(oldestReader, writes int) edit {
	return func(m *versions.Manifest) {
		m.Data.App = versions.Form{OldestReader: oldestReader, Writes: writes}
		m.Data.Daemon = m.Data.App
	}
}

func manifest(version string, edits []edit) versions.Manifest {
	m := versionstest.Manifest(version)
	for _, e := range edits {
		e(&m)
	}
	return m
}

// install puts a version of the package in place, as its scripts do: the
// one before goes to a folder of its own, and those nobody needs away.
func (p *pc) install(version string, edits ...edit) {
	p.t.Helper()
	was, err := versions.ReadManifest(p.places.Package)
	if err == nil {
		require.NoError(p.t, os.MkdirAll(p.places.Previous, 0o700))
		require.NoError(p.t, os.RemoveAll(p.previous(was.Version)))
		require.NoError(p.t, os.Rename(p.places.Package, p.previous(was.Version)))
		require.NoError(p.t, os.WriteFile(filepath.Join(p.places.Previous, ".replaced"), []byte(was.Version+"\n"), 0o600))
	}
	versionstest.Write(p.t, p.places.Package, manifest(version, edits), "", nil)
	require.NoError(p.t, launch.NewLauncher(p.places, p, time.Now).PrunePrevious())
}

func (p *pc) previous(version string) string { return filepath.Join(p.places.Previous, version) }

// unpack puts a version in the person's folder, as a download does.
func (p *pc) unpack(version string, edits ...edit) string {
	p.t.Helper()
	dir := filepath.Join(p.places.Versions, version)
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	versionstest.Write(p.t, dir, manifest(version, edits), "", p.key)
	return dir
}

// damage has a version in the person's folder be other than was signed.
func (p *pc) damage(version string) {
	p.t.Helper()
	path := filepath.Join(p.places.Versions, version, versions.Gateway)
	require.NoError(p.t, os.Chmod(path, 0o700)) //nolint:gosec // the case
	require.NoError(p.t, os.WriteFile(path, []byte("sluice of 9.9.9"), 0o600))
	require.NoError(p.t, os.Chmod(path, 0o500)) //nolint:gosec // the case
}

func (p *pc) turnOn(part launch.Part, version string) {
	p.t.Helper()
	require.NoError(p.t, p.launcher().TurnOn(part, version))
}

// press unpacks a version and turns it on.
func (p *pc) press(part launch.Part, version string, edits ...edit) {
	p.t.Helper()
	p.unpack(version, edits...)
	p.turnOn(part, version)
}

// program is one that was started and runs.
type program struct {
	*pc
	launch.Program
	pid int
}

func (p *pc) start(part launch.Part) program {
	p.t.Helper()
	got, err := p.launcher().Start(part)
	require.NoError(p.t, err)
	assert.Equal(p.t, string(part), filepath.Base(got.Path))
	return program{p, got, p.pid}
}

func (r program) env(name string) string {
	for _, v := range slices.Backward(r.Env) {
		if value, ok := strings.CutPrefix(v, name+"="); ok {
			return value
		}
	}
	return ""
}

func (r program) mark(name, content string) {
	r.t.Helper()
	require.NoError(r.t, os.WriteFile(filepath.Join(r.env(launch.EnvRun), name), []byte(content), 0o600))
}

// ready marks that the program does its work.
func (r program) ready() program { r.mark("ready", ""); return r }

// die ends the program with no word.
func (r program) die() { delete(r.alive, r.pid) }

// quit ends it as it was told to, after a time.
func (r program) quit(after time.Duration) {
	r.mark("ended", fmt.Sprint(int(after.Seconds())))
	r.die()
}

// pass has a started version pass its trial.
func (r program) pass() {
	r.ready().mark("passed", "")
	r.quit(time.Hour)
}

func (p *pc) state() launch.State {
	p.t.Helper()
	var s launch.State
	for part, into := range map[launch.Part]*launch.PartState{launch.App: &s.App, launch.Daemon: &s.Daemon} {
		raw, err := os.ReadFile(p.statePath(part))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		require.NoError(p.t, err)
		require.NoError(p.t, json.Unmarshal(raw, into))
	}
	return s
}

func (p *pc) statePath(part launch.Part) string {
	return filepath.Join(p.places.State, string(part), "state.json")
}

func TestStart_Chooses(t *testing.T) {
	off := func(p *pc) {
		require.NoError(p.t, os.WriteFile(p.places.Conf, []byte("in-app-updates = off\n"), 0o600))
	}
	tests := []struct {
		name string
		do   func(*pc)
		want string
	}{
		{"the package's alone", func(*pc) {}, "1.0.0"},
		{"not one that is only unpacked", func(p *pc) { p.unpack("1.1.0") }, "1.0.0"},
		{"the one turned on, where it is newer", func(p *pc) { p.press(launch.App, "1.1.0") }, "1.1.0"},
		{"not one turned on for the other part", func(p *pc) { p.press(launch.Daemon, "1.1.0") }, "1.0.0"},
		{"the package's, where it is newer", func(p *pc) { p.press(launch.App, "1.1.0"); p.install("1.2.0") }, "1.2.0"},
		{"a release over its candidate", func(p *pc) { p.press(launch.App, "1.2.0-rc.2"); p.install("1.2.0") }, "1.2.0"},
		{"not one whose file changed", func(p *pc) {
			p.press(launch.App, "1.1.0")
			p.damage("1.1.0")
		}, "1.0.0"},
		{"not one that is gone", func(p *pc) {
			p.press(launch.App, "1.1.0")
			require.NoError(p.t, os.RemoveAll(filepath.Join(p.places.Versions, "1.1.0")))
		}, "1.0.0"},
		{"not one that needs a later system part", func(p *pc) {
			later := func(m *versions.Manifest) { m.SystemPart = 2 }
			p.install("1.0.0", later)
			p.press(launch.App, "1.1.0", later)
			p.install("1.0.1")
		}, "1.0.1"},
		{"not where updates in the app are off", func(p *pc) { p.press(launch.App, "1.1.0"); off(p) }, "1.0.0"},
		{"not above a package that went down", func(p *pc) { p.press(launch.App, "1.1.0"); p.start(launch.App).pass(); p.install("0.9.0") }, "0.9.0"},
		{"one turned on after the package went down", func(p *pc) {
			p.press(launch.App, "1.1.0")
			p.start(launch.App).pass()
			p.install("0.9.0")
			p.start(launch.App).pass()
			p.press(launch.App, "0.9.5")
		}, "0.9.5"},
		{"not one below the highest that ran", func(p *pc) {
			p.press(launch.App, "1.1.0")
			p.start(launch.App).pass()
			// The state as code of the person's could leave it.
			p.unpack("1.0.5")
			p.edit(func(s *launch.State) { s.App.On, s.App.EverOn = "1.0.5", append(s.App.EverOn, "1.0.5") })
		}, "1.1.0"},
		{"not one that follows a later version", func(p *pc) {
			p.start(launch.App).pass()
			p.unpack("1.1.0", func(m *versions.Manifest) { m.Follows = "1.0.5" })
			p.edit(func(s *launch.State) { s.App.On, s.App.EverOn = "1.1.0", []string{"1.1.0"} })
		}, "1.0.0"},
		{"the package's, where the state cannot be read", func(p *pc) {
			p.press(launch.App, "1.1.0")
			require.NoError(p.t, os.WriteFile(p.statePath(launch.App), []byte("{"), 0o600))
		}, "1.0.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPC(t)
			p.install("1.0.0")
			tt.do(p)
			got := p.start(launch.App)
			assert.Equal(t, tt.want, got.Version)
			body, err := os.ReadFile(got.Path)
			require.NoError(t, err)
			assert.Equal(t, "garam-desktop of "+tt.want, string(body))
		})
	}
}

func (p *pc) edit(do func(*launch.State)) {
	p.t.Helper()
	s := p.state()
	do(&s)
	raw, err := json.Marshal(s.App)
	require.NoError(p.t, err)
	require.NoError(p.t, os.WriteFile(p.statePath(launch.App), raw, 0o600))
}

func TestReport(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.App).ready().quit(time.Minute)
	p.press(launch.App, "1.1.0")
	p.edit(func(s *launch.State) { s.App.Refused = []launch.Refusal{{Version: "1.0.5"}} })
	got, err := p.launcher().Report()
	require.NoError(t, err)
	assert.Equal(t, versions.Report{
		Allowed: true, Folder: p.places.Versions, Package: "1.0.0", SystemPart: 1,
		App:    versions.PartReport{On: "1.1.0", Highest: "1.0.0", Current: "1.0.0", Next: "1.1.0", Refused: []string{"1.0.5"}},
		Daemon: versions.PartReport{Next: "1.0.0", Refused: []string{}},
	}, got)

	require.NoError(t, os.WriteFile(p.places.Conf, []byte("in-app-updates = off\n"), 0o600))
	got, err = p.launcher().Report()
	require.NoError(t, err)
	assert.False(t, got.Allowed)
	assert.Equal(t, "1.0.0", got.App.Next)

	p.install("0.9.0")
	got, err = p.launcher().Report()
	require.NoError(t, err)
	assert.Equal(t, "0.9.0", got.App.Next, "the package went down since the last start")
}

func TestTryAgain(t *testing.T) {
	undone := func(p *pc) string {
		t.Helper()
		got, err := p.launcher().Report()
		require.NoError(t, err)
		return got.App.Undone
	}
	for name, bring := range map[string]func(p *pc, version string){
		"the package's version": func(p *pc, v string) { p.install(v) },
		"one of the person's":   func(p *pc, v string) { p.press(launch.App, v) },
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t)
			p.install("1.0.0")
			p.start(launch.App).pass()
			bring(p, "1.1.0")
			p.start(launch.App).die()
			assert.Empty(t, undone(p), "one bad end undoes nothing")
			p.start(launch.App).die()
			p.start(launch.App).ready()
			require.Equal(t, "1.0.0", p.state().App.Current)
			assert.Equal(t, "1.1.0", undone(p))

			require.NoError(t, p.launcher().TryAgain(launch.App, "1.1.0"))
			assert.Empty(t, undone(p))
			p.alive = map[int]bool{}
			again := p.start(launch.App)
			assert.Equal(t, "1.1.0", again.Version)
			assert.Equal(t, "600", again.env(launch.EnvTrial), "the trial is a new one")
			require.Len(t, p.state().App.Copies, 1, "on a copy of the data of its own")
			again.die()
			assert.Equal(t, "1.1.0", p.start(launch.App).Version, "no failure of before is counted")
			p.alive = map[int]bool{}
			assert.Equal(t, "1.0.0", p.start(launch.App).Version)
			assert.Equal(t, "1.1.0", undone(p), "it failed again")
		})
	}
	t.Run("a later version is the repair", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.install("1.1.0")
		p.start(launch.App).die()
		p.start(launch.App).die()
		p.start(launch.App).quit(time.Minute)
		p.install("1.2.0")
		assert.Empty(t, undone(p))
	})
	t.Run("and so is a later package over one of the person's", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.press(launch.App, "1.1.0")
		p.start(launch.App).die()
		p.start(launch.App).die()
		p.start(launch.App).quit(time.Minute)
		require.Equal(t, "1.1.0", undone(p))
		p.install("1.2.0")
		require.Equal(t, "1.2.0", p.start(launch.App).Version)
		assert.Empty(t, undone(p))
	})
	t.Run("a version that was not undone stays as it is", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		before := p.state()
		require.NoError(t, p.launcher().TryAgain(launch.App, "1.0.0"))
		assert.Equal(t, before, p.state())
	})
}

// The version that was undone took the place of the one that passed as
// the one turned on: that one is still newer than the package's.
func TestStart_GoesBackToTheVersionThatPassedAndNotToAnOlderPackage(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.App).pass()
	p.press(launch.App, "1.1.0")
	p.start(launch.App).pass()
	p.press(launch.App, "1.2.0")
	p.start(launch.App).die()
	p.start(launch.App).die()
	back := p.start(launch.App)
	assert.Equal(t, "1.1.0", back.Version)
	back.ready().quit(time.Second)

	p.install("1.3.0")
	assert.Equal(t, "1.3.0", p.start(launch.App).Version, "a newer package is run all the same")
}

func TestTurnOn_ThePackagesVersionThatRunsIsOnAlready(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.App).pass()
	require.NoError(t, p.launcher().TurnOn(launch.App, "1.0.0"))
	again := p.start(launch.App)
	assert.Equal(t, "1.0.0", again.Version)
	again.ready().quit(time.Second)

	p.press(launch.App, "1.1.0")
	p.start(launch.App).pass()
	require.Error(t, p.launcher().TurnOn(launch.App, "1.0.0"), "a later one runs")
	assert.Equal(t, "1.1.0", p.start(launch.App).Version)
}

func TestTurnOn_Refuses(t *testing.T) {
	tests := []struct {
		name string
		do   func(*pc)
		says string
	}{
		{"one that is not there", func(*pc) {}, "no such file"},
		{"one that is not signed", func(p *pc) {
			versionstest.Write(p.t, filepath.Join(p.places.Versions, "1.1.0"), versionstest.Manifest("1.1.0"), "", versionstest.Key(p.t, p.now.Add(-time.Hour), 0))
		}, "not signed"},
		{"one that follows a later version", func(p *pc) { p.unpack("1.1.0", func(m *versions.Manifest) { m.Follows = "1.0.5" }) }, "follows none below 1.0.5"},
		{"one below the highest that ran", func(p *pc) {
			p.press(launch.App, "1.2.0")
			p.start(launch.App).pass()
			p.unpack("1.1.0")
		}, "below 1.2.0"},
		{"one that was undone", func(p *pc) {
			p.press(launch.App, "1.1.0")
			p.start(launch.App).die()
			p.start(launch.App).die()
			p.start(launch.App).die()
		}, "it was undone"},
		{"any where updates in the app are off", func(p *pc) {
			p.unpack("1.1.0")
			require.NoError(p.t, os.WriteFile(p.places.Conf, []byte("in-app-updates=no\n"), 0o600))
		}, "are off"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPC(t)
			p.install("1.0.0")
			p.start(launch.App).pass()
			tt.do(p)
			assert.ErrorContains(t, p.launcher().TurnOn(launch.App, "1.1.0"), tt.says)
			assert.NotEqual(t, "1.1.0", p.start(launch.App).Version)
		})
	}
}

func TestStart_GoesBackAtTheSecondBadEnd(t *testing.T) {
	die := func(r program) { r.die() }
	readyDie := func(r program) { r.ready().die() }
	late := func(r program) { r.quit(25 * time.Second) }
	quit := func(after time.Duration) func(program) {
		return func(r program) { r.ready().quit(after) }
	}
	// GNOME ends the screen before the app can tell that it ends.
	signOut := func(r program) { r.ready().die(); r.session += "+" }
	noPower := func(r program) { r.ready().die(); r.boot, r.session = r.boot+"+", r.session+"+" }
	tests := []struct {
		name string
		part launch.Part
		ends []func(program)
		want string
	}{
		{"dead before it was ready", launch.Daemon, []func(program){die, die}, "1.0.0"},
		{"told to end since it was not ready in time", launch.Daemon, []func(program){late, late}, "1.0.0"},
		{"dead after it was ready", launch.Daemon, []func(program){readyDie, readyDie}, "1.0.0"},
		{"one bad end", launch.Daemon, []func(program){die}, "1.1.0"},
		{"quits", launch.App, []func(program){
			quit(time.Minute), func(r program) { r.quit(time.Second) }, quit(time.Hour),
		}, "1.1.0"},
		{"a quit between two bad ends", launch.App, []func(program){die, quit(time.Minute), die}, "1.1.0"},
		{"two bad ends after a quit", launch.App, []func(program){quit(time.Minute), readyDie, readyDie}, "1.0.0"},
		{"closed at once between two bad ends", launch.App, []func(program){die, func(r program) { r.quit(time.Second) }, die}, "1.0.0"},
		{"one bad end, its time, and others", launch.App, []func(program){die, quit(10 * time.Minute), die, die}, "1.1.0"},
		{"bad ends after it passed", launch.App, []func(program){func(r program) { r.ready().mark("passed", ""); r.die() }, die, die}, "1.1.0"},
		{"signed out twice", launch.App, []func(program){signOut, signOut}, "1.1.0"},
		{"a sign-out between two bad ends", launch.App, []func(program){readyDie, signOut, readyDie}, "1.0.0"},
		{"signed out before it was ready", launch.App, []func(program){
			func(r program) { r.die(); r.session = "2" }, func(r program) { r.die(); r.session = "3" },
		}, "1.0.0"},
		{"dead where no sign-in is known", launch.App, []func(program){
			func(r program) { r.ready().die(); r.session = "" }, readyDie, readyDie,
		}, "1.1.0"},
		{"no power twice", launch.App, []func(program){noPower, noPower}, "1.1.0"},
		{"no power twice", launch.Daemon, []func(program){noPower, noPower}, "1.1.0"},
		{"a daemon dead over a sign-out", launch.Daemon, []func(program){signOut, signOut}, "1.0.0"},
		{"no power before it was ready, twice", launch.App, []func(program){
			func(r program) { r.die(); r.boot += "+" }, func(r program) { r.die(); r.boot += "+" },
		}, "1.0.0"},
	}
	for _, tt := range tests {
		for _, by := range []string{"press", "package"} {
			t.Run(tt.name+", by the "+by, func(t *testing.T) {
				p := newPC(t)
				p.install("1.0.0")
				p.start(tt.part).pass()
				if by == "press" {
					p.press(tt.part, "1.1.0")
				} else {
					p.install("1.1.0")
				}
				for _, end := range tt.ends {
					r := p.start(tt.part)
					require.Equal(t, "1.1.0", r.Version)
					end(r)
				}
				r := p.start(tt.part)
				assert.Equal(t, tt.want, r.Version)
				if tt.want == "1.0.0" {
					r.ready().die()
					assert.Equal(t, tt.want, p.start(tt.part).Version, "what passed is on no trial")
				}
			})
		}
	}
}

func TestStart_GoesBackTo(t *testing.T) {
	fail := func(p *pc, version string) {
		for range 2 {
			r := p.start(launch.App)
			require.Equal(p.t, version, r.Version)
			r.die()
		}
	}
	// second has 1.2.0 pressed while 1.1.0 is on trial, and fail.
	second := func(t *testing.T) *pc {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.press(launch.App, "1.1.0")
		p.start(launch.App).ready().quit(time.Minute)
		p.press(launch.App, "1.2.0")
		fail(p, "1.2.0")
		return p
	}
	t.Run("the one that ran until then, whose trial goes on", func(t *testing.T) {
		p := second(t)
		r := p.start(launch.App)
		assert.Equal(t, "1.1.0", r.Version)
		assert.Equal(t, "540", r.env(launch.EnvTrial))
		assert.NotEmpty(t, r.env(launch.EnvWasReady))
		r.ready().quit(time.Second)
		assert.Equal(t, "1.1.0", p.start(launch.App).Version, "and stays")
	})
	t.Run("the one that passed, where that one is undone too", func(t *testing.T) {
		p := second(t)
		fail(p, "1.1.0")
		assert.Equal(t, "1.0.0", p.start(launch.App).Version)
	})
	t.Run("the one that passed, where that one is not as it was signed", func(t *testing.T) {
		p := second(t)
		p.damage("1.1.0")
		assert.Equal(t, "1.0.0", p.start(launch.App).Version)
	})
	t.Run("the one that passed, over packages that were never started", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.install("1.1.0")
		p.install("1.2.0")
		fail(p, "1.2.0")
		assert.Equal(t, "1.0.0", p.start(launch.App).Version)
		assert.Equal(t, []string{"1.0.0", "1.1.0"}, names(t, p.places.Previous))
	})
	t.Run("the one that passed, over each package that failed since", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		for _, v := range []string{"1.1.0", "1.2.0", "1.3.0"} {
			p.install(v)
			fail(p, v)
			r := p.start(launch.App)
			assert.Equal(t, "1.0.0", r.Version, "after %s", v)
			r.ready().quit(time.Minute)
		}
		assert.Equal(t, []string{"1.0.0", "1.2.0"}, names(t, p.places.Previous))
	})
	t.Run("a package an administrator went back to, though it failed", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.install("1.1.0")
		fail(p, "1.1.0")
		p.start(launch.App).ready().quit(time.Minute)
		p.install("1.2.0")
		p.start(launch.App).pass()
		p.install("1.1.0")
		fail(p, "1.1.0")
		assert.Equal(t, "1.0.0", p.start(launch.App).Version, "none above the package")
	})
	t.Run("the newest there is, where none passed", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).ready().quit(time.Minute)
		p.edit(func(s *launch.State) { s.App.Passed = "" })
		p.install("1.1.0")
		fail(p, "1.1.0")
		assert.Equal(t, "1.0.0", p.start(launch.App).Version)
	})
	t.Run("a later one once there is one", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.install("1.1.0")
		fail(p, "1.1.0")
		assert.Equal(t, "1.0.0", p.start(launch.App).Version)
		p.alive = map[int]bool{}
		p.install("1.1.1")
		assert.Equal(t, "1.1.1", p.start(launch.App).Version)
	})
	t.Run("nothing, where there is no other", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		for range 5 {
			r := p.start(launch.App)
			assert.Equal(t, "1.0.0", r.Version)
			assert.Empty(t, r.env(launch.EnvTrial))
			r.die()
		}
	})
	t.Run("a package's alone, where updates in the app are off", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.press(launch.App, "1.1.0")
		p.start(launch.App).pass()
		require.NoError(t, os.WriteFile(p.places.Conf, []byte("in-app-updates=off"), 0o600))
		p.install("1.2.0")
		fail(p, "1.2.0")
		assert.Equal(t, "1.0.0", p.start(launch.App).Version)
	})
}

func TestStart_TellsTheProgramOfItsTrial(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.Daemon).pass()
	p.press(launch.Daemon, "1.1.0")

	r := p.start(launch.Daemon)
	assert.Equal(t, "600", r.env(launch.EnvTrial))
	assert.Empty(t, r.env(launch.EnvWasReady))
	assert.Equal(t, "1.0.0", r.env(launch.EnvBefore))
	assert.Equal(t, p.places.Package, r.env(launch.EnvBeforeDir))
	assert.Equal(t, filepath.Join(p.places.Package, "garam-launch"), r.env(launch.EnvTool))
	r.ready().quit(4 * time.Minute)

	r = p.start(launch.Daemon)
	assert.Equal(t, "360", r.env(launch.EnvTrial))
	assert.Equal(t, "1", r.env(launch.EnvWasReady))
	entries, err := os.ReadDir(r.env(launch.EnvRun))
	require.NoError(t, err)
	assert.Empty(t, entries, "the marks of the run before")
	r.pass()

	r = p.start(launch.Daemon)
	assert.Empty(t, r.env(launch.EnvTrial))
	assert.Empty(t, r.env(launch.EnvBefore))
	r.die()

	// One that speaks to no runner of the version before starts its own.
	p.press(launch.Daemon, "1.2.0", func(m *versions.Manifest) { m.RunnerProtocols.Oldest, m.RunnerProtocols.Newest = 2, 2 })
	r = p.start(launch.Daemon)
	assert.Equal(t, "600", r.env(launch.EnvTrial))
	assert.Empty(t, r.env(launch.EnvBefore))
}

func TestStart_AnotherAppJoinsTheOneThatRuns(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.App).pass()
	first := p.start(launch.App).ready()
	p.write(launch.App, "of 1.0.0")
	joins := func(want string, dir string) {
		t.Helper()
		r := p.start(launch.App)
		assert.Equal(t, want, r.Version)
		assert.Equal(t, filepath.Join(dir, versions.App), r.Path)
		assert.Equal(t, []string{launch.EnvJoins + "=1"}, r.Env)
		assert.Empty(t, p.state().App.Copies)
		r.die()
	}
	p.install("1.1.0", forms(2, 2))
	joins("1.0.0", p.previous("1.0.0"))
	// Its version is on disk no more, and any other hands over to it.
	require.NoError(t, os.RemoveAll(p.previous("1.0.0")))
	joins("1.1.0", p.places.Package)
	require.NoError(t, os.RemoveAll(p.launchLock(launch.App)))
	require.NoError(t, os.Mkdir(p.launchLock(launch.App), 0o700))
	joins("1.1.0", p.places.Package)
	require.NoError(t, os.Remove(p.launchLock(launch.App)))

	first.quit(time.Hour)
	r := p.start(launch.App)
	assert.Equal(t, "1.1.0", r.Version)
	assert.NotEmpty(t, r.env(launch.EnvRun))
}

// launchLock is the file a start of part is alone by.
func (p *pc) launchLock(part launch.Part) string {
	return filepath.Join(p.places.State, string(part), "lock")
}

func TestStart_WaitsForAnAppThatIsEnding(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	first := p.start(launch.App).ready()
	first.mark("ended", "60")
	waited := 0
	p.waits = func() {
		if waited++; waited == 3 {
			first.die()
		}
	}
	assert.NotEmpty(t, p.start(launch.App).env(launch.EnvRun), "a start of its own")
	assert.Equal(t, 3, waited)
}

func TestStart_NobodyWaitsForTheOtherPart(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.App).pass()
	p.write(launch.App, "of 1.0.0")
	p.press(launch.App, "1.1.0")
	other := make(chan error, 1)
	p.after = func() {
		// The app's data is being copied.
		p.after = nil
		l := launch.NewLauncher(p.places, launch.Linux{}, time.Now)
		go func() {
			_, one := l.Start(launch.Daemon)
			_, two := l.Runner("1.0.0")
			other <- errors.Join(one, two)
		}()
		select {
		case err := <-other:
			assert.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Error("the daemon and a runner wait for the app")
		}
	}
	assert.Equal(t, "1.1.0", p.start(launch.App).Version)
	assert.Nil(t, p.after, "nothing was copied")
}

// TestStart_WhereNothingCanBeWritten holds that a start goes on without
// the launcher's record, on a version known to run on the data.
func TestStart_WhereNothingCanBeWritten(t *testing.T) {
	tests := []struct {
		name string
		do   func(*pc)
		want string
	}{
		{"the package's, at its first start", func(*pc) {}, "1.0.0"},
		{"not a package that was undone", func(p *pc) {
			p.start(launch.App).pass()
			p.install("1.1.0")
			for range 2 {
				p.start(launch.App).die()
			}
			p.start(launch.App).ready().quit(time.Minute)
		}, "1.0.0"},
		{"not a package whose second bad end was not read yet", func(p *pc) {
			p.start(launch.App).pass()
			p.install("1.1.0")
			for range 2 {
				p.start(launch.App).die()
			}
		}, "1.0.0"},
		{"not a package that never ran", func(p *pc) {
			p.start(launch.App).pass()
			p.install("1.1.0")
		}, "1.0.0"},
		{"the one that passed, over one on trial", func(p *pc) {
			p.start(launch.App).pass()
			p.install("1.1.0")
			p.start(launch.App).ready().quit(time.Minute)
		}, "1.0.0"},
		{"the one on trial, where no other reads its data", func(p *pc) {
			p.start(launch.App).pass()
			p.install("1.1.0", forms(5, 5))
			p.start(launch.App).ready().quit(time.Minute)
		}, "1.1.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPC(t)
			p.install("1.0.0")
			tt.do(p)
			require.NoError(t, os.MkdirAll(filepath.Join(p.places.State, versions.App), 0o700))
			require.NoError(t, os.RemoveAll(p.launchLock(launch.App)))
			require.NoError(t, os.Mkdir(p.launchLock(launch.App), 0o700))
			r := p.start(launch.App)
			assert.Equal(t, tt.want, r.Version)
			assert.Empty(t, r.Env)
		})
	}
	t.Run("none, where the only one that reads the data was undone", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.edit(func(s *launch.State) {
			s.App.Data = &versions.Form{OldestReader: 5, Writes: 5}
		})
		require.NoError(t, os.Remove(p.launchLock(launch.App)))
		require.NoError(t, os.Mkdir(p.launchLock(launch.App), 0o700))
		_, err := p.launcher().Start(launch.App)
		require.ErrorIs(t, err, launch.ErrData)
	})
}

func TestStart_ACutAfterAQuitIsNoFailure(t *testing.T) {
	cut := 0
	for nth := 1; ; nth++ {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.press(launch.App, "1.1.0")
		p.start(launch.App).ready().quit(time.Minute)
		was := p.cut(launch.App, nth)
		// What the launcher began and did not become left no mark at all, and
		// the version was ready once.
		assert.Equal(t, "540", p.start(launch.App).env(launch.EnvTrial), "cut after step %d", nth)
		assert.Zero(t, p.state().App.Trial.BadEnds, "cut after step %d", nth)
		if !was {
			break
		}
		cut++
	}
	assert.Positive(t, cut)
}

// hand has the app that runs as old start the launcher for the one
// after it, as a press does.
func (p *pc) hand(old program, undoes string) program {
	p.t.Helper()
	if undoes == "" {
		old.mark("ended", "60")
	}
	l := p.launcher()
	l.Follows(old.pid, undoes)
	got, err := l.Start(launch.App)
	require.NoError(p.t, err)
	assert.Empty(p.t, program{p, got, p.pid}.env(launch.EnvJoins), "it waits for nothing and joins nobody")
	return program{p, got, p.pid}
}

func TestStart_TakesOverAtAPress(t *testing.T) {
	press := func(t *testing.T) (*pc, program) {
		p := newPC(t)
		p.waits = func() { t.Error("it waits for the app that started it") }
		p.install("1.0.0")
		old := p.start(launch.App).ready()
		old.mark("passed", "")
		p.write(launch.App, "of 1.0.0")
		p.press(launch.App, "1.1.0")
		return p, old
	}
	t.Run("the new version runs beside the old one", func(t *testing.T) {
		p, old := press(t)
		fresh := p.hand(old, "")
		assert.Equal(t, "1.1.0", fresh.Version)
		assert.NotEmpty(t, fresh.env(launch.EnvTrial))
		assert.Contains(t, names(t, filepath.Join(p.places.State, "running")), fmt.Sprint(old.pid), "the old one's version stays while it runs")
		fresh.ready()
		old.die()
		joins := p.start(launch.App)
		assert.Equal(t, "1.1.0", joins.Version)
		assert.NotEmpty(t, joins.env(launch.EnvJoins))
	})
	t.Run("one that did not show is undone at once, with its data", func(t *testing.T) {
		p, old := press(t)
		fresh := p.hand(old, "")
		p.write(launch.App, "of 1.1.0")
		fresh.die()
		again := p.hand(old, "1.1.0")
		assert.Equal(t, "1.0.0", again.Version)
		assert.Equal(t, "of 1.0.0, of 1.0.0", p.read(launch.App))
		again.ready()
		old.die()
		again.quit(time.Minute)
		assert.Equal(t, "1.0.0", p.start(launch.App).Version)
		report, err := p.launcher().Report()
		require.NoError(t, err)
		assert.Equal(t, "1.1.0", report.App.Undone)
	})
	t.Run("one whose launcher ended as it copied the data is not picked again", func(t *testing.T) {
		p, old := press(t)
		old.mark("ended", "60")
		cut := errors.New("ended here")
		p.after = func() { panic(cut) }
		assert.PanicsWithValue(t, cut, func() {
			l := p.launcher()
			l.Follows(old.pid, "")
			_, _ = l.Start(launch.App)
		})
		p.after = nil
		assert.Nil(t, p.state().App.Trial, "nothing of it was written down")
		again := p.hand(old, "1.1.0")
		assert.Equal(t, "1.0.0", again.Version)
		assert.Equal(t, "of 1.0.0, of 1.0.0", p.read(launch.App))
		again.ready()
		old.die()
		again.quit(time.Minute)
		assert.Equal(t, "1.1.0", p.start(launch.App).Version, "it never ran, and has its trial at the next start")
	})
	t.Run("only the one that is named", func(t *testing.T) {
		p, old := press(t)
		p.hand(old, "").die()
		assert.Equal(t, "1.1.0", p.hand(old, "1.2.0").Version, "one bad end of two")
	})
	t.Run("another app that runs is joined", func(t *testing.T) {
		p, old := press(t)
		l := p.launcher()
		l.Follows(old.pid+1000, "")
		got, err := l.Start(launch.App)
		require.NoError(t, err)
		assert.Contains(t, got.Env, launch.EnvJoins+"=1")
	})
	t.Run("the daemon is judged as ever", func(t *testing.T) {
		p, _ := press(t)
		p.start(launch.Daemon).pass()
		p.press(launch.Daemon, "1.1.0")
		p.start(launch.Daemon).die()
		l := p.launcher()
		l.Follows(1, "1.1.0")
		got, err := l.Start(launch.Daemon)
		require.NoError(t, err)
		assert.Equal(t, "1.1.0", got.Version)
	})
}

func TestSettle_EndsTheTrialOfAProgramThatRunsOn(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.App).pass()
	p.write(launch.App, "of 1.0.0")
	p.press(launch.App, "1.1.0")
	p.unpack("1.2.0")
	r := p.start(launch.App).ready()
	require.NoError(t, p.launcher().Settle())
	require.Len(t, p.state().App.Copies, 1, "it has not passed yet")
	copies := filepath.Join(p.places.State, versions.App, "copies")
	assert.NotEmpty(t, names(t, copies))

	r.mark("passed", "")
	require.NoError(t, p.launcher().Settle())
	assert.Equal(t, "1.1.0", p.state().App.Passed)
	assert.Empty(t, p.state().App.Copies)
	assert.Empty(t, names(t, copies))
	r.die()
	assert.Equal(t, "1.1.0", p.start(launch.App).Version, "it passed, however it ended")
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var all []string
	for _, e := range entries {
		all = append(all, e.Name())
	}
	return all
}

func TestTidy_KeepsWhatRunsAndWhatWaits(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	for _, v := range []string{"1.1.0", "1.2.0", "1.3.0", "1.4.0"} {
		for _, part := range []launch.Part{launch.App, launch.Daemon} {
			p.press(part, v)
			if v == "1.2.0" && part == launch.Daemon {
				// A runner of this one stays to the end.
				p.start(part).pass()
				_, err := p.launcher().Runner("1.2.0")
				require.NoError(t, err)
				continue
			}
			p.start(part).pass()
		}
	}
	// The one that passed before the last stays as well.
	p.unpack("1.2.5")
	p.unpack("1.5.0")
	require.NoError(t, os.MkdirAll(filepath.Join(p.places.Versions, ".1.6.0.part"), 0o700))
	p.start(launch.App).pass()
	p.start(launch.Daemon).pass()
	assert.Equal(t, []string{".1.6.0.part", "1.2.0", "1.3.0", "1.4.0", "1.5.0"}, names(t, p.places.Versions))
}

func TestTidy_WhereTheAppAloneIsUpdated(t *testing.T) {
	t.Run("the last two stay", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.Daemon).pass()
		for _, v := range []string{"1.1.0", "1.2.0", "1.3.0", "1.4.0", "1.5.0"} {
			p.press(launch.App, v)
			p.start(launch.App).pass()
		}
		p.start(launch.App)
		assert.Equal(t, []string{"1.4.0", "1.5.0"}, names(t, p.places.Versions))
	})
	t.Run("the daemon's stays", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.press(launch.Daemon, "1.1.0")
		p.start(launch.Daemon)
		for _, v := range []string{"1.1.0", "1.2.0", "1.3.0", "1.4.0", "1.5.0"} {
			p.press(launch.App, v)
			p.start(launch.App).pass()
		}
		p.start(launch.App)
		assert.Equal(t, []string{"1.1.0", "1.4.0", "1.5.0"}, names(t, p.places.Versions))
	})
	t.Run("the one a trial goes back to stays", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		for _, v := range []string{"1.1.0", "1.2.0", "1.3.0"} {
			p.press(launch.App, v)
			p.start(launch.App).pass()
		}
		p.press(launch.App, "1.4.0")
		p.start(launch.App)
		assert.Equal(t, []string{"1.2.0", "1.3.0", "1.4.0"}, names(t, p.places.Versions))
	})
}

func TestBrought_DropsTheDownloadsBeforeIt(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.App).pass()
	for _, v := range []string{"1.1.0", "1.2.0", "1.3.0", "1.4.0", "1.5.0"} {
		p.unpack(v)
		require.NoError(t, p.launcher().Brought(v))
	}
	assert.Equal(t, []string{"1.5.0"}, names(t, p.places.Versions))

	// One that was pressed waits for the next start.
	p.turnOn(launch.App, "1.5.0")
	p.unpack("1.6.0")
	require.NoError(t, p.launcher().Brought("1.6.0"))
	p.unpack("1.7.0")
	require.NoError(t, os.Remove(filepath.Join(p.places.Versions, "1.7.0", versions.Gateway)))
	require.Error(t, p.launcher().Brought("1.7.0"), "one that is not whole takes the place of none")
	assert.Equal(t, []string{"1.5.0", "1.6.0", "1.7.0"}, names(t, p.places.Versions))
}

// An administrator put an older package back, and the person takes the
// version once more that ran before.
func TestBrought_KeepsAVersionThatRanHereBefore(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.App).pass()
	p.press(launch.App, "1.1.0")
	p.start(launch.App).pass()
	p.install("1.2.0")
	p.start(launch.App).pass()
	p.start(launch.Daemon).pass()
	p.install("1.0.0")
	p.start(launch.App).pass()
	p.start(launch.Daemon).pass()

	p.unpack("1.1.0")
	require.NoError(t, p.launcher().Brought("1.1.0"))
	p.start(launch.Daemon).pass()
	require.Contains(t, names(t, p.places.Versions), "1.1.0")
	p.turnOn(launch.App, "1.1.0")
	assert.Equal(t, "1.1.0", p.start(launch.App).Version)
}

func TestTidy_DropsWhatWasBegunOfAVersionThatRunsOrIsPast(t *testing.T) {
	p := newPC(t)
	p.install("1.1.0")
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		require.NoError(t, os.MkdirAll(filepath.Join(p.places.Versions, versions.Coming+v), 0o700))
	}
	p.start(launch.Daemon)
	assert.Len(t, names(t, p.places.Versions), 3, "it is the app that downloads")
	p.start(launch.App)
	assert.Equal(t, []string{versions.Coming + "1.2.0"}, names(t, p.places.Versions))
}

func TestRunner_RunsTheVersionItsDaemonNames(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.press(launch.Daemon, "1.1.0")
	p.unpack("1.2.0")
	p.press(launch.App, "1.3.0")
	dir := func(v string) string { return filepath.Join(p.places.Versions, v, versions.Daemon) }
	for version, want := range map[string]string{
		"":      filepath.Join(p.places.Package, versions.Daemon),
		"1.0.0": filepath.Join(p.places.Package, versions.Daemon),
		"1.1.0": dir("1.1.0"),
	} {
		got, err := p.launcher().Runner(version)
		require.NoError(t, err)
		assert.Equal(t, want, got.Path)
		assert.Empty(t, got.Env)
	}
	// It runs though that it does cannot be written down.
	require.NoError(t, os.RemoveAll(filepath.Join(p.places.State, "running")))
	require.NoError(t, os.WriteFile(filepath.Join(p.places.State, "running"), nil, 0o600))
	got, err := p.launcher().Runner("1.1.0")
	require.NoError(t, err)
	assert.Equal(t, dir("1.1.0"), got.Path)
	for _, version := range []string{"1.2.0", "1.3.0", "9.9.9", "../1.1.0"} {
		_, err := p.launcher().Runner(version)
		assert.Error(t, err, version)
	}
	p.install("1.0.1")
	got, err = p.launcher().Runner("1.0.0")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(p.previous("1.0.0"), versions.Daemon), got.Path)
}

func TestKeeper_RunsTheAppsVersionThatStartedIt(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.press(launch.App, "1.1.0")
	p.press(launch.Daemon, "1.2.0")
	for version, want := range map[string]string{
		"":      filepath.Join(p.places.Package, versions.App),
		"1.0.0": filepath.Join(p.places.Package, versions.App),
		"1.1.0": filepath.Join(p.places.Versions, "1.1.0", versions.App),
	} {
		got, err := p.launcher().Keeper(version)
		require.NoError(t, err)
		assert.Equal(t, want, got.Path)
		assert.Empty(t, got.Env, "it is no start of the app's")
	}
	_, err := p.launcher().Keeper("1.2.0")
	require.Error(t, err, "the daemon's version is none of the app's")
}
