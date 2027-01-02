package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

func TestSend_ALetterBetweenTheOwnersBotsGoesWithNoAllowAndWakesNobody(t *testing.T) {
	h := team(t)
	h.isolated = true
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)

	sent, err := h.act(t, start, message.KindMail, "noor", "read this", "")
	require.NoError(t, err)
	h.deliver(t)

	assert.Equal(t, message.StateSent, sent.State)
	assert.Empty(t, h.held(t))
	require.Len(t, h.inbox(t, "noor"), 1)
	assert.False(t, h.content(t, "noor", sent.ID))
}

func TestReachInTask_StillWaitsForTheOwnerBetweenTheirBots(t *testing.T) {
	h := team(t)
	h.isolated = true
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)

	held, err := h.ReachInTask(t.Context(), "mira", start.ID, "noor")

	require.NoError(t, err)
	assert.True(t, held)
}

func TestSend_ALetterOfWorkThatBeganOutsideIsStillHeld(t *testing.T) {
	h := team(t)
	h.isolated = true
	start, err := h.sendFiring(t, message.Draft{Body: "Sum it up", Automation: "A", Outside: "body"})
	require.NoError(t, err)
	h.deliver(t)

	sent, err := h.act(t, start, message.KindMail, "noor", "do this", "")
	require.NoError(t, err)

	assert.Equal(t, message.StateHeld, sent.State)
}

func TestSend_ALetterHeldBeforeStaysForTheOwnerAndARefusalStands(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	waiting, err := h.act(t, start, message.KindMail, "noor", "one", "")
	require.NoError(t, err)
	refused, err := h.act(t, start, message.KindMail, "noor", "two", "")
	require.NoError(t, err)
	require.NoError(t, h.Refuse(t.Context(), refused.ID))

	h.isolated = true
	h.deliver(t)

	require.Len(t, h.held(t), 1, "what waited is not sent by itself")
	assert.Equal(t, waiting.ID, h.held(t)[0].ID)
	assert.Empty(t, h.inbox(t, "noor"))
	after, err := h.act(t, start, message.KindMail, "noor", "three", "")
	require.NoError(t, err)
	assert.Equal(t, message.StateHeld, after.State, "the refusal stands")
}
