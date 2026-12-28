package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
)

type mover struct{ moves int }

func (m *mover) MoveTasks(context.Context) (personaltask.Copied, error) {
	m.moves++
	return personaltask.Copied{}, nil
}

func TestMoveTasks_WaitsForTheVersionToBeReady(t *testing.T) {
	m, ready := &mover{}, make(chan struct{})

	require.NoError(t, app.MoveTasks(t.Context(), ready, m))
	assert.Zero(t, m.moves)

	close(ready)
	require.NoError(t, app.MoveTasks(t.Context(), ready, m))
	assert.Equal(t, 1, m.moves)
}
