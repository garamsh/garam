//go:build unix

package linuxsetup

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync/atomic"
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

// slowHolder has that process go on once it is told to end, as one whose
// Linux takes long to end does.
const slowHolder = "GARAM_TEST_SLOW"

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
	if os.Getenv(slowHolder) != "" {
		select {}
	}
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

// opens counts the holders p opens.
func opens(p *Program) *atomic.Int32 {
	opened := &atomic.Int32{}
	p.Open = func(context.Context) error { opened.Add(1); return nil }
	return opened
}

func TestProgram_OpensOneAfterTheOneItToldToEndIsGone(t *testing.T) {
	t.Setenv(slowHolder, "1")
	p := programIn(t)
	opened := opens(p)
	holds(t, p)
	require.NoError(t, p.Outlast(t.Context()), "one that runs is not waited for")
	require.NoError(t, p.Tell(time.Second))
	assert.True(t, p.There())
	assert.True(t, p.Ending())

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, p.Outlast(ctx), context.DeadlineExceeded)
	waited := make(chan error)
	go func() { waited <- p.Outlast(t.Context()) }()
	select {
	case err := <-waited:
		t.Fatal("it did not wait", err)
	case <-time.After(300 * time.Millisecond):
	}
	// It dies as it ends.
	pid, _ := p.Folder.Holder()
	require.NoError(t, syscall.Kill(pid, syscall.SIGKILL))
	require.NoError(t, <-waited)
	assert.False(t, p.Ending())
	require.NoError(t, p.Start(t.Context()))
	assert.Equal(t, int32(1), opened.Load())
}

func TestProgram_AbandonsTheOneThatComesLate(t *testing.T) {
	p := programIn(t)
	told := make(chan os.Signal, 1)
	signal.Notify(told, syscall.SIGTERM)
	defer signal.Stop(told)
	abandoned := make(chan struct{})
	go func() { defer close(abandoned); p.Abandon() }()
	time.Sleep(200 * time.Millisecond)
	release, err := p.Folder.Alone(t.Context())
	require.NoError(t, err)
	defer func() { assert.NoError(t, release()) }()
	select {
	case <-told:
	case <-time.After(5 * time.Second):
		t.Fatal("it was not told to end")
	}
	<-abandoned
	assert.True(t, p.Ending())
}
