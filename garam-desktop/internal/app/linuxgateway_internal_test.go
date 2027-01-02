package app

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// calledGateway counts what reaches it.
type calledGateway struct {
	secret.Gateway
	calls int
}

func (g *calledGateway) Again(context.Context) error                 { g.calls++; return nil }
func (g *calledGateway) SetApps(context.Context, []egress.App) error { g.calls++; return nil }
func (g *calledGateway) TakeBack(context.Context) error              { g.calls++; return nil }

func (g *calledGateway) Ready(context.Context) (bool, error) { g.calls++; return true, nil }
func (g *calledGateway) Set(context.Context, []secret.Copy, map[string][]string) (secret.LeftOut, error) {
	g.calls++
	return nil, nil
}
func (g *calledGateway) SetUnlisted(context.Context, []secret.Copy, map[string][]string) (secret.LeftOut, error) {
	g.calls++
	return nil, nil
}
func (g *calledGateway) Leave(context.Context, []string, map[string]time.Time) error {
	g.calls++
	return nil
}
func (g *calledGateway) Pause(context.Context, map[string]time.Time) error { g.calls++; return nil }
func (g *calledGateway) Drop(context.Context, string, string) (bool, error) {
	g.calls++
	return true, nil
}
func (g *calledGateway) UnlistModelKeys(context.Context) error { g.calls++; return nil }
func (g *calledGateway) HoldNoModelKeys(context.Context) error { g.calls++; return nil }

// A Mac that set up no Linux reaches no gateway, as before it could.
func TestHeldGateway_IsNoGatewayUntilALinuxIsSetUp(t *testing.T) {
	inner, setUp := &calledGateway{}, false
	held := heldGateway{gateway: inner, holds: func() bool { return setUp }}
	every := func() (ready, took bool) {
		ready, err := held.Ready(t.Context())
		require.NoError(t, err)
		_, err = held.Set(t.Context(), nil, nil)
		require.NoError(t, err)
		_, err = held.SetUnlisted(t.Context(), nil, nil)
		require.NoError(t, err)
		require.NoError(t, held.Leave(t.Context(), nil, nil))
		require.NoError(t, held.Pause(t.Context(), nil))
		took, err = held.Drop(t.Context(), "id", "bot")
		require.NoError(t, err)
		require.NoError(t, held.UnlistModelKeys(t.Context()))
		require.NoError(t, held.HoldNoModelKeys(t.Context()))
		require.NoError(t, held.Again(t.Context()))
		require.NoError(t, held.SetApps(t.Context(), nil))
		require.NoError(t, held.TakeBack(t.Context()))
		return ready, took
	}

	ready, took := every()
	assert.False(t, ready)
	assert.False(t, took)
	assert.Zero(t, inner.calls)
	setUp = true
	ready, took = every()
	assert.True(t, ready)
	assert.True(t, took)
	assert.Equal(t, 11, inner.calls)
}

func TestTakingBack_EndsTheLinuxOnlyOnceItsTimeIsOverAndNothingWasTaken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var asked, ended atomic.Int32
		started := time.Now()
		var endedAfter time.Duration
		back := NewTakingBack(t.Context(), func(context.Context) error {
			asked.Add(1)
			return errors.New("refused")
		}, func(context.Context) error {
			endedAfter = time.Since(started)
			ended.Add(1)
			return nil
		}, nil, slog.New(slog.DiscardHandler))

		back.Failed()
		back.Failed()
		time.Sleep(takeBackWithin - time.Second)
		synctest.Wait()
		assert.Zero(t, ended.Load(), "the bots have that long")
		assert.Greater(t, asked.Load(), int32(2), "it is asked again meanwhile")
		back.Wait()

		assert.Equal(t, int32(1), ended.Load())
		assert.Equal(t, takeBackWithin, endedAfter)
	})
}

func TestTakingBack_LeavesALinuxThatTookItBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var asked atomic.Int32
		back := NewTakingBack(t.Context(), func(context.Context) error {
			if asked.Add(1) < 3 {
				return errors.New("no answer")
			}
			return nil
		}, func(context.Context) error {
			t.Error("it was ended")
			return nil
		}, nil, slog.New(slog.DiscardHandler))

		back.Failed()
		back.Wait()
		assert.Equal(t, int32(3), asked.Load())

		// A later failure is taken up anew.
		back.Failed()
		back.Wait()
		assert.Equal(t, int32(4), asked.Load())
	})
}

// The app's end ends the Linux by itself.
func TestTakingBack_GivesUpWithTheApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		back := NewTakingBack(ctx, func(context.Context) error { return errors.New("refused") },
			func(context.Context) error {
				t.Error("it was ended")
				return nil
			}, nil, slog.New(slog.DiscardHandler))

		back.Failed()
		time.Sleep(time.Second)
		cancel()
		back.Wait()
	})
}

// A word that comes while one is taken back is not lost, and a Linux that
// did not end is ended again.
func TestTakingBack_TakesAgainWhatWasSaidMeanwhileAndEndsUntilItDid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var asked int
		var back *TakingBack
		back = NewTakingBack(t.Context(), func(context.Context) error {
			if asked++; asked == 1 {
				back.Failed()
			}
			return nil
		}, func(context.Context) error { return nil }, nil, slog.New(slog.DiscardHandler))
		back.Failed()
		back.Wait()
		assert.Equal(t, 2, asked)

		var ends int
		var stuck []bool
		back = NewTakingBack(t.Context(), func(context.Context) error { return errors.New("refused") },
			func(context.Context) error {
				if ends++; ends < 3 {
					return errors.New("it did not end")
				}
				return nil
			}, nil, slog.New(slog.DiscardHandler))
		back.stuck = func(is bool) { stuck = append(stuck, is) }
		back.Failed()
		back.Wait()
		assert.Equal(t, 3, ends)
		assert.Equal(t, []bool{true, true, false}, stuck)
	})
}
