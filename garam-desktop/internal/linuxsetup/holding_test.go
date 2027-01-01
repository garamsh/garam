//go:build unix

package linuxsetup

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/holder"
)

// aHolder is this test run as a process that holds a folder until it is
// told to end.
const aHolder = "GARAM_TEST_HOLDS"

func TestMain(m *testing.M) {
	dir := os.Getenv(aHolder)
	if dir == "" {
		os.Exit(m.Run())
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	release, err := bridge.Folder(dir).Alone(ctx)
	if err != nil {
		os.Exit(1)
	}
	_, _ = os.Stdout.WriteString("held\n")
	<-ctx.Done()
	stop()
	_ = release()
	os.Exit(0)
}

func programIn(t *testing.T) *Program {
	t.Helper()
	dir, err := os.MkdirTemp("", "p")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	return &Program{
		Folder: bridge.Folder(dir), Said: filepath.Join(dir, "why"),
		Is: func(int) bool { return true },
	}
}

// holds runs another process that holds the folder of p.
func holds(t *testing.T, p *Program) {
	t.Helper()
	self := exec.CommandContext(t.Context(), os.Args[0]) //nolint:gosec // this test
	self.Env = append(os.Environ(), aHolder+"="+string(p.Folder))
	out, err := self.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, self.Start())
	gone := make(chan struct{})
	t.Cleanup(func() { <-gone })
	said, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "held\n", said)
	go func() { defer close(gone); _ = self.Wait() }()
}

func TestProgram_EndsTheProcessThatHolds(t *testing.T) {
	p := programIn(t)
	require.NoError(t, p.Stop(t.Context()), "none holds")
	holds(t, p)
	assert.True(t, p.There())
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	require.NoError(t, p.Stop(ctx))
	assert.False(t, p.There())
}

// A process does not end itself by what it wrote in the folder.
func TestProgram_SaysThatAHolderDidNotEnd(t *testing.T) {
	p := programIn(t)
	p.endsWithin = 300 * time.Millisecond
	deaf := make(chan os.Signal, 10)
	signal.Notify(deaf, syscall.SIGTERM)
	defer signal.Stop(deaf)
	release, err := p.Folder.Alone(t.Context())
	require.NoError(t, err)
	defer func() { assert.NoError(t, release()) }()
	require.ErrorContains(t, p.Stop(t.Context()), "did not end")
	assert.Len(t, deaf, 1, "it is told once")
}

func TestProgram_OpensOneWhereNoneHoldsAndForgetsWhyTheLastEnded(t *testing.T) {
	p := programIn(t)
	opened := 0
	p.Open = func(context.Context) error { opened++; return nil }
	require.NoError(t, holder.Say(p.Said, holder.ErrOtherKey))
	assert.Equal(t, holder.WhyOtherKey, p.Why())
	require.NoError(t, p.Start(t.Context()))
	assert.Equal(t, 1, opened)
	assert.Equal(t, holder.WhyNone, p.Why())
	holds(t, p)
	require.NoError(t, p.Start(t.Context()))
	assert.Equal(t, 1, opened)
	require.NoError(t, p.Stop(t.Context()))
}

// The number that a holder left may be another program's by now.
func TestProgram_TellsNoProcessThatIsNoHolder(t *testing.T) {
	p := programIn(t)
	p.endsWithin = 300 * time.Millisecond
	p.Is = func(int) bool { return false }
	told := make(chan os.Signal, 10)
	signal.Notify(told, syscall.SIGTERM)
	defer signal.Stop(told)
	release, err := p.Folder.Alone(t.Context())
	require.NoError(t, err)
	defer func() { assert.NoError(t, release()) }()
	require.ErrorContains(t, p.Stop(t.Context()), "did not end")
	assert.Empty(t, told)
}

// A holder's Linux ends in order, for as long as it has for that.
func TestProgram_WaitsLongerThanAHolderTakesToEnd(t *testing.T) {
	assert.Greater(t, endsWithin, holder.OffLimit)
}

// The app's end says so to the holder and does not wait for its Linux to
// end.
func TestProgram_TellsTheOneThatRunsToEnd(t *testing.T) {
	p := programIn(t)
	require.NoError(t, p.Tell(time.Second), "none holds")
	holds(t, p)

	require.NoError(t, p.Tell(time.Second))

	assert.Eventually(t, func() bool { return !p.There() }, 10*time.Second, 10*time.Millisecond)
}

// A number that a holder left may be another program's by now.
func TestProgram_TellsNothingToWhatIsNoHolder(t *testing.T) {
	p := programIn(t)
	p.Is = func(int) bool { return false }
	holds(t, p)

	require.Error(t, p.Tell(200*time.Millisecond))

	assert.True(t, p.There())
	p.Is = func(int) bool { return true }
	require.NoError(t, p.Stop(t.Context()))
}
