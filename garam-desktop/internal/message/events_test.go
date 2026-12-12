package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

func (h *hub) events(t *testing.T, bot, thread string) []message.Event {
	t.Helper()
	all, err := h.Events(t.Context(), participant.OwnerID, bot, thread)
	require.NoError(t, err)
	return all
}

func TestEvents_ShowToolUsesOfTheTasksOfTheConversation(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	require.NoError(t, h.RecordToolUse(t.Context(), "mira", start.ID, "send_chat"))
	require.NoError(t, h.RecordToolUse(t.Context(), "mira", start.ID, "read_mail"))

	got := h.events(t, "mira", "")

	require.Len(t, got, 2)
	assert.Equal(t, message.EventToolUse, got[0].Kind)
	assert.Equal(t, "mira", got[0].Sender)
	assert.Equal(t, start.ID, got[0].Task)
	assert.Equal(t, "send_chat", got[0].Tool)
	assert.Equal(t, "read_mail", got[1].Tool)
	assert.Empty(t, h.events(t, "noor", ""), "another bot's conversation has none of them")
	assert.Empty(t, h.events(t, "mira", "other"), "another thread has none of them")
}

func TestEvents_ShowAnotherBotsAnswerIntoTheChain(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	h.grant(t, "noor", permission.ActionChatSend, "mira")
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	asked, err := h.act(t, start, message.KindChat, "noor", "do it", "")
	require.NoError(t, err)
	h.deliver(t)
	_, err = h.act(t, asked, message.KindChat, "mira", "done it", "")
	require.NoError(t, err)

	got := h.events(t, "mira", "")

	require.Len(t, got, 1)
	assert.Equal(t, message.EventAnswer, got[0].Kind)
	assert.Equal(t, "noor", got[0].Sender)
	assert.Equal(t, "done it", got[0].Body)
	assert.Equal(t, start.ID, got[0].Task)
}
