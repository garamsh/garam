package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Only what the owner gave in the chat of the app on this PC lets its
// task use the bot's screen (garam ADR 0366 decision C.3).
func TestDeliver_OnlyAChatGivenHereConfirmsTheScreen(t *testing.T) {
	chat := func(d message.Draft) message.Draft {
		d.Kind, d.Sender, d.Recipient, d.Body = message.KindChat, participant.OwnerID, "mira", "look it up"
		return d
	}
	for name, tc := range map[string]struct {
		draft message.Draft
		want  bool
	}{
		"given in the chat here":         {chat(message.Draft{Own: true, Here: true}), true},
		"from another device":            {chat(message.Draft{Own: true, Marks: message.MarkAway}), false},
		"an automation's firing":         {chat(message.Draft{Automation: "daily"}), false},
		"from a request from outside":    {chat(message.Draft{Automation: "daily", Outside: "body"}), false},
		"passed on by another screen":    {chat(message.Draft{Own: true}), false},
		"an organization's work":         {chat(message.Draft{ForOrganization: true}), false},
		"given here but held back":       {chat(message.Draft{Own: true, Here: true, Marks: message.MarkOutside}), false},
		"given here and marked as away":  {chat(message.Draft{Own: true, Here: true, Marks: message.MarkAway}), false},
		"nobody saying where it is from": {chat(message.Draft{}), false},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			m, err := h.Send(t.Context(), tc.draft)
			require.NoError(t, err)

			h.deliver(t)

			got, given := h.given(m.ID)
			require.True(t, given)
			assert.Equal(t, tc.want, got.ScreenConfirmed)
		})
	}
}

// Saying it again keeps where it was given, and a letter's wake, which
// another wrote, confirms nothing even when a task given here sent it.
func TestDeliver_WhatComesOfAChatGivenHere(t *testing.T) {
	h, start := working(t)
	h.end(t, "mira", start.ID, "done")
	asked, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "ask noor", Own: true, Here: true,
	})
	require.NoError(t, err)
	h.deliver(t)
	h.mail(t, asked, "do this")
	h.deliver(t)
	h.deliver(t)

	wakes := h.wakes(t, "noor")
	require.Len(t, wakes, 1)
	got, given := h.given(wakes[0].ID)
	require.True(t, given)
	assert.False(t, got.ScreenConfirmed, "a wake by it")

	require.NoError(t, h.api.FinishMessage("mira", asked.ID, "failed", "no"))
	h.deliver(t)
	again, err := h.Send(t.Context(), message.Draft{Sender: participant.OwnerID, Recipient: "mira", Again: asked.ID})
	require.NoError(t, err)
	h.deliver(t)
	got, given = h.given(again.ID)
	require.True(t, given)
	assert.True(t, got.ScreenConfirmed, "said again")
}

// A card's press starts a turn whose message does not say it was given
// here, though the turn that asked was.
func TestFollowing_OfAChatGivenHereDoesNotConfirmTheScreen(t *testing.T) {
	h := newHub(t)
	asked, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "look it up", Own: true, Here: true,
	})
	require.NoError(t, err)

	next, err := h.Following(asked, "yes", "c1", "", true)

	require.NoError(t, err)
	assert.False(t, next.Here)
}

// A task the bot begins at what its owner did is not one they wrote in
// the chat, so it does not confirm the screen.
func TestDeliver_AWakeByTheOwnersActDoesNotConfirmTheScreen(t *testing.T) {
	h := newHub(t)
	require.NoError(t, h.OwnerActed(t.Context(), "mira", "p1", "act1", false))

	h.deliver(t)
	h.deliver(t)

	wakes := h.wakes(t, "mira")
	require.Len(t, wakes, 1)
	got, given := h.given(wakes[0].ID)
	require.True(t, given)
	assert.False(t, got.ScreenConfirmed)
}
