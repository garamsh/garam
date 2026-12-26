package loginrun

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// A look may last two minutes, and whoever asks meanwhile has a time of their own.
func TestConfines_WhoeverWaitsForALookGivesUpInTheirOwnTime(t *testing.T) {
	var e Engines
	end, err := e.looking.take(t.Context())
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- e.Confines(ctx, hostworkspace.ClaudeHarness) }()
	select {
	case err := <-done:
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(5 * time.Second):
		t.Fatal("it waits for the look past its own time")
	}

	end()
	again, err := e.looking.take(t.Context())
	require.NoError(t, err, "and the turn is free once the look ends")
	again()
}
