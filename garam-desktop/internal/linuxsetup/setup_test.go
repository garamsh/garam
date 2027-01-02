//go:build unix

package linuxsetup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/folders"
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
	// ending is a holder that was told to end and is there still.
	ending      bool
	why         holder.Why
	stops, left error
	// starts is what a start ends with, and gone a holder that is off
	// though its end failed.
	starts              error
	gone                bool
	registered, blocked bool
	key                 bool
	// unreached is a daemon of the bots that does not answer, and
	// otherRelease what is said of one of another release.
	unreached    bool
	otherRelease error
	free         int64
	calls        []string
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
	if p.starts != nil {
		return p.starts
	}
	p.there, p.why = !p.silent, holder.WhyNone
	return nil
}

func (p *pc) Stop(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.did("stop")
	if p.stops == nil || p.gone {
		p.there = false
	}
	return p.stops
}

func (p *pc) There() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.there }

func (p *pc) Ending() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.there && p.ending }

func (p *pc) Outlast(ctx context.Context) error {
	for p.Ending() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	return nil
}

func (p *pc) Abandon() { p.mu.Lock(); defer p.mu.Unlock(); p.did("abandon") }

func (p *pc) Answers(context.Context) bool { p.mu.Lock(); defer p.mu.Unlock(); return p.answers }

func (p *pc) Why() holder.Why { p.mu.Lock(); defer p.mu.Unlock(); return p.why }

// Reached implements Bots.
func (p *pc) Reached(context.Context) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.unreached, p.otherRelease
}

// RemoveAll implements Bots.
func (p *pc) RemoveAll(_ context.Context, reached bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if reached {
		p.did("remove the bots")
	} else {
		p.did("forget the bots")
	}
	return p.left
}

// Organizations implements Bots.
func (p *pc) Organizations(context.Context) (int, error) { return 2, nil }

// Register implements Item. macOS starts what is registered at once.
func (p *pc) Register() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.registered, p.there = true, !p.silent
	return nil
}

func (p *pc) Unregister() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.did("unregister")
	// It ends what it had started.
	if p.registered {
		p.registered, p.there = false, false
	}
	return nil
}

func (p *pc) Registered() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.registered }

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
	p := &pc{key: true, free: 1 << 40}
	s := &Setup{
		Systems: p, Holding: p, Bots: p,
		Login:  &Login{Item: p, Off: filepath.Join(dir, "login.off")},
		Files:  Files{Folder: bridge.Folder(filepath.Join(dir, "b")), Disks: dir, Systems: filepath.Join(dir, "systems"), Programs: filepath.Join(dir, "programs"), Key: p},
		OldMac: func() bool { return false },
		Free:   func() (int64, error) { p.mu.Lock(); defer p.mu.Unlock(); return p.free, nil },
		Log:    slog.New(slog.DiscardHandler),
	}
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
	// What is to come is 7 bytes, and the room is twice them and what is
	// kept free.
	assert.Equal(t, Status{State: NotReady, Download: 7, Need: 14 + 10<<30}, s.Status(t.Context()))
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
	assert.Equal(t, NotReady, s.Status(t.Context()).State)
	assert.Equal(t, []string{"bring"}, p.done())
}

// A system that is here does not start for a download that was cancelled.
func TestSetUp_StartsNothingOnceItWasCancelled(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.waits = true, true
	s.SetUp(t.Context())
	require.Eventually(t, func() bool { return len(p.done()) == 1 }, time.Second*5, time.Millisecond)
	s.Cancel()
	assert.Equal(t, []string{"bring"}, p.done())
	assert.False(t, p.registered)
}

func TestSetUp_BringsNothingTheDiskHasNoRoomFor(t *testing.T) {
	s, p := setupOf(t)
	p.free = 10<<30 + 13
	s.SetUp(t.Context())
	over(t, s)
	// One byte more than twice what is to come and what is kept free.
	assert.Equal(t, Status{State: Failed, Reason: Space, More: 1}, s.Status(t.Context()))
	assert.Empty(t, p.done())
	p.mu.Lock()
	p.free++
	p.mu.Unlock()
	s.SetUp(t.Context())
	over(t, s)
	assert.Equal(t, []string{"bring", "start"}, p.done())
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
			got := s.Status(t.Context())
			assert.Equal(t, Failed, got.State)
			assert.Equal(t, want, got.Reason)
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
	require.NoError(t, os.Mkdir(string(s.Files.Folder), 0o700))
	require.ErrorIs(t, s.SignInAnew(t.Context()), errNotOtherKey, "of a disk that no holder refused")
	p.why, p.there = holder.WhyOtherKey, true
	require.ErrorIs(t, s.SignInAnew(t.Context()), errNotOtherKey, "while a holder runs")
	p.there = false
	require.NoError(t, s.Files.markRemoving())
	require.ErrorIs(t, s.SignInAnew(t.Context()), errNotOtherKey, "while all is removed")
	require.NoError(t, os.Remove(s.Files.removingPath()))
	assert.Empty(t, p.done())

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
	require.NoError(t, os.MkdirAll(filepath.Join(f.Programs, "0.1.6"), 0o700))
	paths := []string{
		f.Work(), f.Logins(), f.Work() + ".answered", f.Logins() + ".fingerprint",
		filepath.Join(f.Disks, "logins-20270101T030405.000.img"),
		filepath.Join(f.Systems, "one", "system.img"),
		filepath.Join(f.Programs, "0.1.6", "programs.img"),
		filepath.Join(f.Disks, "holder.why"),
		filepath.Join(f.Disks, ".new-123.fingerprint"),
		filepath.Join(f.Disks, "login.off"),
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
	// What the app kept of it is forgotten, and a removal that could not do
	// so has not ended.
	forgotten, refuses := 0, errBusy
	s.Files.Forget = func() error { forgotten++; return refuses }
	require.ErrorIs(t, s.RemoveAll(t.Context()), errBusy)
	require.True(t, s.Files.removing())
	refuses = nil
	p.mu.Lock()
	p.calls = nil
	p.mu.Unlock()
	p.key, p.there, p.registered = true, true, true
	require.NoError(t, s.RemoveAll(t.Context()))
	assert.Equal(t, 2, forgotten)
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
	assert.False(t, s.Files.removing())
}

func TestRemoveAll_RemovesNothingOfALinuxThatRuns(t *testing.T) {
	for name, of := range map[string]func(s *Setup, p *pc){
		"a bot that is left":     func(_ *Setup, p *pc) { p.left = errors.New("mira is left") },
		"one that does not end":  func(_ *Setup, p *pc) { p.stops = errors.New("it goes on") },
		"one of another release": func(_ *Setup, p *pc) { p.otherRelease = errors.New("update it") },
		"another holder": func(s *Setup, _ *pc) {
			require.NoError(t, os.MkdirAll(string(s.Files.Folder), 0o700))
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
	p.why = holder.WhyOtherKey
	require.ErrorIs(t, s.SignInAnew(t.Context()), errBusy)
	release()
	s.SetUp(t.Context())
	over(t, s)
	assert.NotEmpty(t, p.done())
}

// Until a removal ended, nothing is set up: a disk that is made now would
// be removed by the rest of it.
func TestRemoveAll_IsAskedAgainUntilItEnded(t *testing.T) {
	s, p := setupOf(t)
	paths := filled(t, s.Files)
	p.left = errors.New("mira is left")
	require.Error(t, s.RemoveAll(t.Context()))
	assert.Equal(t, Status{State: Removing, Stuck: true}, s.Status(t.Context()))
	s.SetUp(t.Context())
	over(t, s)
	p.here = true
	require.NoError(t, s.SetLogin(true))
	assert.False(t, p.registered)
	assert.Equal(t, []string{"remove the bots"}, p.done())

	p.left = nil
	require.NoError(t, s.RemoveAll(t.Context()))
	for _, path := range paths {
		assert.NoFileExists(t, path)
	}
	assert.False(t, s.Files.removing())
}

// With no daemon to delete them, what is kept of the bots is removed only
// once the Linux is ended.
func TestRemoveAll_ForgetsTheBotsOnlyOfALinuxThatEnded(t *testing.T) {
	s, p := setupOf(t)
	paths := filled(t, s.Files)
	p.unreached, p.there, p.stops = true, true, errors.New("it goes on")
	require.Error(t, s.RemoveAll(t.Context()))
	assert.Equal(t, []string{"unregister", "stop"}, p.done())
	for _, path := range paths {
		assert.FileExists(t, path)
	}

	p.stops = nil
	require.NoError(t, s.RemoveAll(t.Context()))
	assert.Equal(t,
		[]string{"unregister", "stop", "unregister", "stop", "forget the bots", "forget the key"}, p.done())
}

// A Mac whose holder never ran has no folder of the sockets.
func TestRemoveAll_RemovesOnAPCThatNeverRanOne(t *testing.T) {
	s, p := setupOf(t)
	p.unreached = true
	require.NoError(t, s.RemoveAll(t.Context()))
	assert.False(t, p.key)
}

// The key is what opens a disk that is left.
func TestRemoveAll_KeepsTheKeyWhileADiskOrASystemIsLeft(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes from a folder that it may not write")
	}
	s, p := setupOf(t)
	filled(t, s.Files)
	shut := filepath.Join(s.Files.Systems, "one")
	require.NoError(t, os.Chmod(shut, 0o500))                      //nolint:gosec // a folder
	t.Cleanup(func() { assert.NoError(t, os.Chmod(shut, 0o700)) }) //nolint:gosec // a folder
	require.Error(t, s.RemoveAll(t.Context()))
	assert.True(t, p.key)
	assert.True(t, s.Files.removing())
	require.NoError(t, os.Chmod(shut, 0o700)) //nolint:gosec // a folder
}

func TestLogin_IsOnUntilThePersonTurnsItOff(t *testing.T) {
	s, p := setupOf(t)
	assert.Equal(t, LoginNotSetUp, s.Login.State())
	// With no system there is nothing to start.
	require.NoError(t, s.SetLogin(true))
	assert.False(t, p.registered)
	p.here = true
	require.NoError(t, s.SetLogin(true))
	assert.Equal(t, LoginOn, s.Login.State())
	p.blocked = true
	assert.Equal(t, LoginBlocked, s.Login.State())
	p.blocked = false

	// Turning it off ends nothing that runs.
	require.NoError(t, s.SetLogin(false))
	assert.Equal(t, LoginOff, s.Login.State())
	assert.True(t, p.registered)
	assert.True(t, p.There())
	// With no holder it is unregistered where it stands.
	p.there = false
	require.NoError(t, s.SetLogin(false))
	assert.False(t, p.registered)
}

// One that was turned off while the Linux ran is unregistered when it is
// next started.
func TestSetUp_UnregistersTheLoginItemThatWasTurnedOff(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.registered = true, true
	require.NoError(t, s.Login.keep(false))
	s.SetUp(t.Context())
	over(t, s)
	assert.False(t, p.registered)
	assert.Equal(t, []string{"bring", "unregister", "start"}, p.done())
}

// An app that opens again while the one it ended still ends its Linux
// opens a new holder once that one is gone.
func TestSetUp_WaitsForAHolderThatEndsAndStartsAnew(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.there, p.answers, p.ending = true, true, true, true
	s.SetUp(t.Context())
	require.Eventually(t, func() bool {
		status := s.Status(t.Context())
		return status.State == Starting
	}, 5*time.Second, 10*time.Millisecond)
	assert.Never(t, func() bool { return slices.Contains(p.done(), "start") }, 200*time.Millisecond, 10*time.Millisecond)
	assert.Equal(t, Starting, s.Status(t.Context()).State, "one that ends answers still")

	p.mu.Lock()
	p.there = false
	p.mu.Unlock()
	require.Eventually(t, func() bool { return slices.Contains(p.done(), "start") }, 5*time.Second, 10*time.Millisecond)
}

// A holder that was opened as the app ended is told to end.
func TestCancel_EndsAHolderThatWasJustOpened(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.silent = true, true
	s.SetUp(t.Context())
	require.Eventually(t, func() bool { return slices.Contains(p.done(), "start") }, 5*time.Second, 10*time.Millisecond)
	s.Cancel()
	assert.Contains(t, p.done(), "abandon")
}

func TestStatus_SaysThatALinuxDidNotEnd(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.there, p.answers = true, true, true
	s.SetStuck(true)
	assert.Equal(t, Status{State: Failed, Reason: NotEnded}, s.Status(t.Context()))
	s.SetStuck(false)
	assert.Equal(t, Ready, s.Status(t.Context()).State)
}

func TestStatus_SaysThatTheDiskIsLowAndThatItTurnedTheLinuxOff(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.there, p.answers = true, true, true
	p.free = holder.KeptFree
	assert.Equal(t, Status{State: Ready}, s.Status(t.Context()))
	p.free = holder.KeptFree - 1
	assert.Equal(t, Status{State: Ready, Short: Low, More: 1}, s.Status(t.Context()))

	mark := folders.Linux{Disks: s.Files.Disks}.Full()
	require.NoError(t, os.WriteFile(mark, nil, 0o600))
	p.free = 4 << 30
	assert.Equal(t, Status{State: Ready, Short: Held, More: holder.KeptFree - 4<<30}, s.Status(t.Context()), "the bots alone")

	require.NoError(t, os.WriteFile(mark, []byte("off"), 0o600))
	p.free = 1 << 30
	assert.Equal(t, Status{State: Full, More: holder.KeptFree - 1<<30}, s.Status(t.Context()))
	p.there = false
	assert.NotEqual(t, Full, s.Status(t.Context()).State, "nothing waits to start it")

	require.NoError(t, s.RemoveAll(t.Context()))
	_, err := os.Lstat(mark)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

type leftBots []string

func (l leftBots) Error() string  { return "bots are left" }
func (l leftBots) Left() []string { return l }

// What a removal left is said until it is asked again, and a removal that
// an app before this one did not end goes on.
func TestRemoveAll_SaysWhatItLeftAndGoesOnFromAStart(t *testing.T) {
	s, p := setupOf(t)
	s.Resume(t.Context())
	assert.Empty(t, p.done(), "none was begun")

	p.left = leftBots{"mira"}
	require.Error(t, s.RemoveAll(t.Context()))
	assert.Equal(t, Status{State: Removing, Stuck: true, Left: []string{"mira"}}, s.Status(t.Context()))

	// An app that follows knows only that it was begun, until it goes on.
	next, q := setupOf(t)
	next.Files = s.Files
	assert.Equal(t, Status{State: Removing}, next.Status(t.Context()))
	next.Resume(t.Context())
	assert.Contains(t, q.done(), "remove the bots")
	assert.False(t, p.key)
	assert.False(t, next.Files.removing())
}

// A full disk may not even take the mark that a removal began.
func TestRemoveAll_SaysThatNothingCouldBeBegun(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes to a folder that none may write")
	}
	s, p := setupOf(t)
	s.Files.Disks = t.TempDir()
	require.NoError(t, os.Chmod(s.Files.Disks, 0o500))                      //nolint:gosec // a folder of the test's
	t.Cleanup(func() { assert.NoError(t, os.Chmod(s.Files.Disks, 0o700)) }) //nolint:gosec // as above

	require.Error(t, s.RemoveAll(t.Context()))

	assert.Equal(t, Status{State: Removing, Stuck: true}, s.Status(t.Context()))
	assert.Empty(t, p.done())
}

func TestSetup_RemovesADiskThatWasPutAsideByName(t *testing.T) {
	s, _ := setupOf(t)
	name := "logins-20260101T000000.000.img"
	s.Files.Disks = t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(s.Files.Disks, name), []byte("x"), 0o600))
	require.NoError(t, os.WriteFile(s.Files.Logins(), []byte("y"), 0o600))

	aside, err := s.Aside()
	require.NoError(t, err)
	require.Len(t, aside, 1)
	assert.Error(t, s.RemoveAside("logins.img"))
	require.NoError(t, s.RemoveAside(name))
	assert.FileExists(t, s.Files.Logins())
	aside, err = s.Aside()
	require.NoError(t, err)
	assert.Empty(t, aside)
}

// One list that did not come holds back nothing of the other.
func TestSetUp_BringsWhereOneOfTheTwoListsCame(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.look = true, fmt.Errorf("%w: %w", update.ErrPartly, update.ErrListExpired)
	s.SetUp(t.Context())
	require.Eventually(t, func() bool { p.mu.Lock(); defer p.mu.Unlock(); return slices.Contains(p.calls, "bring") },
		5*time.Second, time.Millisecond)
}

func TestStatus_SaysThatWhatRunsIsFromBeforeTheApp(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.there, p.answers = true, true, true
	p.free = holder.KeptFree
	mark := folders.Linux{Disks: s.Files.Disks}.Older()
	require.NoError(t, os.MkdirAll(s.Files.Disks, 0o700))
	require.NoError(t, os.WriteFile(mark, nil, 0o600))
	assert.Equal(t, Status{State: Ready, Older: true}, s.Status(t.Context()))

	require.NoError(t, s.RemoveAll(t.Context()))
	_, err := os.Lstat(mark)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestStatus_SaysTheRoomWhereOneOfTheTwoListsCame(t *testing.T) {
	s, p := setupOf(t)
	p.look = fmt.Errorf("%w: %w", update.ErrPartly, update.ErrListExpired)
	assert.Equal(t, Status{State: NotReady, Download: 7, Need: 14 + 10<<30}, s.Status(t.Context()))
}

// distributionsOf are those of a Windows PC, which fails as err says.
type distributionsOf struct {
	disks   string
	removed int
	err     error
}

func (d *distributionsOf) RemoveAll(context.Context) ([]string, error) {
	d.removed++
	if d.err != nil {
		return nil, d.err
	}
	return []string{"garam-linux-dev-of-another"}, os.RemoveAll(filepath.Join(d.disks, "made-1"))
}

func TestRemoveAll_OfAWindowsPCRemovesTheDistributionsAndKeepsNoKey(t *testing.T) {
	s, p := setupOf(t)
	d := &distributionsOf{disks: s.Files.Disks, err: errors.New("one could not be read")}
	s.Files.Distributions, s.Files.Key = d, nil
	require.NoError(t, os.MkdirAll(filepath.Join(d.disks, "made-1"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(d.disks, "made-1", "ext4.vhdx"), make([]byte, 4096), 0o600))
	require.NoError(t, os.WriteFile(s.Files.Work(), nil, 0o600))

	holds, err := s.Files.Holds()
	require.NoError(t, err)
	assert.Equal(t, int64(4096), holds.Work)
	disk, err := s.Disk()
	require.NoError(t, err)
	assert.Equal(t, Disk{}, disk, "a Windows PC's disk is offered a size")

	require.Error(t, s.RemoveAll(t.Context()))
	assert.FileExists(t, s.Files.Work(), "what may hold the work is forgotten")

	d.err = nil
	require.NoError(t, s.RemoveAll(t.Context()))

	assert.NoFileExists(t, s.Files.Work())
	assert.Equal(t, 2, d.removed)
	assert.True(t, p.key, "a key was removed where there is none")
}
