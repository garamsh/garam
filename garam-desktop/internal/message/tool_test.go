package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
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

func TestDeclineAll_ClosesEveryRequestForTheResourceAlone(t *testing.T) {
	h := team(t)
	require.ErrorIs(t, h.UseTool(t.Context(), "mira", "github"), message.ErrNeedsGrant)
	require.ErrorIs(t, h.UseTool(t.Context(), "noor", "github"), message.ErrNeedsGrant)
	require.ErrorIs(t, h.UseTool(t.Context(), "mira", "linear"), message.ErrNeedsGrant)
	requests, err := h.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 3)

	require.NoError(t, h.DeclineAll(t.Context(), permission.ActionToolCall, "github"))

	open, err := h.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, open, 1)
	assert.Equal(t, "linear", open[0].Resource)
	assert.ErrorIs(t, h.Grant(t.Context(), requests[0].ID), message.ErrUnknown)
	require.NoError(t, h.Grant(t.Context(), open[0].ID))
}

func TestUseSecret_AsksTheOwnerForTheSecretAlone(t *testing.T) {
	h := team(t)
	require.ErrorIs(t, h.UseSecret(t.Context(), "mira", "api-key"), message.ErrNeedsGrant)
	requests, err := h.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 1)
	assert.Equal(t, permission.ActionSecretUse, requests[0].Action)
	assert.Equal(t, "api-key", requests[0].Resource)

	require.NoError(t, h.Grant(t.Context(), requests[0].ID))

	assert.NoError(t, h.UseSecret(t.Context(), "mira", "api-key"))
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "api-key"), message.ErrNeedsGrant,
		"a secret's grant gives no connector of the same identifier")
}
