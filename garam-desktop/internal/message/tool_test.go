package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

func TestUseTool_AsksTheOwnerOnce(t *testing.T) {
	h := team(t)
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "web.fetch"), message.ErrNeedsGrant)
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "web.fetch"), message.ErrNeedsGrant)
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "shell"), message.ErrNeedsGrant)
	requests, err := h.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 2)

	require.NoError(t, h.Grant(t.Context(), requests[0].ID))
	require.NoError(t, h.Decline(t.Context(), requests[1].ID))

	assert.NoError(t, h.UseTool(t.Context(), "mira", "web.fetch"))
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "shell"), message.ErrNeedsGrant)
	assert.ErrorIs(t, h.Grant(t.Context(), requests[1].ID), message.ErrUnknown)
}
