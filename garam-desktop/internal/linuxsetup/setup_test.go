//go:build unix

package linuxsetup

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/holder"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

// pc is the systems, the holder and the login item of one.
type pc struct {
	mu sync.Mutex
	// look and bring are what they end with, and here whether a system is.
	look, bring error
	here        bool
	// waits holds Bring until its context ends.
	waits bool
	// there, answers and why are the holder's, and silent one that is
	// started and never there.
	there, answers, silent bool
	why                    holder.Why
	stops, left            error
	registered, blocked    bool
	key                    bool
	calls                  []string
}

func (p *pc) did(call string) {
	p.calls = append(p.calls, call)
}

func (p *pc) Look(context.Context) (update.LinuxList, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return update.LinuxList{}, p.look
}

func (p *pc) Bring(ctx context.Context) error {
	p.mu.Lock()
	p.did("bring")
	waits, err := p.waits, p.bring
	p.mu.Unlock()
	if waits {
		<-ctx.Done()
		return ctx.Err()
	}
	return err
}

func (p *pc) Progress() (int64, int64, error) { return 3, 10, nil }

func (p *pc) System() (update.LinuxSystem, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.here {
		return update.LinuxSystem{}, update.ErrNoSystem
	}
	return update.LinuxSystem{}, nil
}

func (p *pc) Start(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.did("start")
	p.there, p.why = !p.silent, holder.WhyNone
	return nil
}

func (p *pc) Stop(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.did("stop")
	if p.stops == nil {
		p.there = false
	}
	return p.stops
}

func (p *pc) There() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.there }

func (p *pc) Answers(context.Context) bool { p.mu.Lock(); defer p.mu.Unlock(); return p.answers }

func (p *pc) Why() holder.Why { p.mu.Lock(); defer p.mu.Unlock(); return p.why }

// RemoveAll implements Bots.
func (p *pc) RemoveAll(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.did("remove the bots")
	return p.left
}

// Organizations implements Bots.
func (p *pc) Organizations(context.Context) (int, error) { return 2, nil }

func (p *pc) Register() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.registered = true
	return nil
}

func (p *pc) Unregister() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.did("unregister")
	p.registered = false
	return nil
}

func (p *pc) Blocked() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.blocked }

func (p *pc) Remove() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.did("forget the key")
	p.key = false
	return nil
}

func (p *pc) done() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.calls...)
}

func setupOf(t *testing.T) (*Setup, *pc) {
	t.Helper()
	// The folder of the sockets has a short name.
	dir, err := os.MkdirTemp("", "s")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	p := &pc{key: true}
	s := &Setup{
		Systems: p, Holding: p, Bots: p,
		Login:  &Login{Item: p, Off: filepath.Join(dir, "login.off")},
		Files:  Files{Folder: bridge.Folder(filepath.Join(dir, "b")), Disks: dir, Systems: filepath.Join(dir, "systems"), Key: p},
		OldMac: func() bool { return false },
		Log:    slog.New(slog.DiscardHandler),
	}
	require.NoError(t, os.Mkdir(string(s.Files.Folder), 0o700))
	t.Cleanup(s.Cancel)
	return s, p
}

// over waits for the set-up that is under way.
func over(t *testing.T, s *Setup) {
	t.Helper()
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		require.Fail(t, "the set-up did not end")
	}
}

func TestSetUp_BringsTheSystemAndStartsTheLinux(t *testing.T) {
	s, p := setupOf(t)
	assert.Equal(t, Status{State: NotReady}, s.Status(t.Context()))
	s.SetUp(t.Context())
	over(t, s)
	assert.Equal(t, []string{"bring", "start"}, p.done())
	assert.True(t, p.registered)
	assert.Equal(t, Status{State: Starting}, s.Status(t.Context()))
	p.answers = true
	assert.Equal(t, Status{State: Ready}, s.Status(t.Context()))
}

func TestSetUp_SaysHowMuchCameAndCanBeEnded(t *testing.T) {
	s, p := setupOf(t)
	p.waits = true
	s.SetUp(t.Context())
	s.SetUp(t.Context())
	require.Eventually(t, func() bool { return len(p.done()) == 1 }, time.Second*5, time.Millisecond)
	assert.Equal(t, Status{State: Downloading, Got: 3, Total: 10}, s.Status(t.Context()))
	s.Cancel()
	assert.Equal(t, Status{State: NotReady}, s.Status(t.Context()))
	assert.Equal(t, []string{"bring"}, p.done())
}

func TestSetUp_SaysWhyItFailed(t *testing.T) {
	for want, of := range map[Reason]func(s *Setup, p *pc){
		OldMac:     func(s *Setup, _ *pc) { s.OldMac = func() bool { return true } },
		Offline:    func(_ *Setup, p *pc) { p.look = update.ErrDownload },
		Space:      func(_ *Setup, p *pc) { p.bring = update.ErrSpace },
		Unverified: func(_ *Setup, p *pc) { p.bring = update.ErrRefused },
		AppTooOld:  func(_ *Setup, p *pc) { p.bring = update.ErrAppTooOld },
		NotStarted: func(s *Setup, p *pc) { p.silent, s.startWithin = true, 50*time.Millisecond },
	} {
		t.Run(string(want), func(t *testing.T) {
			s, p := setupOf(t)
			of(s, p)
			s.SetUp(t.Context())
			over(t, s)
			assert.Equal(t, Status{State: Failed, Reason: want}, s.Status(t.Context()))
		})
	}
}

// A PC with no network starts what it has.
func TestSetUp_StartsTheSystemThatIsHereWhereNoNewOneComes(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.look = true, update.ErrDownload
	s.SetUp(t.Context())
	over(t, s)
	assert.Equal(t, []string{"start"}, p.done())
}

func TestStatus_SaysWhatTheHolderEndedFor(t *testing.T) {
	s, p := setupOf(t)
	p.why = holder.WhyOtherKey
	assert.Equal(t, Status{State: Failed, Reason: OtherKey}, s.Status(t.Context()))
}

func TestSignInAnew_EndsTheHolderAndStartsOnANewDisk(t *testing.T) {
	s, p := setupOf(t)
	require.NoError(t, holder.MakeWork(s.Files.Work(), holder.WorkSize))
	require.NoError(t, holder.MakeLogins(s.Files.Logins()))
	p.there = true
	require.NoError(t, s.SignInAnew(t.Context()))
	assert.Equal(t, []string{"stop", "start"}, p.done())
	aside, err := holder.PutAside(s.Files.Logins())
	require.NoError(t, err)
	assert.Len(t, aside, 1)
	assert.True(t, p.key)
}

// filled has all that garam's Linux keeps on a PC.
func filled(t *testing.T, f Files) []string {
	t.Helper()
	require.NoError(t, holder.MakeWork(f.Work(), holder.WorkSize))
	require.NoError(t, holder.MakeLogins(f.Logins()))
	require.NoError(t, os.MkdirAll(filepath.Join(f.Systems, "one"), 0o700))
	paths := []string{
		f.Work(), f.Logins(), f.Work() + ".answered", f.Logins() + ".key",
		filepath.Join(f.Disks, "logins-20270101T030405.000.img"),
		filepath.Join(f.Systems, "one", "system.img"),
		filepath.Join(f.Disks, "holder.why"),
	}
	for _, path := range paths[2:] {
		require.NoError(t, os.WriteFile(path, []byte("kept"), 0o600))
	}
	return paths
}

func TestRemoveAll_RemovesWhatItSaidItWould(t *testing.T) {
	s, p := setupOf(t)
	paths := filled(t, s.Files)
	holds, err := s.Holds(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 2, holds.Organizations)
	assert.Positive(t, holds.Work)
	assert.Positive(t, holds.Logins)
	assert.Positive(t, holds.System)
	p.there, p.registered = true, true
	require.NoError(t, s.RemoveAll(t.Context()))
	for _, path := range paths {
		_, err := os.Lstat(path)
		assert.ErrorIs(t, err, fs.ErrNotExist, path)
	}
	assert.False(t, p.key)
	assert.False(t, p.registered)
	assert.Equal(t, []string{"remove the bots", "unregister", "stop", "forget the key"}, p.done())
	holds, err = s.Files.Holds()
	require.NoError(t, err)
	assert.Equal(t, Holds{}, holds)
}

func TestRemoveAll_RemovesNothingOfALinuxThatRuns(t *testing.T) {
	for name, of := range map[string]func(s *Setup, p *pc){
		"a bot that is left":    func(_ *Setup, p *pc) { p.left = errors.New("mira is left") },
		"one that does not end": func(_ *Setup, p *pc) { p.stops = errors.New("it goes on") },
		"another holder": func(s *Setup, _ *pc) {
			release, err := s.Files.Folder.Alone(context.Background())
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, release()) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, p := setupOf(t)
			paths := filled(t, s.Files)
			of(s, p)
			require.Error(t, s.RemoveAll(t.Context()))
			for _, path := range paths {
				assert.FileExists(t, path)
			}
			assert.True(t, p.key)
			if p.left != nil {
				assert.Equal(t, []string{"remove the bots"}, p.done(), "the Linux is as it was")
			}
		})
	}
}

// Nothing is set up while the disks are being removed.
func TestRemoveAll_HasNothingSetUpMeanwhile(t *testing.T) {
	s, p := setupOf(t)
	release, err := s.alone()
	require.NoError(t, err)
	s.SetUp(t.Context())
	over(t, s)
	assert.Empty(t, p.done())
	require.ErrorIs(t, s.RemoveAll(t.Context()), errBusy)
	require.ErrorIs(t, s.SignInAnew(t.Context()), errBusy)
	release()
	s.SetUp(t.Context())
	over(t, s)
	assert.NotEmpty(t, p.done())
}

func TestLogin_IsOnUntilThePersonTurnsItOff(t *testing.T) {
	s, p := setupOf(t)
	l := s.Login
	assert.Equal(t, LoginOn, l.State())
	p.blocked = true
	assert.Equal(t, LoginBlocked, l.State())
	require.NoError(t, l.Set(false))
	assert.Equal(t, LoginOff, l.State())
	require.NoError(t, l.SetUp())
	assert.False(t, p.registered)
	p.blocked = false
	require.NoError(t, l.Set(true))
	assert.Equal(t, LoginOn, l.State())
	assert.True(t, p.registered)
}
