//go:build !windows

package holder

import (
	"context"
	"errors"
	"io"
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

// made are the distributions of a PC.
type made struct {
	mu       sync.Mutex
	names    []string
	imported []string
	unread   error
}

func (m *made) Made(context.Context) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string{}, m.names...), m.unread
}

func (m *made) Snapshot(name string) (string, bool) { return strings.CutPrefix(name, "linux-") }

func (m *made) Import(_ context.Context, snapshot string, system io.Reader) (string, error) {
	content, err := io.ReadAll(system)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.imported = append(m.imported, snapshot+" "+string(content))
	m.names = append(m.names, "linux-"+snapshot)
	return "linux-" + snapshot, nil
}

// distributed is a holder of a Windows PC with what it started.
type distributed struct {
	*Distributed
	made *made
	of   *programs

	mu      sync.Mutex
	started []string
}

func distributedOf(t *testing.T, next func(image string, m *linux)) *distributed {
	t.Helper()
	h := holds(t)
	h.Key = nil
	h.keyless = true
	h.Work = filepath.Join(filepath.Dir(h.Work), "held")
	d := &distributed{made: &made{}, of: &programs{}}
	d.Distributed = &Distributed{
		Holder: h, Distributions: d.made, Programs: d.of,
		OlderMark: filepath.Join(filepath.Dir(h.Work), "programs.older"),
		Rootfs: func() (string, io.ReadCloser, error) {
			return "new", io.NopCloser(strings.NewReader("tar")), nil
		},
		Machine: func(name string, image, before update.LinuxImage) Machine {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.started = append(d.started, name+" "+image.Version+" beside "+before.Version)
			m := newLinux(t)
			m.noDisk = true
			m.serves.Store(true)
			next(image.Version, m)
			return m
		},
	}
	return d
}

func (d *distributed) starts() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string{}, d.started...)
}

// answers runs d until a daemon answered, and then ends it.
func (d *distributed) answers(t *testing.T) {
	t.Helper()
	ctx, end := context.WithCancel(t.Context())
	defer end()
	over := make(chan error, 1)
	go func() { over <- d.Run(ctx) }()
	require.Eventually(t, func() bool { answered, _ := d.of.said(); return len(answered) > 0 }, soon, time.Millisecond)
	end()
	require.NoError(t, <-over)
}

func TestDistributed_MakesTheDistributionWhereThereIsNone(t *testing.T) {
	d := distributedOf(t, func(string, *linux) {})
	// A holder before left its mark.
	require.NoError(t, os.WriteFile(d.OlderMark, nil, 0o600))

	d.answers(t)

	assert.Equal(t, []string{"new tar"}, d.made.imported)
	assert.Equal(t, []string{"linux-new app beside "}, d.starts())
	assert.FileExists(t, d.Holder.Work)
	assert.NoFileExists(t, d.OlderMark)
	answered, _ := d.of.said()
	assert.Equal(t, []string{"app"}, answered)
}

func TestDistributed_RunsTheNewestOfThoseMadeAndImportsNone(t *testing.T) {
	d := distributedOf(t, func(string, *linux) {})
	d.made.names = []string{"linux-2", "linux-3", "linux-1"}

	d.answers(t)

	assert.Empty(t, d.made.imported)
	assert.Equal(t, []string{"linux-3 app beside "}, d.starts())
}

func TestDistributed_MakesNothingWhileAnotherHoldsTheLinux(t *testing.T) {
	d := distributedOf(t, func(string, *linux) {})
	release, err := d.Holder.Folder.Alone(t.Context())
	require.NoError(t, err)
	defer func() { assert.NoError(t, release()) }()

	require.ErrorIs(t, d.Run(t.Context()), bridge.ErrRuns)

	assert.Empty(t, d.made.imported)
	assert.Empty(t, d.starts())
}

// One that cannot be read may hold the work.
func TestDistributed_MakesNoneBesideOneItCannotRead(t *testing.T) {
	d := distributedOf(t, func(string, *linux) {})
	d.made.unread = errors.New("it did not answer")

	require.ErrorIs(t, d.Run(t.Context()), d.made.unread)

	assert.Empty(t, d.made.imported)
	assert.Empty(t, d.starts())
}

func TestDistributed_GoesBackToTheProgramsBeforeWhereTheAppsDoNotAnswer(t *testing.T) {
	d := distributedOf(t, func(image string, m *linux) {
		m.serves.Store(image != "app")
	})
	d.of.older = true
	d.answerWithin = 500 * time.Millisecond

	d.answers(t)

	assert.Equal(t, []string{"linux-new app beside last", "linux-new last beside app"}, d.starts())
	answered, failed := d.of.said()
	assert.Equal(t, []string{"last"}, answered)
	assert.Equal(t, []string{"app with new"}, failed)
	assert.FileExists(t, d.OlderMark)
}

func TestDistributed_TriesTheAppsProgramsAgainWhereThoseBeforeDoNotAnswer(t *testing.T) {
	d := distributedOf(t, func(image string, m *linux) {
		m.serves.Store(image == "app")
	})
	d.of.marked = true
	d.answerWithin = 500 * time.Millisecond

	d.answers(t)

	assert.Equal(t, []string{"linux-new last beside app", "linux-new app beside last"}, d.starts())
	assert.NoFileExists(t, d.OlderMark)
}

func TestDistributed_StartsNothingWhereTheDiskIsAlmostFull(t *testing.T) {
	d := distributedOf(t, func(string, *linux) {})
	looked := make(chan struct{}, 64)
	d.FullMark = filepath.Join(filepath.Dir(d.Holder.Work), "full")
	require.NoError(t, os.WriteFile(d.FullMark, []byte(linuxOff), 0o600))
	d.lookRoom = time.Millisecond
	d.Room = func() (int64, error) {
		select {
		case looked <- struct{}{}:
		default:
		}
		return 1 << 30, nil
	}
	ctx, end := context.WithCancel(t.Context())
	over := make(chan error, 1)
	go func() { over <- d.Run(ctx) }()
	for range 5 {
		<-looked
	}
	end()

	require.NoError(t, <-over)
	assert.Empty(t, d.starts())
	assert.Empty(t, d.made.imported)
}

// Another that runs the Linux is no fault of the app's programs.
func TestDistributed_TriesNoOtherProgramsWhereAnotherRunsTheLinux(t *testing.T) {
	d := distributedOf(t, func(string, *linux) {})
	d.of.older = true
	require.NoError(t, os.WriteFile(d.Holder.Work, nil, 0o600))
	off, err := d.Holder.Folder.Runs(t.Context(), d.Holder.Work)
	require.NoError(t, err)
	defer func() { assert.NoError(t, off()) }()

	require.ErrorIs(t, d.Run(t.Context()), bridge.ErrRuns)

	assert.Len(t, d.starts(), 1)
}

type failsToStart struct{ Machine }

func (failsToStart) Start(context.Context) error { return errors.New("WSL is being updated") }

func TestDistributed_TriesAStartThatFailedOnceMore(t *testing.T) {
	d := distributedOf(t, func(string, *linux) {})
	d.of.older = true
	d.startAgain = time.Millisecond
	machine, first := d.Distributed.Machine, true
	d.Distributed.Machine = func(name string, image, before update.LinuxImage) Machine {
		m := machine(name, image, before)
		if first {
			first = false
			return failsToStart{m}
		}
		return m
	}

	d.answers(t)

	answered, failed := d.of.said()
	assert.Equal(t, []string{"app"}, answered)
	assert.Empty(t, failed)
}

type endsByItself struct{ Machine }

func (endsByItself) Done() <-chan struct{} {
	ended := make(chan struct{})
	close(ended)
	return ended
}

// As where WSL was shut down while it started.
func TestDistributed_KeepsNoProgramsAsFailedForALinuxThatEndedByItself(t *testing.T) {
	d := distributedOf(t, func(string, *linux) {})
	d.of.older = true
	machine, first := d.Distributed.Machine, true
	d.Distributed.Machine = func(name string, image, before update.LinuxImage) Machine {
		m := machine(name, image, before)
		if first {
			first = false
			return endsByItself{m}
		}
		return m
	}

	d.answers(t)

	answered, failed := d.of.said()
	assert.Equal(t, []string{"last"}, answered)
	assert.Empty(t, failed)
	assert.FileExists(t, d.OlderMark)
}

// The disk of a distribution does not say that one runs.
func TestDistributed_IsNotSaidToBeOffWhereItsLinuxWasNotSeenToEnd(t *testing.T) {
	d := distributedOf(t, func(string, *linux) {})
	d.answers(t)
	require.True(t, d.Holder.Folder.Off(), "one that ended")

	// A holder that was killed.
	ended, err := d.Holder.Folder.Unended()
	require.NoError(t, err)
	assert.False(t, d.Holder.Folder.Off())
	require.NoError(t, ended())

	d = distributedOf(t, func(_ string, m *linux) { m.unstoppable = true })
	d.Holder.offLimit, d.Holder.pressAgain = time.Millisecond, time.Millisecond
	d.startAgain = time.Millisecond
	machine := d.Distributed.Machine
	d.Distributed.Machine = func(name string, image, before update.LinuxImage) Machine {
		return cannotStop{machine(name, image, before)}
	}
	ctx, end := context.WithCancel(t.Context())
	over := make(chan error, 1)
	go func() { over <- d.Run(ctx) }()
	require.Eventually(t, func() bool { answered, _ := d.of.said(); return len(answered) > 0 }, soon, time.Millisecond)
	end()

	require.ErrorIs(t, <-over, ErrNotStopped)
	assert.False(t, d.Holder.Folder.Off(), "it was said to be off")
}

// cannotStop is a machine that ends in order and then fails to say that
// nothing of it runs.
type cannotStop struct{ Machine }

func (cannotStop) Stop() error { return errors.New("exit 1") }

func TestLook_LeavesAMarkThatAnotherReadsForTheNextLook(t *testing.T) {
	was := busy
	t.Cleanup(func() { busy = was })
	// A mark that cannot be removed.
	mark := filepath.Join(t.TempDir(), "full")
	require.NoError(t, os.MkdirAll(filepath.Join(mark, "held"), 0o700))
	p := &Program{FullMark: mark}

	busy = func(error) bool { return false }
	_, err := p.look(KeptFree + 1)
	require.Error(t, err)

	busy = func(error) bool { return true }
	off, err := p.look(KeptFree + 1)
	require.NoError(t, err)
	assert.False(t, off)
}
