package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSayIdle_KeepsALineThatGivesNoTask(t *testing.T) {
	h, start := working(t)
	before, err := h.GivenTasks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, before, "the turn in hand of "+start.ID)

	require.NoError(t, h.SayIdle(t.Context(), "mira", "w1", "Notes"))
	require.NoError(t, h.SayIdle(t.Context(), "mira", "w1", "Notes"), "said again")
	h.deliver(t)

	lines := h.wakes(t, "mira")
	require.Len(t, lines, 1)
	require.NotNil(t, lines[0].Woke)
	assert.Equal(t, "Notes", lines[0].Woke.Idle)
	after, err := h.GivenTasks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, before, after)

	h.end(t, "mira", start.ID, "done")
	h.deliver(t)
	ended, err := h.GivenTasks(t.Context())
	require.NoError(t, err)
	assert.Zero(t, ended, "the line started nothing")
}
