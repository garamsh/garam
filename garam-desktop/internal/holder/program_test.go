//go:build unix

package holder

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

	mu       sync.Mutex
	answered []string
}

func (s *systems) System() (update.LinuxSystem, error) {
	return update.LinuxSystem{Snapshot: "new"}, nil
}

func (s *systems) Before(update.LinuxSystem) (update.LinuxSystem, error) {
	if s.one {
		return update.LinuxSystem{}, update.ErrNoSystem
	}
	return update.LinuxSystem{Snapshot: "old"}, nil
}

func (s *systems) Answered(got update.LinuxSystem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answered = append(s.answered, got.Snapshot)
	return nil
}

func (s *systems) said() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.answered...)
}

// program holds the machines that next makes, by the system and the
// number of the machine.
type program struct {
	*Program
	s *systems

	mu      sync.Mutex
	started []string
	logins  string
}

func programOf(t *testing.T, next func(system string, n int, m *linux)) *program {
	t.Helper()
	h := holds(t)
	h.Work = filepath.Join(filepath.Dir(h.Work), "made.img")
	h.Key = nil
	p := &program{s: &systems{}, logins: filepath.Join(filepath.Dir(h.Work), "logins.img")}
	p.Program = &Program{
		Holder: h, Logins: p.logins, Keys: &keychain{}, Systems: named{p.s}, startAgain: 10 * time.Millisecond,
		Machine: func(s Spec) (Machine, error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			assert.Equal(t, h.Work, s.Work)
			assert.Equal(t, p.logins, s.Logins)
			p.started = append(p.started, s.CommandLine)
			m := newLinux(t)
			m.serves.Store(true)
			next(s.CommandLine, len(p.started), m)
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
			p.holdsUntil(t, "old")
			starts := p.starts()
			assert.Equal(t, "old", starts[len(starts)-1])
			assert.LessOrEqual(t, len(starts), 3)
		})
	}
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
