package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/store"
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
	require.NoError(t, runs.Begin(t.Context(), "mira", "t1", message.RunStart{}))
	assert.Len(t, listed, 1, "the same turn has them already")
	assert.Equal(t, missingTools, runs.told("mira", "t1"))
	assert.Empty(t, runs.told("mira", "t2"), "another turn")
	assert.Empty(t, runs.told("noor", "t1"), "another bot")

	runs.service = begunRuns{fails: message.ErrRunWaits}
	require.ErrorIs(t, runs.Begin(t.Context(), "mira", "t2", message.RunStart{}), message.ErrRunWaits)
	assert.Len(t, listed, 1, "no run began")
}

func TestLateRunsBegin_ATurnWaitsForItsToolsWithoutTheOtherBots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		asked := 0
		runs := &lateRuns{service: begunRuns{}, ready: func(ctx context.Context, bot string) error {
			if bot != "mira" {
				return nil
			}
			asked++
			<-ctx.Done()
			return ctx.Err()
		}}
		began := time.Now()

		require.ErrorIs(t, runs.Begin(t.Context(), "mira", "t1", message.RunStart{}), message.ErrRunAsked)
		assert.Empty(t, runs.told("mira", "t1"), "they may still come")
		assert.Equal(t, heldWithin, time.Since(began))
		require.NoError(t, runs.Begin(t.Context(), "noor", "n1", message.RunStart{}))
		assert.Equal(t, heldWithin, time.Since(began))

		time.Sleep(readyWithin - heldWithin)
		synctest.Wait()
		require.NoError(t, runs.Begin(t.Context(), "mira", "t1", message.RunStart{}), "the turn goes on without them")
		assert.Equal(t, readyWithin, time.Since(began))
		assert.Equal(t, missingTools, runs.told("mira", "t1"))
		assert.Empty(t, runs.told("noor", "n1"), "a bot that has its tools")
		assert.Equal(t, 1, asked)
	})
}

// none is the runs of a bot that has none, as a personal one.
type none struct{ begunRuns }

func (none) In(ctx context.Context, _, _ string) (context.Context, error) { return ctx, nil }

func TestLateRunsBegin_ABotWithNoRunIsToldOfNoMissingTools(t *testing.T) {
	runs := &lateRuns{service: none{}, ready: func(context.Context, string) error { return errors.New("garam is down") }}

	require.NoError(t, runs.Begin(t.Context(), "noor", "t1", message.RunStart{}))

	assert.Empty(t, runs.told("noor", "t1"))
}

func TestLateRunsBegin_ASideBotsRunPutsNoToolsOnItsBot(t *testing.T) {
	var listed []string
	runs := &lateRuns{service: begunRuns{}, ready: func(_ context.Context, bot string) error {
		listed = append(listed, bot)
		return nil
	}}

	require.NoError(t, runs.Begin(t.Context(), "mira", "t1", message.RunStart{Lane: "worker-1"}))

	assert.Empty(t, listed)
}

// wrapped records what the runs were asked to read turns through.
type wrapped struct {
	botrun.Service
	n *int
}

func (w wrapped) ReadTurns(func(botrun.Turns) botrun.Turns) { *w.n++ }

func TestLateRunsReadTurns_ReachesRunsMadeBeforeAndAfter(t *testing.T) {
	var n int
	runs := &lateRuns{}

	runs.ReadTurns(func(others botrun.Turns) botrun.Turns { return others })

	assert.Len(t, runs.wraps, 1, "kept until the runs are made")
	runs.service = wrapped{n: &n}
	runs.ReadTurns(func(others botrun.Turns) botrun.Turns { return others })
	assert.Equal(t, 1, n)
}

// The app's workers are told to garam, and their turns are read as the
// bots' own are: a run of one whose turn the runs cannot find is ended.
func TestNewWorkerRuns_HasTheRunsReadTheWorkersTurns(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "garam.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })
	runs := &lateRuns{}

	NewWorkerRuns(db, &place.Client{}, struct{ secret.Service }{}, struct{ message.Service }{}, runs, func() int { return 0 }, nil, nil, time.Now)

	assert.Len(t, runs.wraps, 1)
}
