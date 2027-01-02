package engine_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
)

func TestFetchedService_HoldsWhatThePlaceHolds(t *testing.T) {
	got := listed(t, engine.NewFetchedService(func(context.Context) (map[string]bool, error) {
		return map[string]bool{"codex": true, "claude-code": false}, nil
	}))

	require.NotEmpty(t, got)
	for _, each := range got {
		assert.True(t, each.Fetched, each.ID)
		assert.Equal(t, each.ID == "codex", each.Installed, each.ID)
		assert.Equal(t, each.ID != "codex" && each.ID != "claude-code", each.Unfetchable, each.ID)
		assert.Empty(t, each.Missing, each.ID)
	}
}

// A place that does not answer is not one that holds nothing.
func TestFetchedService_FailsWhereThePlaceDoesNotSay(t *testing.T) {
	_, err := engine.NewFetchedService(func(context.Context) (map[string]bool, error) {
		return nil, errors.New("no answer")
	}).List(t.Context())

	require.Error(t, err)
}
