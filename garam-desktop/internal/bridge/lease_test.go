package bridge_test

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

const leased = 200 * time.Millisecond

func lease(t *testing.T, fail int32) (*bridge.Lease, *atomic.Int32) {
	t.Helper()
	var ends atomic.Int32
	return bridge.NewLease(t.Context(), leased, func(context.Context) error {
		if ends.Add(1) <= fail {
			return errors.New("made up")
		}
		return nil
	}, slog.New(slog.DiscardHandler)), &ends
}

// hold has one connection hold l until the returned func is called.
func hold(t *testing.T, l *bridge.Lease) (release func()) {
	t.Helper()
	held, done, over := make(chan struct{}), make(chan struct{}), make(chan struct{})
	target := l.Hold(func(context.Context, net.Conn) error {
		close(held)
		<-done
		return nil
	})
	go func() {
		defer close(over)
		assert.NoError(t, target(t.Context(), nil))
	}()
	<-held
	return func() { close(done); <-over }
}

// A bridge that starts with no app there ends what may be held, once.
func TestLease_EndsOnceWhereNoAppComes(t *testing.T) {
	_, ends := lease(t, 0)
	require.Eventually(t, func() bool { return ends.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
	time.Sleep(3 * leased)
	assert.EqualValues(t, 1, ends.Load())
}

// It ends only once the last connection has been gone for the lease.
func TestLease_EndsOnceTheLastConnectionIsGone(t *testing.T) {
	l, ends := lease(t, 0)
	first, second := hold(t, l), hold(t, l)
	first()
	time.Sleep(3 * leased)
	require.Zero(t, ends.Load(), "ended with an app there")

	second()
	// One that comes back in time keeps it.
	third := hold(t, l)
	time.Sleep(3 * leased)
	require.Zero(t, ends.Load(), "ended though the app came back")

	third()
	require.Eventually(t, func() bool { return ends.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
	time.Sleep(3 * leased)
	assert.EqualValues(t, 1, ends.Load(), "ended over and over")
}

// What could not be ended is still held.
func TestLease_TriesAnEndThatFailedAgain(t *testing.T) {
	_, ends := lease(t, 2)
	require.Eventually(t, func() bool { return ends.Load() == 3 }, 5*time.Second, 10*time.Millisecond)
	time.Sleep(3 * leased)
	assert.EqualValues(t, 3, ends.Load())
}
