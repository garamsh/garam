package app

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// begunRuns begins the run of each turn under the turn's own ID, or
// fails.
type begunRuns struct {
	botrun.Service
	fails error
}

func (b begunRuns) Begin(context.Context, string, string, message.RunStart) error { return b.fails }

func (b begunRuns) In(ctx context.Context, _, turn string) (context.Context, error) {
	return botrun.WithID(ctx, "run of "+turn), nil
}

func TestLateRunsBegin_TheBotHasItsToolsInTheRunBeforeTheTurn(t *testing.T) {
	var listed []string
	runs := &lateRuns{service: begunRuns{}, ready: func(ctx context.Context, bot string) error {
		listed = append(listed, botrun.Of(ctx)+" "+bot)
		return errors.New("garam is down")
	}}

	require.NoError(t, runs.Begin(t.Context(), "mira", "t1", message.RunStart{}), "the turn goes on without them")

	assert.Equal(t, []string{"run of t1 mira"}, listed)

	runs.service = begunRuns{fails: message.ErrRunWaits}
	require.ErrorIs(t, runs.Begin(t.Context(), "mira", "t2", message.RunStart{}), message.ErrRunWaits)
	assert.Len(t, listed, 1, "no run began")
}

func TestLateRunsBegin_ATurnWaitsOnlySoLongForItsTools(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runs := &lateRuns{service: begunRuns{}, ready: func(ctx context.Context, _ string) error {
			<-ctx.Done()
			return ctx.Err()
		}}
		began := time.Now()

		require.NoError(t, runs.Begin(t.Context(), "mira", "t1", message.RunStart{}))

		assert.Equal(t, readyWithin, time.Since(began))
	})
}
