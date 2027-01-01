package engine_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
)

func TestFetchedService_HoldsWhatThePlaceHolds(t *testing.T) {
	got := engine.NewFetchedService(func(context.Context) map[string]bool {
		return map[string]bool{"codex": true}
	}).List(t.Context())

	require.NotEmpty(t, got)
	for _, each := range got {
		assert.True(t, each.Fetched, each.ID)
		assert.Equal(t, each.ID == "codex", each.Installed, each.ID)
		assert.Empty(t, each.Missing, each.ID)
	}
}
