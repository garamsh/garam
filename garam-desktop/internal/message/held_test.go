package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

func TestSend_HoldsWhatNeedsAGrantUntilTheOwnerAnswers(t *testing.T) {
	h := team(t)
	once, err := h.post(t, message.KindChat, "mira", "noor", "may I", "")
	require.NoError(t, err)
	assert.Equal(t, message.StateHeld, once.State)
	refused, err := h.post(t, message.KindMail, "mira", "noor", "and this", "")
	require.NoError(t, err)
	h.deliver(t)
	assert.False(t, h.content(t, "noor", once.ID), "a held chat wakes nobody")
	assert.Empty(t, h.inbox(t, "noor"))
	require.Len(t, h.held(t), 2)

	require.NoError(t, h.Approve(t.Context(), once.ID, false))
	require.NoError(t, h.Refuse(t.Context(), refused.ID))
	h.deliver(t)

	assert.True(t, h.content(t, "noor", once.ID))
	assert.Empty(t, h.inbox(t, "noor"))
	assert.Empty(t, h.held(t))
	assert.ErrorIs(t, h.Approve(t.Context(), once.ID, false), message.ErrUnknown)
	assert.ErrorIs(t, h.Refuse(t.Context(), refused.ID), message.ErrUnknown)

	again, err := h.post(t, message.KindChat, "mira", "noor", "again", "")
	require.NoError(t, err)
	assert.Equal(t, message.StateHeld, again.State, "approved once only")
	require.NoError(t, h.Approve(t.Context(), again.ID, true))
	after, err := h.post(t, message.KindChat, "mira", "noor", "now freely", "")
	require.NoError(t, err)
	assert.Equal(t, message.StateSent, after.State)
}

func TestApprove_WakesNobodyPastTheChainsLimit(t *testing.T) {
	h := team(t)
	_, err := h.post(t, message.KindChat, participant.OwnerID, "mira", "start", "")
	require.NoError(t, err)
	held, err := h.post(t, message.KindChat, "mira", "noor", "wake", "")
	require.NoError(t, err)
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 8, Wakes: 1})

	assert.ErrorIs(t, h.Approve(t.Context(), held.ID, true), message.ErrDenied)
	assert.Len(t, h.held(t), 1)
}
