package ask_test

import (
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// turnIn gives mira a task the owner wrote in chat, or in a new one
// where chat is empty.
func (h *hub) turnIn(t *testing.T, chat, body string) message.Message {
	t.Helper()
	m, err := h.messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: body, Own: true,
		Chat: chat, NewChat: chat == "",
	})
	require.NoError(t, err)
	// A further chat that does not run apart joins the bot's lane on one
	// pass and is given on the next.
	h.deliver(t)
	h.deliver(t)
	return m
}

// TestAsk_AnOpenCardIsNotedInItsOwnChatAlone holds ADR-0505 decision 4.
func TestAsk_AnOpenCardIsNotedInItsOwnChatAlone(t *testing.T) {
	h := newHub(t)
	first := h.turn(t, "one", true)
	h.end(t, first)
	further := h.turnIn(t, "", "another")
	require.NoError(t, h.Ask(t.Context(), "mira", further.ID, choose("Which?", "a")))
	h.end(t, further)

	beside := h.turn(t, "two", true)
	assert.NotContains(t, h.input(beside.ID), message.OpenCardNote)
	h.end(t, beside)

	within := h.turnIn(t, further.Chat, "three")
	assert.Contains(t, h.input(within.ID), message.OpenCardNote)
}

func TestUntold_TellsOfACallInItsOwnChatAlone(t *testing.T) {
	h, turn, _ := asking(t)
	h.end(t, turn)
	require.NoError(t, h.Stopped(t.Context(), h.onlyTask(t)))

	further := h.turnIn(t, "", "How did it go?")
	assert.NotContains(t, h.input(further.ID), "denied as not answered")
	h.end(t, further)
	again := h.turnIn(t, further.Chat, "And?")
	assert.NotContains(t, h.input(again.ID), "denied as not answered")
	h.end(t, again)

	assert.Contains(t, h.input(h.turn(t, "How did it go?", true).ID), "denied as not answered")
}

func TestAnswer_TellsNothingOfAnotherChatsCalls(t *testing.T) {
	h, turn, _ := asking(t)
	h.end(t, turn)
	require.NoError(t, h.Stopped(t.Context(), h.onlyTask(t)))
	further := h.turnIn(t, "", "another")
	require.NoError(t, h.Ask(t.Context(), "mira", further.ID, choose("Which?", "a")))
	asked := h.only(t)
	h.end(t, further)

	require.NoError(t, h.press(t, asked, "0"))
	h.deliver(t)

	answer, ok := h.next(t)
	require.True(t, ok)
	assert.Equal(t, further.Chat, answer.Chat)
	assert.NotContains(t, h.input(answer.ID), "denied as not answered")
}

func TestUntold_GoesByTheChatOfTheReply(t *testing.T) {
	h, turn, _ := asking(t)
	h.end(t, turn)
	require.NoError(t, h.Stopped(t.Context(), h.onlyTask(t)))
	further := h.turnIn(t, "", "another")
	h.end(t, further)
	said, err := h.messages.Conversation(t.Context(), participant.OwnerID, further.Chat)
	require.NoError(t, err)
	last := said[len(said)-1]
	require.Equal(t, "mira", last.Sender)

	m, err := h.messages.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "And?", Own: true, RepliedTo: last.ID,
	})
	require.NoError(t, err)
	h.deliver(t)

	kept, err := h.messages.Turn(t.Context(), m.ID)
	require.NoError(t, err)
	assert.Equal(t, further.Chat, kept.Chat)
	assert.NotContains(t, h.input(m.ID), "denied as not answered")
}
