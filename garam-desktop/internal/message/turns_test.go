package message_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func TestAddWait_IsOfTheIsolationItsTurnStartedUnder(t *testing.T) {
	for name, between := range map[string]func(*testing.T, *hub){
		"switched in the middle of the turn": func(*testing.T, *hub) {},
		"and the daemon ran the turn again from its start": func(t *testing.T, h *hub) {
			h.restarted = true
			h.deliver(t)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, start := working(t)
			h.isolationIs = func(string) (string, error) { return "switched", nil }
			between(t, h)

			_, err := h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))
			require.NoError(t, err)
			h.deliver(t)

			held, err := h.HeldWaits(t.Context())
			require.NoError(t, err)
			assert.Empty(t, held)
			wakes := h.wakes(t, "mira")
			require.Len(t, wakes, 1)
			require.NotNil(t, wakes[0].Woke)
			assert.Len(t, wakes[0].Woke.Switched, 1)
		})
	}
}

func TestAddWait_OfATurnWhoseIsolationWasNotToldIsReadWhenAsked(t *testing.T) {
	h := team(t)
	h.isolated = true
	h.isolationIs = func(string) (string, error) { return "", message.ErrIsolationUnstated }
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	h.deliver(t)

	_, err = h.AddWait(t.Context(), "mira", start.ID, after(time.Hour))

	require.Error(t, err)
	held, err := h.HeldWaits(t.Context())
	require.NoError(t, err)
	assert.Empty(t, held)
}

func TestHoldTurns_GivesTheBotNothingUntilReleased(t *testing.T) {
	h, start := working(t)
	h.end(t, "mira", start.ID, "done")
	release := h.HoldTurns([]string{"mira"})

	next, err := h.ask(t, "mira", "next")
	require.NoError(t, err)
	h.deliver(t)
	h.deliver(t)

	state := func() message.TaskState {
		all, err := h.Conversation(t.Context(), participant.OwnerID, "mira")
		require.NoError(t, err)
		i := slices.IndexFunc(all, func(e message.Entry) bool { return e.ID == next.ID })
		require.GreaterOrEqual(t, i, 0)
		return all[i].Task
	}
	turns, err := h.Turns(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{next.ID}, turns)
	assert.Equal(t, message.TaskPending, state())

	release()
	h.deliver(t)

	assert.Equal(t, message.TaskGiven, state())
	turns, err = h.Turns(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{next.ID}, turns, "the given one, once")
}

func TestHoldTurns_WaitsForATurnBeingGiven(t *testing.T) {
	h := team(t)
	_, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	giving, given := make(chan struct{}), make(chan struct{})
	h.giving = func() {
		close(giving)
		<-given
	}
	delivered, held := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(delivered)
		_, _ = h.Deliver(context.Background())
	}()
	<-giving

	go func() {
		defer close(held)
		h.HoldTurns([]string{"mira"})
	}()

	assert.Never(t, func() bool {
		select {
		case <-held:
			return true
		default:
			return false
		}
	}, 50*time.Millisecond, 5*time.Millisecond)
	close(given)
	<-held
	<-delivered
}
