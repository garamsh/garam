package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

func TestSend_HoldsWhatNeedsAGrantUntilTheOwnerAnswers(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	once, err := h.act(t, start, message.KindMail, "noor", "may I", "")
	require.NoError(t, err)
	assert.Equal(t, message.StateHeld, once.State)
	refused, err := h.act(t, start, message.KindMail, "noor", "and this", "")
	require.NoError(t, err)
	h.deliver(t)
	assert.Empty(t, h.inbox(t, "noor"))
	require.Len(t, h.held(t), 2)

	require.NoError(t, h.Approve(t.Context(), once.ID, false))
	require.NoError(t, h.Refuse(t.Context(), refused.ID))
	h.deliver(t)

	inbox := h.inbox(t, "noor")
	require.Len(t, inbox, 1)
	assert.Equal(t, "may I", inbox[0].Body)
	assert.False(t, h.content(t, "noor", once.ID), "an approved mail wakes nobody")
	assert.Empty(t, h.held(t))
	assert.ErrorIs(t, h.Approve(t.Context(), once.ID, false), message.ErrUnknown)
	assert.ErrorIs(t, h.Refuse(t.Context(), refused.ID), message.ErrUnknown)

	again, err := h.act(t, start, message.KindMail, "noor", "again", "")
	require.NoError(t, err)
	assert.Equal(t, message.StateHeld, again.State, "approved once only")
	require.NoError(t, h.Approve(t.Context(), again.ID, true))
	after, err := h.act(t, start, message.KindMail, "noor", "now freely", "")
	require.NoError(t, err)
	assert.Equal(t, message.StateSent, after.State)
}

func TestSend_ABotNeverChatsWithOrWakesABot(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)

	_, err = h.act(t, start, message.KindChat, "noor", "wake up", "")

	require.ErrorIs(t, err, message.ErrDenied, "a grant does not allow it")
	assert.Empty(t, h.held(t), "nothing waits for the owner")
	h.deliver(t)
	assert.Empty(t, h.between(t, "mira", "noor"))
}
