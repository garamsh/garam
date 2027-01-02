package message_test

import (
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// waitingInTwoChats is a hub whose mira made a wait in its first chat
// and one in a further chat, and that further chat.
func waitingInTwoChats(t *testing.T) (*hub, string) {
	t.Helper()
	h, further := inAnotherChat(t)
	h.isolated = true
	for _, chat := range []string{"mira", further.Chat} {
		m, err := h.Send(t.Context(), message.Draft{
			Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira",
			Chat: chat, Body: "wait for it", Own: true,
		})
		require.NoError(t, err)
		h.deliver(t)
		_, err = h.AddWait(t.Context(), "mira", m.ID, after(time.Hour))
		require.NoError(t, err)
		h.end(t, "mira", m.ID, v1alpha1.OutcomeDone)
		h.deliver(t)
	}
	return h, further.Chat
}

// TestDeliver_AWaitWakesTheChatThatMadeIt holds ADR-0505 decision 4: one
// wake is one chat's.
func TestDeliver_AWaitWakesTheChatThatMadeIt(t *testing.T) {
	h, further := waitingInTwoChats(t)
	h.later += 2 * time.Hour

	var woke []string
	for range 2 {
		turn, _ := h.woken(t)
		require.NotNil(t, turn.Woke)
		assert.Equal(t, 1, turn.Woke.Waits)
		woke = append(woke, turn.Chat)
		h.end(t, "mira", turn.ID, v1alpha1.OutcomeDone)
	}

	assert.Equal(t, []string{"mira", further}, woke)
}

func TestDeleteChat_DropsTheChatsWaitsAlone(t *testing.T) {
	h, further := waitingInTwoChats(t)

	_, err := h.DeleteChat(t.Context(), further)
	require.NoError(t, err)

	held, err := h.HeldWaits(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	h.later += 2 * time.Hour
	turn, _ := h.woken(t)
	assert.Equal(t, "mira", turn.Chat)
}

func TestDeliver_ASuggestionIsTheChatsOwn(t *testing.T) {
	h, further := inAnotherChat(t)
	h.suggestion = "run the tests"
	m, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira",
		Chat: further.Chat, Body: "one", Own: true,
	})
	require.NoError(t, err)
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira", m.ID, v1alpha1.OutcomeDone, "done"))
	replies := h.deliver(t)
	require.Len(t, replies, 1)

	assert.Equal(t, "run the tests", h.Suggested(further.Chat, replies[0].ID))
	assert.Empty(t, h.Suggested("mira", replies[0].ID))

	require.NoError(t, h.SetSuggestions(t.Context(), "mira", false))
	assert.Empty(t, h.Suggested(further.Chat, replies[0].ID), "the bot's switch is of every chat")
}

// A wait left over from a chat that is gone wakes nobody and holds no
// other event up.
func TestDeliver_AWaitOfNoChatHoldsNothingUp(t *testing.T) {
	h, further := waitingInTwoChats(t)
	db, err := store.Open(t.Context(), h.path)
	require.NoError(t, err)
	// It is older than the first chat's.
	_, err = db.ExecContext(t.Context(), "UPDATE wake_events SET chat = 'gone', id = -1 WHERE chat = ?", further)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	h.later += 2 * time.Hour

	for range 4 {
		_, err = h.Deliver(t.Context())
		require.NoError(t, err)
	}

	turn, ok, err := h.turnIn(t, "mira")
	require.NoError(t, err)
	require.True(t, ok, "the first chat's wait woke it")
	assert.Equal(t, "mira", turn.Chat)
}
