package launch_test

import (
	"encoding/json"
	"fmt"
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
}

func (p *pc) Boot() string    { return p.boot }
func (p *pc) Session() string { return p.session }
func (p *pc) Self() (launch.Process, error) {
	return launch.Process{PID: p.pid, Start: "1", Boot: p.boot}, nil
}
func (p *pc) Alive(r launch.Process) bool { return p.alive[r.PID] && r.Boot == p.boot }

func newPC(t *testing.T) *pc {
	t.Helper()
	dir := t.TempDir()
	p := &pc{t: t, boot: "boot 1", session: "1", pid: 100, alive: map[int]bool{}, now: time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)}
	p.places = launch.SystemPlaces(filepath.Join(dir, "share"), filepath.Join(dir, "state"))
	p.places.Package, p.places.Previous = filepath.Join(dir, "lib", "garam"), filepath.Join(dir, "lib", "garam-previous")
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

// install puts a version of the package in place, and the one before in
// the folder its preinstall links it to.
func (p *pc) install(version string, edits ...edit) {
	p.t.Helper()
	if _, err := os.Stat(p.places.Package); err == nil {
		require.NoError(p.t, os.RemoveAll(p.places.Previous))
		require.NoError(p.t, os.Rename(p.places.Package, p.places.Previous))
	}
	versionstest.Write(p.t, p.places.Package, manifest(version, edits), "", nil)
}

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
	raw, err := os.ReadFile(filepath.Join(p.places.State, "state.json"))
	require.NoError(p.t, err)
	var s launch.State
	require.NoError(p.t, json.Unmarshal(raw, &s))
	return s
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
			path := filepath.Join(p.places.Versions, "1.1.0", versions.Gateway)
			require.NoError(p.t, os.Chmod(path, 0o700)) //nolint:gosec // the case
			require.NoError(p.t, os.WriteFile(path, []byte("sluice of 9.9.9"), 0o600))
			require.NoError(p.t, os.Chmod(path, 0o500)) //nolint:gosec // the case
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
		}, "1.0.0"},
		{"not one that follows a later version", func(p *pc) {
			p.start(launch.App).pass()
			p.unpack("1.1.0", func(m *versions.Manifest) { m.Follows = "1.0.5" })
			p.edit(func(s *launch.State) { s.App.On, s.App.EverOn = "1.1.0", []string{"1.1.0"} })
		}, "1.0.0"},
		{"the package's, where the state cannot be read", func(p *pc) {
			p.press(launch.App, "1.1.0")
			require.NoError(p.t, os.WriteFile(filepath.Join(p.places.State, "state.json"), []byte("{"), 0o600))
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
	raw, err := json.Marshal(s)
	require.NoError(p.t, err)
	require.NoError(p.t, os.WriteFile(filepath.Join(p.places.State, "state.json"), raw, 0o600))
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
	late := func(r program) { r.quit(25 * time.Second) }
	tests := []struct {
		name string
		part launch.Part
		ends []func(program)
		want string
	}{
		{"dead before it was ready", launch.Daemon, []func(program){die, die}, "1.0.0"},
		{"told to end since it was not ready in time", launch.Daemon, []func(program){late, late}, "1.0.0"},
		{"dead after it was ready", launch.Daemon, []func(program){func(r program) { r.ready().die() }, func(r program) { r.ready().die() }}, "1.0.0"},
		{"one bad end", launch.Daemon, []func(program){die}, "1.1.0"},
		{"quits", launch.App, []func(program){
			func(r program) { r.ready().quit(time.Minute) }, func(r program) { r.quit(time.Second) }, func(r program) { r.ready().quit(time.Hour) },
		}, "1.1.0"},
		{"a quit between two bad ends", launch.App, []func(program){die, func(r program) { r.ready().quit(time.Minute) }, die}, "1.0.0"},
		{"one bad end, its time, and another", launch.App, []func(program){die, func(r program) { r.ready().quit(10 * time.Minute) }, die, die}, "1.1.0"},
		{"bad ends after it passed", launch.App, []func(program){func(r program) { r.ready().mark("passed", ""); r.die() }, die, die}, "1.1.0"},
		{"signed out twice", launch.App, []func(program){
			func(r program) { r.ready().die(); r.session = "2" }, func(r program) { r.ready().die(); r.session = "3" },
		}, "1.1.0"},
		{"no power twice", launch.App, []func(program){
			func(r program) { r.ready().die(); r.boot, r.session = "boot 2", "2" }, func(r program) { r.ready().die(); r.boot, r.session = "boot 3", "3" },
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
	t.Run("the one that last passed, over one that did not", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.press(launch.App, "1.1.0")
		p.start(launch.App).ready().quit(time.Minute)
		p.press(launch.App, "1.2.0")
		fail(p, "1.2.0")
		assert.Equal(t, "1.0.0", p.start(launch.App).Version)
	})
	t.Run("the newest on disk after two packages in a row", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.install("1.1.0")
		p.install("1.2.0")
		fail(p, "1.2.0")
		assert.Equal(t, "1.1.0", p.start(launch.App).Version)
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

func TestStart_JoinsOneThatRuns(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.App).pass()
	first := p.start(launch.App).ready()
	p.write(launch.App, "of 1.0.0")
	p.install("1.1.0", forms(2, 2))

	second := p.start(launch.App)
	assert.Equal(t, "1.0.0", second.Version, "the one that writes the data")
	assert.Equal(t, filepath.Join(p.places.Previous, versions.App), second.Path)
	assert.Empty(t, second.env(launch.EnvRun))
	assert.Empty(t, p.state().App.Copies)
	first.quit(time.Hour)
	third := p.start(launch.App)
	assert.Equal(t, "1.0.0", third.Version, "the second still writes")
	second.die()

	// Neither is on disk after another package, so nothing is started
	// beside the one that runs.
	p.install("1.2.0")
	_, err := p.launcher().Start(launch.App)
	require.ErrorIs(t, err, launch.ErrData)
	third.die()
	assert.Equal(t, "1.2.0", p.start(launch.App).Version)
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
	p.unpack("1.3.5")
	p.unpack("1.5.0")
	require.NoError(t, os.MkdirAll(filepath.Join(p.places.Versions, ".1.6.0.part"), 0o700))
	p.start(launch.App).pass()
	p.start(launch.Daemon).pass()
	assert.Equal(t, []string{".1.6.0.part", "1.2.0", "1.4.0", "1.5.0"}, names(t, p.places.Versions))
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
	for _, version := range []string{"1.2.0", "1.3.0", "9.9.9", "../1.1.0"} {
		_, err := p.launcher().Runner(version)
		assert.Error(t, err, version)
	}
	p.install("1.0.1")
	got, err := p.launcher().Runner("1.0.0")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(p.places.Previous, versions.Daemon), got.Path)
}
