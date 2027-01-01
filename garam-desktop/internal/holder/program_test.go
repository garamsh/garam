//go:build unix

package holder

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

// keychain is a Keys in memory.
type keychain struct {
	key         []byte
	reads, adds error
}

func (k *keychain) Read() ([]byte, error) {
	switch {
	case k.reads != nil:
		return nil, k.reads
	case k.key == nil:
		return nil, ErrNoKey
	}
	return bytes.Clone(k.key), nil
}

func (k *keychain) Add(key []byte) error {
	if k.adds != nil {
		return k.adds
	}
	k.key = bytes.Clone(key)
	return nil
}

// systems are a new system and the one before it, where there is one.
type systems struct {
	one bool
	// before is why there is none to go back to, and busy how often it is
	// not kept that one answered.
	before error
	busy   int
	// suspect is a new system that once did not start.
	suspect bool

	mu               sync.Mutex
	answered, failed []string
	runs, left       int
}

func (s *systems) System() (update.LinuxSystem, error) {
	return update.LinuxSystem{Snapshot: "new", DidNotStart: s.suspect}, nil
}

func (s *systems) Before(update.LinuxSystem) (update.LinuxSystem, error) {
	switch {
	case s.one:
		return update.LinuxSystem{}, update.ErrNoSystem
	case s.before != nil:
		return update.LinuxSystem{}, s.before
	}
	return update.LinuxSystem{Snapshot: "old"}, nil
}

func (s *systems) Answered(got update.LinuxSystem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy > 0 {
		s.busy--
		return errors.New("another brings a system")
	}
	s.answered = append(s.answered, got.Snapshot)
	return nil
}

func (s *systems) Failed(got update.LinuxSystem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failed = append(s.failed, got.Snapshot)
	return nil
}

func (s *systems) Runs(update.LinuxSystem) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.left++
	}, nil
}

func (s *systems) didNotStart() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.failed...)
}

func (s *systems) said() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.answered...)
}

// programs are the app's images of garam's programs and, where older
// says so, those of the release before.
type programs struct {
	// app and last are what the command line of each gets.
	app, last string
	older     bool
	// marked has the last image started in place of the app's, which
	// once did not start.
	marked bool

	mu               sync.Mutex
	answered, failed []string
}

func (p *programs) Image(string) (update.LinuxImage, error) {
	own := update.LinuxImage{Path: "app.img", Version: "app", Words: p.app}
	if p.marked {
		return update.LinuxImage{
			Path: "last.img", Version: "last", Words: p.last, Passed: errors.New("did not start"), Own: &own,
		}, nil
	}
	return own, nil
}

func (p *programs) Before(update.LinuxImage) (update.LinuxImage, error) {
	if !p.older || p.marked {
		return update.LinuxImage{}, update.ErrNoPrograms
	}
	return update.LinuxImage{Path: "last.img", Version: "last", Words: p.last}, nil
}

func (p *programs) Answered(got update.LinuxImage) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.answered = append(p.answered, got.Version)
	return nil
}

func (p *programs) Failed(got update.LinuxImage, system string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failed = append(p.failed, got.Version+" with "+system)
	return nil
}

func (p *programs) Runs(update.LinuxImage) (func(), error) { return func() {}, nil }

func (p *programs) said() (answered, failed []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.answered...), append([]string{}, p.failed...)
}

// program holds the machines that next makes, by the system and the
// number of the machine.
type program struct {
	*Program
	s  *systems
	of *programs

	mu      sync.Mutex
	started []string
	logins  string
}

func programOf(t *testing.T, next func(system string, n int, m *linux)) *program {
	t.Helper()
	h := holds(t)
	h.Work = filepath.Join(filepath.Dir(h.Work), "made.img")
	h.Key = nil
	p := &program{s: &systems{}, of: &programs{}, logins: filepath.Join(filepath.Dir(h.Work), "logins.img")}
	p.Program = &Program{
		Holder: h, Logins: p.logins, Keys: &keychain{}, Systems: named{p.s}, Programs: p.of, startAgain: 10 * time.Millisecond,
		OlderMark: filepath.Join(filepath.Dir(h.Work), "programs.older"),
		Machine: func(s Spec) (Machine, error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			assert.Equal(t, h.Work, s.Work)
			assert.Equal(t, p.logins, s.Logins)
			line := strings.TrimSpace(s.CommandLine)
			p.started = append(p.started, line)
			m := newLinux(t)
			m.serves.Store(true)
			next(line, len(p.started), m)
			return m, nil
		},
	}
	return p
}

// named has a machine's command line say which system it is of.
type named struct{ *systems }

func (n named) System() (update.LinuxSystem, error) {
	got, err := n.systems.System()
	got.CommandLine = got.Snapshot
	return got, err
}

func (n named) Before(of update.LinuxSystem) (update.LinuxSystem, error) {
	got, err := n.systems.Before(of)
	got.CommandLine = got.Snapshot
	return got, err
}

func (p *program) starts() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.started...)
}

// holdsUntil runs p until the daemon of system answered, and then ends
// it.
func (p *program) holdsUntil(t *testing.T, system string) {
	t.Helper()
	ctx, end := context.WithCancel(t.Context())
	defer end()
	over := make(chan error, 1)
	go func() { over <- p.Run(ctx) }()
	require.Eventually(t, func() bool { return len(p.s.said()) > 0 }, soon, time.Millisecond)
	end()
	require.NoError(t, <-over)
	assert.Equal(t, []string{system}, p.s.said())
}

func TestProgram_MakesTheDisksAndKeepsTheSystemThatAnswered(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	p.holdsUntil(t, "new")
	assert.Equal(t, []string{"new"}, p.starts())
	for path, size := range map[string]int64{p.Holder.Work: WorkSize, p.Logins: LoginsSize} {
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, size, info.Size())
	}
}

func TestProgram_TriesAStartThatFailedOnceMore(t *testing.T) {
	p := programOf(t, func(_ string, n int, m *linux) {
		if n == 1 {
			m.start = errors.New("the disk is locked")
		}
	})
	p.holdsUntil(t, "new")
	assert.Equal(t, []string{"new", "new"}, p.starts())
}

func TestProgram_GoesBackFromASystemThatDoesNotStart(t *testing.T) {
	for name, fails := range map[string]func(m *linux){
		"its machine": func(m *linux) { m.start = errors.New("no") },
		"its logins":  func(m *linux) { m.answer = failed },
		"its daemon":  func(m *linux) { m.serves.Store(false) },
		"it ends":     func(m *linux) { m.serves.Store(false); time.AfterFunc(50*time.Millisecond, m.ends) },
	} {
		t.Run(name, func(t *testing.T) {
			p := programOf(t, func(system string, _ int, m *linux) {
				if system == "new" {
					fails(m)
				}
			})
			p.answerWithin = 500 * time.Millisecond
			p.hadADaemon(t)
			p.holdsUntil(t, "old")
			assert.Equal(t, []string{"new"}, p.s.didNotStart())
			starts := p.starts()
			assert.Equal(t, "old", starts[len(starts)-1])
			assert.LessOrEqual(t, len(starts), 3)
		})
	}
}

// The system is the signed one, and the programs it opens are named by
// words that come after its own.
func TestProgram_GivesTheMachineTheImageAndItsWords(t *testing.T) {
	var disks []string
	p := programOf(t, func(string, int, *linux) {})
	p.of.app = "garam.programs=abc"
	made := p.Machine
	p.Machine = func(s Spec) (Machine, error) {
		disks = append(disks, s.Programs)
		return made(s)
	}
	p.holdsUntil(t, "new")
	assert.Equal(t, []string{"new garam.programs=abc"}, p.starts())
	assert.Equal(t, []string{"app.img"}, disks)
	require.Eventually(t, func() bool { a, _ := p.of.said(); return len(a) == 1 }, soon, time.Millisecond)
}

// Whether it is the programs or the system that does not start is found
// by what does.
func TestProgram_GoesBackFromWhatDoesNotStart(t *testing.T) {
	for name, c := range map[string]struct {
		starts           string
		system           string
		failed, programs []string
	}{
		"the programs":    {starts: "new last", system: "new", failed: []string{}, programs: []string{"app with new"}},
		"the system":      {starts: "old app", system: "old", failed: []string{"new"}, programs: []string{}},
		"the two of them": {starts: "old last", system: "old", failed: []string{"new"}, programs: []string{"app with old"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := programOf(t, func(line string, _ int, m *linux) { m.serves.Store(line == c.starts) })
			p.of.app, p.of.last, p.of.older = "app", "last", true
			p.answerWithin = 300 * time.Millisecond
			p.hadADaemon(t)
			p.holdsUntil(t, c.system)
			assert.Equal(t, c.failed, p.s.didNotStart())
			_, failed := p.of.said()
			assert.Equal(t, c.programs, failed)
			starts := p.starts()
			assert.Equal(t, c.starts, starts[len(starts)-1])
		})
	}
}

func TestProgram_SaysThatWhatRunsIsFromBeforeTheApp(t *testing.T) {
	for name, c := range map[string]struct {
		starts string
		older  bool
	}{
		"the app's":      {starts: "new app", older: false},
		"the one before": {starts: "new last", older: true},
	} {
		t.Run(name, func(t *testing.T) {
			p := programOf(t, func(line string, _ int, m *linux) { m.serves.Store(line == c.starts) })
			p.of.app, p.of.last, p.of.older = "app", "last", true
			p.answerWithin = 300 * time.Millisecond
			p.hadADaemon(t)
			// What a holder before this one left is not of this one.
			require.NoError(t, os.WriteFile(p.OlderMark, nil, 0o600))
			p.holdsUntil(t, "new")
			_, err := os.Stat(p.OlderMark)
			assert.Equal(t, c.older, err == nil)
		})
	}
}

// An image that once did not start is tried again where the one gone back
// to does not answer.
func TestProgram_TriesTheAppsImageAgainWhereTheOneBeforeDoesNotAnswer(t *testing.T) {
	p := programOf(t, func(line string, _ int, m *linux) { m.serves.Store(line == "new app") })
	p.of.app, p.of.last, p.of.marked = "app", "last", true
	p.s.one = true
	p.answerWithin = 300 * time.Millisecond
	p.hadADaemon(t)
	p.holdsUntil(t, "new")
	assert.Equal(t, []string{"new last", "new app"}, p.starts())
	_, failed := p.of.said()
	assert.Empty(t, failed)
}

// A disk of the logins that does not open says nothing of the programs,
// which have not run.
func TestProgram_BlamesNoProgramsForTheDiskOfTheLogins(t *testing.T) {
	for name, c := range map[string]struct {
		one    bool
		before error
		// unread is how many machines say that the disk does not open.
		unread int
		starts []string
		aside  int
		fails  bool
	}{
		"only system":     {one: true, unread: 1, starts: []string{"new app", "new app"}, aside: 1},
		"not read before": {before: update.ErrChanged, unread: 9, starts: []string{"new app"}, fails: true},
		"two systems":     {unread: 2, starts: []string{"new app", "old app", "old app"}, aside: 1},
	} {
		t.Run(name, func(t *testing.T) {
			p := programOf(t, func(_ string, n int, m *linux) {
				if n <= c.unread {
					m.answer = unreadable
				}
			})
			p.of.app, p.of.last, p.of.older = "app", "last", true
			p.s.one, p.s.before = c.one, c.before
			if c.fails {
				_, over := p.goes(t)
				require.ErrorIs(t, came(t, over), ErrLogins)
			} else {
				p.holdsUntil(t, strings.Fields(c.starts[len(c.starts)-1])[0])
			}
			assert.Equal(t, c.starts, p.starts())
			assert.Len(t, aside(t, p), c.aside)
			_, failed := p.of.said()
			assert.Empty(t, failed)
		})
	}
}

// Without an image of the programs there is no Linux to start.
func TestProgram_StartsNothingWithoutThePrograms(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	p.Programs = none{p.of}
	require.ErrorIs(t, p.Run(t.Context()), update.ErrNoPrograms)
	assert.Empty(t, p.starts())
}

type none struct{ *programs }

func (none) Image(string) (update.LinuxImage, error) {
	return update.LinuxImage{}, update.ErrNoPrograms
}

// There is nothing to go back to, and the person may not have set the
// bots up yet.
func TestProgram_WaitsForTheDaemonOfTheOnlySystem(t *testing.T) {
	var machine *linux
	p := programOf(t, func(_ string, _ int, m *linux) { m.serves.Store(false); machine = m })
	p.s.one, p.answerWithin = true, 20*time.Millisecond
	ctx, end := context.WithCancel(t.Context())
	defer end()
	over := make(chan error, 1)
	go func() { over <- p.Run(ctx) }()
	select {
	case err := <-over:
		require.Fail(t, "it was ended", err)
	case <-time.After(300 * time.Millisecond):
	}
	assert.Empty(t, p.s.said())
	p.mu.Lock()
	machine.serves.Store(true)
	p.mu.Unlock()
	require.Eventually(t, func() bool { return len(p.s.said()) == 1 }, soon, time.Millisecond)
	end()
	require.NoError(t, <-over)
}

// hadADaemon makes the disk of the work one that a daemon answered from.
func (p *program) hadADaemon(t *testing.T) {
	t.Helper()
	require.NoError(t, MakeWork(p.Holder.Work, WorkSize))
	require.NoError(t, os.WriteFile(p.daemonMark(), nil, 0o600))
}

func aside(t *testing.T, p *program) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(filepath.Dir(p.logins), "logins-*.img"))
	require.NoError(t, err)
	return found
}

func TestProgram_PutsAsideALoginsDiskThatTheKeyDoesNotOpen(t *testing.T) {
	p := programOf(t, func(_ string, n int, m *linux) {
		if n == 1 {
			m.answer = unreadable
		}
	})
	p.s.one = true
	require.NoError(t, MakeLogins(p.logins))
	f, err := os.OpenFile(p.logins, os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.WriteString("the logins of before")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	p.holdsUntil(t, "new")
	kept := aside(t, p)
	require.Len(t, kept, 1)
	start := make([]byte, len("the logins of before"))
	f, err = os.Open(kept[0])
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	_, err = f.Read(start)
	require.NoError(t, err)
	assert.Equal(t, "the logins of before", string(start))
}

// A new system may be what cannot read it.
func TestProgram_PutsNoLoginsAsideForANewSystemAlone(t *testing.T) {
	p := programOf(t, func(system string, _ int, m *linux) {
		if system == "new" {
			m.answer = unreadable
		}
	})
	p.holdsUntil(t, "old")
	assert.Equal(t, []string{"new", "old"}, p.starts())
	assert.Empty(t, aside(t, p))
}

func TestProgram_LeavesTheLoginsWhereTheLinuxDidNotSayTheyAreLost(t *testing.T) {
	p := programOf(t, func(_ string, _ int, m *linux) { m.answer = failed })
	p.s.one = true
	require.ErrorIs(t, p.Run(t.Context()), ErrNotStarted)
	assert.Equal(t, []string{"new", "new"}, p.starts())
	assert.Empty(t, aside(t, p))
}

// A system that said a good disk is lost was gone back from. A later list
// has it tried again, where there is by then nothing to go back to.
func TestProgram_PutsNoLoginsAsideForASystemThatOnceDidNotStart(t *testing.T) {
	p := programOf(t, func(_ string, _ int, m *linux) { m.answer = unreadable })
	p.s.one, p.s.suspect = true, true
	require.ErrorIs(t, p.Run(t.Context()), ErrLogins)
	assert.Empty(t, aside(t, p))
}

// One new disk is all that a start makes.
func TestProgram_PutsOneDiskAsideInAStart(t *testing.T) {
	p := programOf(t, func(_ string, _ int, m *linux) { m.answer = unreadable })
	p.s.one = true
	require.ErrorIs(t, p.Run(t.Context()), ErrLogins)
	assert.Equal(t, []string{"new", "new"}, p.starts())
	assert.Len(t, aside(t, p), 1)
}

func TestProgram_StartsNothingWithoutTheKey(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	p.Keys = &keychain{reads: errors.New("the keychain is locked")}
	require.Error(t, p.Run(t.Context()))
	assert.Empty(t, p.starts())
	assert.NoFileExists(t, p.logins)
}

func TestKeyIn_MakesAKeyOnceAndNoOtherInPlaceOfOneItCannotRead(t *testing.T) {
	k := &keychain{}
	first, err := KeyIn(k)
	require.NoError(t, err)
	again, err := KeyIn(k)
	require.NoError(t, err)
	assert.Equal(t, first.Bytes(), again.Bytes())

	locked := errors.New("the keychain is locked")
	kept := bytes.Clone(k.key)
	k.reads = locked
	_, err = KeyIn(k)
	require.ErrorIs(t, err, locked)
	assert.Equal(t, kept, k.key)

	k = &keychain{key: []byte("short")}
	_, err = KeyIn(k)
	require.Error(t, err)
	assert.Equal(t, "short", string(k.key))

	refused := errors.New("the program is not signed for it")
	_, err = KeyIn(&keychain{adds: refused})
	require.ErrorIs(t, err, refused)
}

// Another may keep one between the two.
func TestKeyIn_TakesTheKeyThatWasKeptMeanwhile(t *testing.T) {
	theirs := NewKey()
	got, err := KeyIn(&raced{theirs: theirs.Bytes()})
	require.NoError(t, err)
	assert.Equal(t, theirs.Bytes(), got.Bytes())
}

type raced struct{ theirs, kept []byte }

func (r *raced) Read() ([]byte, error) {
	if r.kept == nil {
		return nil, ErrNoKey
	}
	return r.kept, nil
}

func (r *raced) Add([]byte) error {
	r.kept = r.theirs
	return ErrKeyThere
}

// written is a log that a test reads while it is written.
type written struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (w *written) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *written) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// goes runs p, and answers what ends it and what it came to.
func (p *program) goes(t *testing.T) (end context.CancelFunc, over <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	came := make(chan error, 1)
	go func() { came <- p.Run(ctx) }()
	return cancel, came
}

func came(t *testing.T, over <-chan error) error {
	t.Helper()
	select {
	case err := <-over:
		return err
	case <-time.After(soon):
		require.Fail(t, "it did not end")
		return nil
	}
}

func TestProgram_StartsNothingAfterALinuxThatWouldNotStop(t *testing.T) {
	for name, fails := range map[string]func(m *linux){
		"one that did not start": func(m *linux) { m.start, m.unstoppable = errors.New("no"), true },
		"one whose logins":       func(m *linux) { m.answer, m.unstoppable = failed, true },
		"one with no daemon":     func(m *linux) { m.serves.Store(false); m.hangs, m.unstoppable = true, true },
	} {
		t.Run(name, func(t *testing.T) {
			p := programOf(t, func(_ string, _ int, m *linux) { fails(m) })
			p.answerWithin = 100 * time.Millisecond
			p.Holder.offLimit, p.Holder.pressAgain = 50*time.Millisecond, 10*time.Millisecond
			p.hadADaemon(t)
			_, over := p.goes(t)
			require.ErrorIs(t, came(t, over), ErrNotStopped)
			assert.Equal(t, []string{"new"}, p.starts())
		})
	}
}

func TestProgram_IsTheOneHolder(t *testing.T) {
	first := programOf(t, func(string, int, *linux) {})
	end, over := first.goes(t)
	require.Eventually(t, func() bool { return len(first.s.said()) > 0 }, soon, time.Millisecond)

	second := programOf(t, func(string, int, *linux) {})
	second.Holder.Folder, second.Holder.Work = first.Holder.Folder, first.Holder.Work
	second.Logins = first.logins
	_, other := second.goes(t)
	require.ErrorIs(t, came(t, other), bridge.ErrRuns)
	end()
	require.NoError(t, came(t, over))
	assert.Empty(t, second.starts())
}

// A read that failed does not say that there is nothing to go back to.
func TestProgram_PutsLoginsAsideWhereThereIsSurelyNothingToGoBackTo(t *testing.T) {
	for name, of := range map[string]struct {
		before error
		aside  int
	}{
		"too old":  {update.ErrTooOld, 1},
		"changed":  {update.ErrChanged, 0},
		"not read": {errors.New("the disk was not read"), 0},
	} {
		t.Run(name, func(t *testing.T) {
			p := programOf(t, func(_ string, _ int, m *linux) { m.answer = unreadable })
			p.s.before = of.before
			_, over := p.goes(t)
			require.ErrorIs(t, came(t, over), ErrLogins)
			assert.Len(t, aside(t, p), of.aside)
		})
	}
}

func TestProgram_PutsOneDiskAsideWhereNeitherSystemReadsIt(t *testing.T) {
	p := programOf(t, func(_ string, _ int, m *linux) { m.answer = unreadable })
	_, over := p.goes(t)
	require.ErrorIs(t, came(t, over), ErrLogins)
	assert.Equal(t, []string{"new", "old", "old"}, p.starts())
	assert.Len(t, aside(t, p), 1)
	assert.Empty(t, p.s.didNotStart(), "the one before did not start either")
}

// A power cut may leave the disk under both names, or under the new one
// alone.
func TestProgram_StartsAfterADiskThatWasHalfPutAside(t *testing.T) {
	for name, cut := range map[string]func(logins, aside string) error{
		"linked":  os.Link,
		"removed": os.Rename,
	} {
		t.Run(name, func(t *testing.T) {
			p := programOf(t, func(string, int, *linux) {})
			was := filepath.Join(filepath.Dir(p.logins), "logins-cut.img")
			require.NoError(t, os.WriteFile(p.logins, []byte("the logins of before"), 0o600))
			require.NoError(t, cut(p.logins, was))
			// A disk is put aside by one that read its key.
			p.Keys.(*keychain).key = bytes.Repeat([]byte{1}, keySize)
			p.holdsUntil(t, "new")
			kept, err := os.ReadFile(was)
			require.NoError(t, err)
			assert.Equal(t, "the logins of before", string(kept))
		})
	}
}

func TestProgram_TriesAgainToKeepThatASystemAnswered(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	p.s.busy = 3
	p.holdsUntil(t, "new")
}

func TestProgram_KeepsTheSystemForAsLongAsItRuns(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	end, over := p.goes(t)
	require.Eventually(t, func() bool { return len(p.s.said()) > 0 }, soon, time.Millisecond)
	p.s.mu.Lock()
	assert.Equal(t, []int{1, 0}, []int{p.s.runs, p.s.left})
	p.s.mu.Unlock()
	end()
	require.NoError(t, came(t, over))
	assert.Equal(t, 1, p.s.left)
}

// A first daemon is installed once the Linux runs, however long that
// takes. A disk of the work that is made anew has none again.
func TestProgram_BlamesNoSystemForADaemonThatWasNeverThere(t *testing.T) {
	for name, before := range map[string]func(t *testing.T, p *program){
		"a first start": func(*testing.T, *program) {},
		"a new disk": func(t *testing.T, p *program) {
			require.NoError(t, os.WriteFile(p.daemonMark(), nil, 0o600))
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := programOf(t, func(_ string, _ int, m *linux) { m.serves.Store(false) })
			p.answerWithin = 100 * time.Millisecond
			before(t, p)
			end, over := p.goes(t)
			select {
			case err := <-over:
				require.Fail(t, "it was ended", err)
			case <-time.After(600 * time.Millisecond):
			}
			end()
			require.NoError(t, came(t, over))
			assert.Equal(t, []string{"new"}, p.starts())
		})
	}
}

func TestProgram_SaysInTheLogThatTheOneGoneBackToDoesNotAnswer(t *testing.T) {
	p := programOf(t, func(_ string, _ int, m *linux) { m.serves.Store(false) })
	log := &written{}
	p.Holder.Log = slog.New(slog.NewTextHandler(log, nil))
	p.Said = func() string { return "the end of the console" }
	p.answerWithin = 100 * time.Millisecond
	p.hadADaemon(t)
	end, over := p.goes(t)
	require.Eventually(t, func() bool { return strings.Contains(log.String(), "gone back to does not answer") }, soon, time.Millisecond)
	assert.Contains(t, log.String(), "the end of the console")
	end()
	require.NoError(t, came(t, over))
	assert.Equal(t, []string{"new", "old"}, p.starts())
	assert.Empty(t, p.s.didNotStart())
}

func TestLoginsGroupOf_IsTheOneThatNamesTheLogins(t *testing.T) {
	const ours = "ABCDE12345.sh.garam.desktop.logins"
	got, err := loginsGroupOf([]string{"ABCDE12345.sh.garam.desktop.linux", ours})
	require.NoError(t, err)
	assert.Equal(t, ours, got)
	for name, groups := range map[string][]string{
		"none":        nil,
		"another":     {"ABCDE12345.sh.garam.desktop"},
		"with no one": {".sh.garam.desktop.logins"},
		"two":         {ours, "ZZZZZ99999.sh.garam.desktop.logins"},
	} {
		_, err := loginsGroupOf(groups)
		assert.Error(t, err, name)
	}
}

// printed is what is kept beside the disk of the logins of its key.
func (p *program) printed(t *testing.T) string {
	t.Helper()
	found, err := os.ReadFile(p.printMark())
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	require.NoError(t, err)
	return string(found)
}

func TestProgram_KeepsWhichKeyOpensTheLoginsAndNothingOfTheKey(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	p.holdsUntil(t, "new")
	key := p.Keys.(*keychain).key
	// The name and the form are read by every release after this one.
	assert.Equal(t, p.logins+".fingerprint", p.printMark())
	assert.Equal(t, "1\n"+string(fingerprint(Key{func() []byte { return key }}))+"\n", p.printed(t))
	assert.NotContains(t, p.printed(t), hex.EncodeToString(key)[:16])
	info, err := os.Stat(p.printMark())
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o600), info.Mode().Perm())
}

// A build that another team signed reads a keychain group of its own,
// where it finds no key or another one.
func TestProgram_StopsAtALoginsDiskOfAnotherKey(t *testing.T) {
	for name, kept := range map[string][]byte{
		"another": bytes.Repeat([]byte{7}, keySize),
		"none":    nil,
	} {
		t.Run(name, func(t *testing.T) {
			p := programOf(t, func(string, int, *linux) {})
			p.holdsUntil(t, "new")
			before := p.printed(t)
			p.Keys.(*keychain).key = bytes.Clone(kept)
			ctx, done := context.WithTimeout(t.Context(), soon)
			defer done()
			require.ErrorIs(t, p.Run(ctx), ErrOtherKey)
			assert.Equal(t, []string{"new"}, p.starts())
			assert.Empty(t, aside(t, p))
			assert.Equal(t, before, p.printed(t))
			assert.Equal(t, kept, p.Keys.(*keychain).key)
		})
	}
}

func TestProgram_MakesANewKeyForANewDiskOfTheLogins(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	p.holdsUntil(t, "new")
	before := p.printed(t)
	require.NoError(t, os.Remove(p.logins))
	p.Keys.(*keychain).key = nil
	p.s.answered = nil
	p.holdsUntil(t, "new")
	assert.NotEqual(t, before, p.printed(t))
}

// What says which key is read is not what the disk holds.
func TestProgram_KeepsNoKeyForALoginsDiskThatWasNotOpened(t *testing.T) {
	for _, answer := range []string{failed, unreadable} {
		p := programOf(t, func(_ string, _ int, m *linux) { m.answer = answer })
		p.s.one = true
		require.ErrorIs(t, p.Run(t.Context()), ErrNotStarted)
		assert.Empty(t, p.printed(t))
	}
}

// The disk that was put aside is not what the new one is held to.
func TestProgram_ForgetsTheKeyOfADiskThatIsPutAside(t *testing.T) {
	p := programOf(t, func(_ string, n int, m *linux) {
		if n > 1 {
			m.answer = unreadable
		}
	})
	p.s.one = true
	p.holdsUntil(t, "new")
	require.NotEmpty(t, p.printed(t))
	require.ErrorIs(t, p.Run(t.Context()), ErrLogins)
	assert.Len(t, aside(t, p), 1)
	assert.Empty(t, p.printed(t))
}

// What the disk holds was written under a key. With none in the keychain
// and no fingerprint to say which, the person is asked, and no key is
// made.
func TestProgram_MakesNoKeyForALoginsDiskThatWasWritten(t *testing.T) {
	for name, mark := range map[string]*string{
		"no fingerprint":        nil,
		"an empty one":          new(""),
		"one of another form":   new("2\n" + strings.Repeat("ab", 32) + "\n"),
		"one that was cut":      new("1\nabab"),
		"one that is no number": new("1\n" + strings.Repeat("zz", 32) + "\n"),
	} {
		t.Run(name, func(t *testing.T) {
			p := programOf(t, func(string, int, *linux) {})
			require.NoError(t, os.WriteFile(p.logins, []byte("the logins of before"), 0o600))
			if mark != nil {
				require.NoError(t, os.WriteFile(p.printMark(), []byte(*mark), 0o600))
			}
			ctx, done := context.WithTimeout(t.Context(), soon)
			defer done()
			require.ErrorIs(t, p.Run(ctx), ErrOtherKey)
			assert.Empty(t, p.starts())
			assert.Nil(t, p.Keys.(*keychain).key)

			// The key that is there opens it.
			p.Keys.(*keychain).key = bytes.Repeat([]byte{1}, keySize)
			p.holdsUntil(t, "new")
		})
	}
}

// A disk that was made and never formatted holds nothing of any key.
func TestProgram_MakesAKeyForALoginsDiskThatIsStillNew(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	require.NoError(t, MakeLogins(p.logins))
	p.holdsUntil(t, "new")
	assert.NotNil(t, p.Keys.(*keychain).key)
}

// What one left is taken back only by one that holds the folder.
func TestProgram_BeginsOnlyWhereNoOtherHolds(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	began := 0
	p.Began = func() error { began++; return nil }
	release, err := p.Holder.Folder.Alone(t.Context())
	require.NoError(t, err)
	require.ErrorIs(t, p.Run(t.Context()), bridge.ErrRuns)
	assert.Zero(t, began)
	require.NoError(t, release())
	p.holdsUntil(t, "new")
	assert.Equal(t, 1, began)
}

// An app that opens while the Linux ends in order reads that this holder
// ends, as when the app was replaced.
func TestProgram_SaysThatItEndsWhileItsLinuxDoes(t *testing.T) {
	p := programOf(t, func(_ string, _ int, m *linux) { m.hangs = true })
	p.Holder.offLimit, p.Holder.pressAgain = time.Second, 10*time.Millisecond
	end, over := p.goes(t)
	require.Eventually(t, func() bool { return len(p.s.said()) > 0 }, soon, time.Millisecond)
	assert.False(t, p.Holder.Folder.Ending())
	end()
	require.Eventually(t, p.Holder.Folder.Ending, soon, time.Millisecond)
	require.NoError(t, came(t, over))
	assert.False(t, p.Holder.Folder.Ending(), "one that is gone does not end")
}
