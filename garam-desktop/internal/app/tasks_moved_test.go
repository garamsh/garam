package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
)

// mover fails its moves with fails, in turn, and then makes them.
type mover struct {
	moves  int
	fails  []error
	failed bool
}

func (m *mover) MoveTasks(context.Context) (personaltask.Copied, error) {
	m.moves++
	m.failed = len(m.fails) > 0
	if len(m.fails) == 0 {
		return personaltask.Copied{}, nil
	}
	err := m.fails[0]
	m.fails = m.fails[1:]
	return personaltask.Copied{Failed: []string{"p1"}}, err
}

// A mover that failed has moved nothing.
func (m *mover) TasksMoved() bool { return m.moves > 0 && len(m.fails) == 0 && !m.failed }

func (m *mover) UnopenedTasks(context.Context) ([]string, error) { return []string{"t1"}, nil }

func TestTaskMoving_WaitsForTheVersionToBeReady(t *testing.T) {
	m, ready := &mover{}, make(chan struct{})
	moving := app.NewTaskMoving(t.Context(), ready, m, nil)

	require.NoError(t, moving.Move(t.Context()))
	assert.Zero(t, m.moves)
	assert.False(t, moving.Moved())

	close(ready)
	require.NoError(t, moving.Move(t.Context()))
	assert.Equal(t, 1, m.moves)
	assert.True(t, moving.Moved())
}

func TestTaskMoving_TriesAgainLaterAndLaterWhatFailed(t *testing.T) {
	full := errors.New("no room")
	m, ready := &mover{fails: []error{full, full, full}}, make(chan struct{})
	close(ready)
	waits, wake := make(chan time.Duration), make(chan struct{})
	moving := app.NewTaskMoving(t.Context(), ready, m, func(ctx context.Context, d time.Duration) error {
		select {
		case waits <- d:
		case <-ctx.Done():
			return ctx.Err()
		}
		<-wake
		return nil
	})

	require.ErrorIs(t, moving.Move(t.Context()), full)
	assert.False(t, moving.Moved())
	unmoved, unopened := moving.Left()
	assert.Equal(t, []string{"p1"}, unmoved)
	assert.Equal(t, []string{"t1"}, unopened)
	for _, want := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
		assert.Equal(t, want, <-waits)
		wake <- struct{}{}
	}

	assert.Eventually(t, func() bool {
		unmoved, _ := moving.Left()
		return len(unmoved) == 0
	}, time.Second, time.Millisecond)
}

func TestTaskMoving_LeavesALockedCoworkToItsOpening(t *testing.T) {
	m, ready := &mover{fails: []error{page.ErrLocked}}, make(chan struct{})
	close(ready)
	slept := make(chan struct{}, 1)
	moving := app.NewTaskMoving(t.Context(), ready, m, func(context.Context, time.Duration) error {
		slept <- struct{}{}
		return context.Canceled
	})

	require.ErrorIs(t, moving.Move(t.Context()), page.ErrLocked)

	select {
	case <-slept:
		t.Fatal("it waits to try a locked Cowork again")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestTaskMoving_SettlesWhatWasMovedBeforeItSaysSo(t *testing.T) {
	m, ready := &mover{}, make(chan struct{})
	close(ready)
	moving := app.NewTaskMoving(t.Context(), ready, m, nil)
	said := []bool{}
	moving.Then(func(context.Context, []string) error {
		said = append(said, moving.Moved())
		return nil
	})

	require.NoError(t, moving.Move(t.Context()))

	assert.Equal(t, []bool{false}, said)
	assert.True(t, moving.Moved())
}
