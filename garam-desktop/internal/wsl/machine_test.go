package wsl_test

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

// host is a wsl.exe whose distribution can be held and ended.
type host struct {
	*fake
	mu sync.Mutex
	// did is what was run in the distribution, in order.
	did []string
	// ran is the arguments of each stream.
	ran [][]string
	// holding says that a run holds it.
	holding bool
	// lacks has the distribution hold no image until one is put in, and
	// put is what came with it.
	lacks bool
	put   string
	// open fails the run that mounts the programs, and stays fails the
	// ending of the distribution.
	open, stays bool
	// ends ends the run that holds, as a distribution that ends does.
	ends chan struct{}
	// ask keeps a poweroff from returning until it is closed.
	ask chan struct{}
	// clock is what a setting of the clock does.
	clock func() error
	// during is called as the units are started.
	during func()
}

func (h *host) note(what string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.did = append(h.did, what)
}

func (h *host) done() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.did)
}

func (h *host) Run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	script := args[len(args)-1]
	switch {
	case args[0] == "--terminate":
		h.note("terminate " + args[1])
		if h.stays {
			return nil, errors.New("exit 1")
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.holding {
			h.holding = false
			h.ends <- struct{}{}
		}
		return nil, nil
	case script == "infinity":
		h.mu.Lock()
		h.did, h.holding = append(h.did, "hold"), true
		h.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-h.ends:
		}
		return nil, errors.New("exit 1")
	case strings.Contains(script, "cat >"):
		h.note("put")
		came, err := io.ReadAll(stdin)
		h.put, h.lacks = string(came)+" "+script, false
		return nil, err
	case strings.Contains(script, "mount -t squashfs"):
		h.note("mount")
		if h.lacks {
			return nil, &wsl.Error{Args: args, Said: "garam: the walls are closed", Err: exit(3)}
		}
		if h.open {
			return nil, &wsl.Error{Args: args, Err: errors.New("exit 1")}
		}
		return nil, nil
	case strings.Contains(script, "garam-bot-daemon"):
		h.note("units")
		if h.during != nil {
			h.during()
		}
		return nil, nil
	case strings.Contains(script, "date -u -s @"):
		h.note("clock " + script[strings.Index(script, "@")+1:])
		if h.clock != nil {
			return nil, h.clock()
		}
		return nil, nil
	case strings.Contains(script, "poweroff"):
		h.note("poweroff")
		<-h.ask
		return nil, nil
	}
	return h.fake.Run(ctx, stdin, args...)
}

func (h *host) Stream(args ...string) (net.Conn, error) {
	h.ran = append(h.ran, args)
	near, far := net.Pipe()
	_ = far.Close()
	return near, nil
}

// machine is one of a distribution that garam made.
func machine(t *testing.T) (*wsl.Machine, *host) {
	t.Helper()
	h := &host{fake: newFake(), ends: make(chan struct{}, 1), ask: make(chan struct{})}
	d := distributions(t, h.fake)
	name, err := d.Import(t.Context(), snapshot, system(t, "./a"))
	require.NoError(t, err)
	d.WSL = h
	m := wsl.NewMachine(d, h, name, strings.Repeat("a", 64))
	t.Cleanup(func() { h.stays = false; _ = m.Stop() })
	return m, h
}

func runs(m *wsl.Machine) bool {
	select {
	case <-m.Done():
		return false
	default:
		return true
	}
}

func eventually(t *testing.T, h *host, what string) {
	t.Helper()
	require.Eventually(t, func() bool { return slices.Contains(h.done(), what) }, 5*time.Second, time.Millisecond)
}

func TestMachine_IsHeldBeforeItsProgramsAreMountedAndStartedAfter(t *testing.T) {
	m, h := machine(t)

	require.NoError(t, m.Start(t.Context()))

	eventually(t, h, "hold")
	did := h.done()
	assert.Less(t, slices.Index(did, "mount"), slices.Index(did, "units"))
	assert.Equal(t, "terminate "+m.Name, did[0], "what still ran of it is not ended first")
	assert.True(t, runs(m))
	require.NoError(t, m.Stop())
	assert.False(t, runs(m))
	assert.Contains(t, h.done(), "terminate "+m.Name)
}

func TestMachine_StartsNothingOfGaramsWhereThePCIsLetIn(t *testing.T) {
	m, h := machine(t)
	h.open = true

	require.ErrorIs(t, m.Start(t.Context()), wsl.ErrOpen)

	assert.NotContains(t, h.done(), "units")
}

func TestMachine_LeavesADistributionThatGaramDidNotMake(t *testing.T) {
	m, h := machine(t)
	h.distributions[m.Name] = map[string]file{}

	require.ErrorIs(t, m.Start(t.Context()), wsl.ErrNotOurs)
	require.NoError(t, m.Stop())

	assert.False(t, runs(m))
	assert.Empty(t, h.done())
}

func TestMachine_IsEndedWhereNothingHoldsItAnyMore(t *testing.T) {
	m, h := machine(t)
	require.NoError(t, m.Start(t.Context()))
	eventually(t, h, "hold")

	h.ends <- struct{}{}

	select {
	case <-m.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("it is said to run still")
	}
	// The first ending is the one of what a holder before left running.
	ends := slices.DeleteFunc(h.done(), func(what string) bool { return what != "terminate "+m.Name })
	assert.Len(t, ends, 2, "what nothing holds is not ended")
}

func TestMachine_IsNotStartedWhereItWasLostWhileItsProgramsWereStarted(t *testing.T) {
	m, h := machine(t)
	h.during = func() {
		eventually(t, h, "hold")
		h.ends <- struct{}{}
		<-m.Done()
	}

	require.Error(t, m.Start(t.Context()))

	h.during = nil
	require.NoError(t, m.Stop())
	ends := slices.DeleteFunc(h.done(), func(what string) bool { return what != "terminate "+m.Name })
	assert.Len(t, ends, 3, "what was started again is not ended")
}

func TestMachine_IsNotSaidToBeOffWhereWhatWasLeftRunningCouldNotBeEnded(t *testing.T) {
	m, h := machine(t)
	h.stays = true

	require.Error(t, m.Start(t.Context()))
	require.Error(t, m.Stop())

	assert.True(t, runs(m))
	assert.NotContains(t, h.done(), "hold")
}

func TestMachine_RunsStillWhereItCouldNotBeEnded(t *testing.T) {
	m, h := machine(t)
	require.NoError(t, m.Start(t.Context()))
	h.stays = true

	require.Error(t, m.Stop())

	assert.True(t, runs(m))
}

func TestMachine_IsAskedToTurnOffWithoutWaitingAndOnceAtATime(t *testing.T) {
	m, h := machine(t)
	require.NoError(t, m.Start(t.Context()))

	require.NoError(t, m.TurnOff())
	require.NoError(t, m.TurnOff())

	eventually(t, h, "poweroff")
	time.Sleep(10 * time.Millisecond)
	assert.Equal(t, 1, strings.Count(strings.Join(h.done(), ";"), "poweroff"))
	close(h.ask)
}

func TestMachine_ReachesTheBridgeAsTheAccountOfTheDaemonWhileItRuns(t *testing.T) {
	m, h := machine(t)
	require.NoError(t, m.Start(t.Context()))

	c, err := m.Connect(t.Context(), bridge.Port)

	require.NoError(t, err)
	require.NoError(t, c.Close())
	require.Len(t, h.ran, 1)
	assert.Equal(t, []string{"--distribution", m.Name, "--user", "garam", "--exec", "/usr/lib/garam/programs/garam-linux-bridge"}, h.ran[0][:6])
	assert.NotContains(t, h.ran[0], "--vsock")
	_, err = m.Connect(t.Context(), bridge.Port+1)
	require.Error(t, err)

	require.NoError(t, m.Stop())
	_, err = m.Connect(t.Context(), bridge.Port)
	require.Error(t, err, "a run would start the distribution again")
	assert.Len(t, h.ran, 1)
}

func TestMachine_SetsTheClockOfTheDistributionItHolds(t *testing.T) {
	m, h := machine(t)
	require.NoError(t, m.SetClock(t.Context()))
	assert.Empty(t, h.done(), "a run would start one that is not held")
	require.NoError(t, m.Start(t.Context()))
	eventually(t, h, "hold")

	from := time.Now().Add(-time.Second)
	require.NoError(t, m.SetClock(t.Context()))

	did := h.done()
	said, ok := strings.CutPrefix(did[len(did)-1], "clock ")
	require.True(t, ok, did)
	seconds, err := strconv.ParseFloat(said, 64)
	require.NoError(t, err)
	assert.WithinRange(t, time.UnixMilli(int64(seconds*1000)), from, time.Now().Add(time.Second))
	require.NoError(t, m.Stop())
	ran := len(h.done())
	require.NoError(t, m.SetClock(t.Context()))
	assert.Len(t, h.done(), ran, "a run would start the distribution again")
}

func clocks(h *host) (n int) {
	for _, what := range h.done() {
		if strings.HasPrefix(what, "clock ") {
			n++
		}
	}
	return n
}

// WSL may be slow or fail just after the PC woke.
func TestMachine_SetsTheClockAgainWhereARunFailedOrWasSlow(t *testing.T) {
	was := *wsl.ClockSlack
	*wsl.ClockSlack = 100 * time.Millisecond
	t.Cleanup(func() { *wsl.ClockSlack = was })
	for name, first := range map[string]func() error{
		"failed": func() error { return errors.New("exit 1") },
		"slow":   func() error { time.Sleep(200 * time.Millisecond); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			m, h := machine(t)
			require.NoError(t, m.Start(t.Context()))
			h.clock = func() error {
				if clocks(h) == 1 {
					return first()
				}
				return nil
			}

			require.NoError(t, m.SetClock(t.Context()))

			assert.Equal(t, 2, clocks(h))
			h.clock = func() error { return errors.New("exit 1") }
			require.Error(t, m.SetClock(t.Context()))
			assert.Equal(t, 5, clocks(h), "it goes on without an end")
		})
	}
}

// A sign-out leaves seconds, which a setting of the clock must not
// take.
func TestMachine_IsAskedToTurnOffWhileItsClockIsSetAndStoppedAfter(t *testing.T) {
	m, h := machine(t)
	require.NoError(t, m.Start(t.Context()))
	set := make(chan struct{})
	h.clock = func() error { <-set; return nil }
	asked := make(chan error, 1)
	go func() { asked <- m.SetClock(t.Context()) }()
	require.Eventually(t, func() bool { return clocks(h) == 1 }, 5*time.Second, time.Millisecond)

	require.NoError(t, m.TurnOff())

	eventually(t, h, "poweroff")
	close(h.ask)
	stopped := make(chan error, 1)
	go func() { stopped <- m.Stop() }()
	select {
	case <-stopped:
		t.Fatal("it was said to be stopped while a run could still start it")
	case <-time.After(100 * time.Millisecond):
	}
	close(set)
	require.NoError(t, <-stopped)
	<-asked
}

// exit is how a run that ended with a status fails.
type exit int

func (e exit) Error() string { return "exit status " + strconv.Itoa(int(e)) }
func (e exit) ExitCode() int { return int(e) }

func TestMachine_PutsInTheImageThatTheDistributionDoesNotKeep(t *testing.T) {
	m, h := machine(t)
	h.lacks = true
	m.Keep = []string{strings.Repeat("b", 64)}
	m.Image = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("image")), nil }

	require.NoError(t, m.Start(t.Context()))

	assert.Equal(t, []string{"mount", "put", "mount", "units"}, slices.DeleteFunc(h.done(), func(what string) bool {
		return what == "hold" || strings.HasPrefix(what, "terminate")
	}))
	assert.True(t, strings.HasPrefix(h.put, "image "), h.put)
	assert.Contains(t, h.put, m.Keep[0])
}

func TestMachine_StartsNothingWhereTheImageIsNeitherKeptNorAtHand(t *testing.T) {
	m, h := machine(t)
	h.lacks = true

	require.ErrorIs(t, m.Start(t.Context()), wsl.ErrPrograms)

	assert.NotContains(t, h.done(), "units")
}

// A run in a distribution that ended would start it again.
func TestMachine_RunsNothingInADistributionThatIsNoLongerHeld(t *testing.T) {
	m, h := machine(t)
	require.NoError(t, m.Start(t.Context()))
	h.ends <- struct{}{}
	<-m.Done()

	_, err := m.Connect(t.Context(), bridge.Port)
	require.Error(t, err)
	require.NoError(t, m.TurnOff())
	require.NoError(t, m.Stop())

	assert.NotContains(t, h.done(), "poweroff")
	assert.Empty(t, h.ran)
}

func TestMachine_EndsAfterAnAskingThatIsInFlight(t *testing.T) {
	m, h := machine(t)
	require.NoError(t, m.Start(t.Context()))
	require.NoError(t, m.TurnOff())
	eventually(t, h, "poweroff")
	stopped := make(chan error, 1)
	go func() { stopped <- m.Stop() }()

	select {
	case <-stopped:
		t.Fatal("it was said to be stopped while an asking could still start it")
	case <-time.After(100 * time.Millisecond):
	}
	close(h.ask)

	require.NoError(t, <-stopped)
	assert.Equal(t, "terminate "+m.Name, h.done()[len(h.done())-1])
}
