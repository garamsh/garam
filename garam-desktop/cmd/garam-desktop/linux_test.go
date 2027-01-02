//go:build unix

package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/linuxsetup"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

func TestWhyNoLinux_AnAppleSiliconMacOfEightGigabytesAndMacOS14(t *testing.T) {
	assert.Empty(t, whyNoLinux("arm64", 8<<30, "14.0"))
	assert.Equal(t, app.NoBotsMemory, whyNoLinux("arm64", 8<<30-1, "14.0"))
	assert.Equal(t, app.NoBotsChip, whyNoLinux("amd64", 64<<30, "14.0"))
	assert.Equal(t, app.NoBotsOldSystem, whyNoLinux("arm64", 16<<30, "13.6"))
}

func TestOlderMac(t *testing.T) {
	assert.True(t, olderMac("13.6.1"))
	assert.False(t, olderMac("14.0"))
	assert.False(t, olderMac("26.1"))
	assert.False(t, olderMac(""))
}

// askedSystems are the systems of a test, which reach no network.
type askedSystems struct{ looked atomic.Int32 }

func (s *askedSystems) Look(context.Context) (update.LinuxList, error) {
	s.looked.Add(1)
	return update.LinuxList{}, update.ErrDownload
}
func (s *askedSystems) Bring(context.Context) error     { return update.ErrDownload }
func (s *askedSystems) Progress() (int64, int64, error) { return 0, 0, update.ErrNone }
func (s *askedSystems) System() (update.LinuxSystem, error) {
	return update.LinuxSystem{}, update.ErrNone
}

// macIn is a Mac's Linux in a folder of the test, and how often its
// holder was opened.
func macIn(t *testing.T) (*macLinux, *askedSystems, *atomic.Int32) {
	t.Helper()
	dir, err := os.MkdirTemp("", "m")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	opened := &atomic.Int32{}
	l, err := newMacLinux(mac{
		at: folders.Linux{Disks: filepath.Join(dir, "d"), Systems: filepath.Join(dir, "d", "s"), Bridge: filepath.Join(dir, "b")},
		open: func(context.Context) error {
			opened.Add(1)
			return nil
		},
		is:  func(int) bool { return true },
		old: func() bool { return false },
	}, filepath.Join(dir, "g"), slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	systems := &askedSystems{}
	l.setup.Systems = systems
	t.Cleanup(l.setup.Cancel)
	return l, systems, opened
}

// A Mac that never set one up brings and starts nothing by itself.
func TestMacLinux_StartsOnlyOneThatWasSetUp(t *testing.T) {
	l, systems, opened := macIn(t)
	assert.False(t, l.SetUp())
	assert.False(t, l.There())
	assert.True(t, l.gone())

	l.start(t.Context())
	l.setup.Cancel()

	assert.Zero(t, systems.looked.Load())
	assert.Zero(t, opened.Load())
	assert.Equal(t, linuxsetup.NotReady, l.setup.Status(t.Context()).State)

	require.NoError(t, os.WriteFile(l.setup.Files.Work(), nil, 0o600))
	assert.True(t, l.SetUp())
	assert.False(t, l.gone())
	l.start(t.Context())
	require.Eventually(t, func() bool { return systems.looked.Load() > 0 }, 5*time.Second, 10*time.Millisecond)
}

type aLinux struct{ there, setUp atomic.Bool }

func (a *aLinux) There() bool                  { return a.there.Load() }
func (a *aLinux) SetUp() bool                  { return a.setUp.Load() }
func (a *aLinux) Answers(context.Context) bool { return true }

// The gateway of a Linux that is not there is not dialed, is followed once
// the Linux is, and no more once it is removed.
func TestLinuxGateway_FollowsOnlyWhileTheBotsAreInTheLinux(t *testing.T) {
	l, _, _ := macIn(t)
	var dialed atomic.Int32
	listening, err := net.Listen("unix", l.folder.Egress())
	require.NoError(t, err)
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		dialed.Add(1)
		_, _ = io.WriteString(w, `{"epoch":"one"}`)
	})}
	go func() { _ = server.Serve(listening) }()
	t.Cleanup(func() { _ = server.Close() })
	seen := &aLinux{}
	here := app.NewLinuxHere(seen, func(bool) {})
	g := &linuxGateway{here: here, linux: l.follower, broker: l.folder.TokenBroker()}
	ctx, cancel := context.WithCancel(t.Context())
	var again atomic.Value
	var ups atomic.Int32
	kept := make(chan struct{})
	go func() {
		defer close(kept)
		g.Keep(ctx, func(_ context.Context, is bool) { again.Store(is); ups.Add(1) })
	}()
	t.Cleanup(func() { cancel(); <-kept })

	time.Sleep(100 * time.Millisecond)
	assert.Zero(t, dialed.Load())

	seen.there.Store(true)
	seen.setUp.Store(true)
	here.Look(ctx)
	require.Eventually(t, func() bool { return ups.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, false, again.Load())

	seen.there.Store(false)
	seen.setUp.Store(false)
	here.Look(ctx)
	time.Sleep(200 * time.Millisecond)
	after := dialed.Load()
	time.Sleep(1200 * time.Millisecond)
	assert.Equal(t, after, dialed.Load(), "a removed Linux is not asked")

	// One that is set up anew is another gateway: its broker is served
	// already.
	seen.there.Store(true)
	seen.setUp.Store(true)
	here.Look(ctx)
	require.Eventually(t, func() bool { return ups.Load() == 2 }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, true, again.Load())
}

// Taking back what was revoked ends a Linux and starts it anew only where
// this Mac still has one: never before it was set up, during a removal or
// after one.
func TestMacLinux_RestartSetsNoneUp(t *testing.T) {
	l, systems, opened := macIn(t)
	restarts := func() {
		require.NoError(t, l.restart(t.Context()))
		l.setup.Cancel()
	}
	restarts()
	assert.Zero(t, systems.looked.Load(), "none was set up")

	require.NoError(t, os.WriteFile(l.setup.Files.Work(), nil, 0o600))
	removing := folders.Linux{Disks: filepath.Dir(l.setup.Files.Work())}.Removing()
	require.NoError(t, os.WriteFile(removing, nil, 0o600))
	restarts()
	assert.Zero(t, systems.looked.Load(), "it is being removed")
	assert.Zero(t, opened.Load())

	require.NoError(t, os.Remove(removing))
	require.NoError(t, l.restart(t.Context()))
	require.Eventually(t, func() bool { return systems.looked.Load() > 0 }, 5*time.Second, 10*time.Millisecond)
}

// A removal that has not ended may have left a disk or a holder, which may
// hold what was revoked.
func TestMacLinux_HoldsWhatADiskOrAHolderMayHave(t *testing.T) {
	l, _, _ := macIn(t)
	assert.False(t, l.egress.Holds())

	release, err := l.folder.Alone(t.Context())
	require.NoError(t, err)
	assert.True(t, l.egress.Holds(), "a holder")
	require.NoError(t, release())
	assert.False(t, l.egress.Holds())

	require.NoError(t, os.WriteFile(l.setup.Files.Work(), nil, 0o600))
	assert.True(t, l.egress.Holds(), "a disk")
}

// The app's end tells the holder to end, and marks that it was told.
func TestMacLinux_QuitTellsTheHolderToEnd(t *testing.T) {
	l, _, _ := macIn(t)
	told := make(chan os.Signal, 1)
	signal.Notify(told, syscall.SIGTERM)
	defer signal.Stop(told)
	release, err := l.folder.Alone(t.Context())
	require.NoError(t, err)
	defer func() { assert.NoError(t, release()) }()

	l.quit()

	select {
	case <-told:
	case <-time.After(5 * time.Second):
		t.Fatal("the holder was not told")
	}
	assert.True(t, l.folder.Ending())
}

// What was revoked and cannot be taken back has the Linux ended, which the
// hub is wired to say.
func TestMacLinux_TakesBackWhatTheHubSaysWasNot(t *testing.T) {
	l, _, _ := macIn(t)
	var asked atomic.Int32
	l.egress.TakeBack = func(context.Context) error { asked.Add(1); return nil }
	l.takesBack(t.Context())
	require.NotNil(t, l.egress.NotTakenBack)
	l.egress.NotTakenBack()
	require.Eventually(t, func() bool { return asked.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
}

// Removing it all removes the app's copy of what it gave the gateway, and
// leaves the folder for the Linux that is set up next.
func TestMacLinux_ForgetsWhatItGaveTheGateway(t *testing.T) {
	l, _, _ := macIn(t)
	gateway := filepath.Join(filepath.Dir(string(l.folder)), "g")
	kept := filepath.Join(gateway, "granted.json")
	require.NoError(t, os.WriteFile(kept, []byte(`["a"]`), 0o600))

	require.NoError(t, l.setup.Files.Forget())

	assert.NoFileExists(t, kept)
	assert.DirExists(t, gateway)
}

// A Linux that may hold what was revoked and did not end is what the setup
// says of it.
func TestMacLinux_SaysThatTheLinuxThatMayHoldWhatWasRevokedDidNotEnd(t *testing.T) {
	// The holder here is this process, which goes on though it is told to end.
	signal.Ignore(syscall.SIGTERM)
	defer signal.Reset(syscall.SIGTERM)
	synctest.Test(t, func(t *testing.T) {
		l, _, _ := macIn(t)
		release, err := l.folder.Alone(t.Context())
		require.NoError(t, err)
		defer func() { assert.NoError(t, release()) }()
		l.egress.TakeBack = func(context.Context) error { return errors.New("refused") }
		ctx, cancel := context.WithCancel(t.Context())
		l.takesBack(ctx)

		l.egress.NotTakenBack()
		time.Sleep(10 * time.Minute)

		assert.Equal(t, linuxsetup.NotEnded, l.setup.Status(ctx).Reason)
		cancel()
		synctest.Wait()
	})
}

// Remote use tells of no bot on a Mac that cannot hold the Linux or has
// none set up, and of no such Mac where that is not known.
func TestMacHoldsNoBot(t *testing.T) {
	for _, why := range []app.NoBots{app.NoBotsChip, app.NoBotsMemory, app.NoBotsOldSystem} {
		assert.True(t, macHoldsNoBot(nil, why)(), why)
	}
	assert.False(t, macHoldsNoBot(nil, app.NoBotsNotYet)())
	l, _, _ := macIn(t)
	none := macHoldsNoBot(l, app.NoBotsNotSetUp)
	assert.True(t, none())
	require.NoError(t, os.WriteFile(l.setup.Files.Work(), nil, 0o600))
	assert.False(t, none())
}
