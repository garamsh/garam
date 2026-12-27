package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

type heldMemory struct {
	limit uint64
	fails error
	none  bool
}

func (h *heldMemory) BotsMemory() *v1alpha1.BotsMemory {
	if h.none {
		return nil
	}

	return &v1alpha1.BotsMemory{LimitBytes: h.limit, DefaultBytes: 8, MinBytes: 2, MaxBytes: 16}
}

func (h *heldMemory) SetBotsMemory(ctx context.Context, limit uint64) error {
	if h.fails != nil {
		return h.fails
	}
	h.limit = limit

	return ctx.Err()
}

func TestSetBotsMemory_TakesWhatTheBoundsHoldAndTellsThePlace_PLACE4(t *testing.T) {
	held := &heldMemory{limit: 8}
	s := &service{opts: Options{BotsMemory: held, Now: time.Now}, changes: map[changeKey]changeMark{}, wake: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.NoError(t, s.SetBotsMemory(ctx, 4), "a client that went leaves no change half made")
	assert.Equal(t, uint64(4), s.Place().BotsMemory.LimitBytes)
	assert.NotEmpty(t, s.changes, "the place's change is told")
	require.NoError(t, s.SetBotsMemory(t.Context(), 0))

	for _, limit := range []uint64{1, 17} {
		assert.ErrorIs(t, s.SetBotsMemory(t.Context(), limit), ErrInvalidRequest)
	}
	held.fails = errors.New("refused")
	assert.ErrorIs(t, s.SetBotsMemory(t.Context(), 4), ErrNotKept)

	held.none = true
	assert.Nil(t, s.Place().BotsMemory)
	assert.ErrorIs(t, s.SetBotsMemory(t.Context(), 4), ErrNotFound)
	assert.ErrorIs(t, (&service{}).SetBotsMemory(t.Context(), 4), ErrNotFound)
}
