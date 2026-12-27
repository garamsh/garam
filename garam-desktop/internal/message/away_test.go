package message_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// away sends mira words from another of the owner's devices.
func (h *hub) away(t *testing.T, body string) message.Message {
	t.Helper()
	m, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Own: true, Recipient: "mira", Body: body, Marks: message.MarkAway,
	})
	require.NoError(t, err)
	return m
}

// given is what the daemon was given as the task id, and whether it was.
func (h *hub) given(id string) (message.Given, bool) {
	given, ok := h.turns.Load(id)
	if !ok {
		return message.Given{}, false
	}
	return given.(message.Given), true
}

// A bot is asked about once more as its task is to be given, which may be
// long after the message was sent.
func TestDeliver_ABotKeptHereIsGivenNoTaskThatBeganAway(t *testing.T) {
	h := newHub(t)
	first, second, third := h.send(t, "one"), h.away(t, "two"), h.send(t, "three")
	h.deliver(t)
	h.keptHere, h.keptUnknown = "mira", errors.New("not known now")
	require.NoError(t, h.api.FinishMessage("mira", first.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	_, err := h.Deliver(t.Context())
	require.Error(t, err)
	assert.Equal(t, [2]string{"pending", ""}, h.whyOf(t, second.ID), "it waits where that is not known")

	h.keptUnknown = nil
	h.deliver(t)
	h.deliver(t)

	assert.Equal(t, [2]string{"failed", message.ReasonNotBegun}, h.whyOf(t, second.ID))
	_, given := h.given(second.ID)
	assert.False(t, given)
	got, given := h.given(third.ID)
	assert.True(t, given, "what began here is given")
	assert.False(t, got.SandboxOnly)
}

func TestDeliver_ABotKeptHereIsNotGivenAgainWhatBeganAway(t *testing.T) {
	h := team(t)
	h.turn(t, "mira", "said here", "answered here")
	h.answer(t, h.away(t, "said on the phone"), "answered to the phone")

	alone := h.turn(t, "mira", "and isolated", "yes")
	h.keptHere = "mira"
	kept := h.turn(t, "mira", "and not", "yes")

	assert.Contains(t, alone.Earlier, "said on the phone", "as long as the bot is isolated")
	assert.Contains(t, alone.Earlier, "answered to the phone")
	assert.Contains(t, kept.Earlier, "said here")
	assert.NotContains(t, kept.Earlier, "said on the phone")
	assert.NotContains(t, kept.Earlier, "answered to the phone")
}

// However much was said away since, what was said here is still given.
func TestDeliver_ABotKeptHereIsGivenWhatWasSaidHereBeforeMuchSaidAway(t *testing.T) {
	h := newHub(t)
	h.turn(t, "mira", "said here first", "answered here")
	for range 45 {
		h.answer(t, h.away(t, "said on the phone"), "answered to the phone")
	}
	h.keptHere = "mira"

	kept := h.turn(t, "mira", "and here", "yes")

	assert.Contains(t, kept.Earlier, "said here first")
	assert.NotContains(t, kept.Earlier, "phone")
}

func TestDeliver_ABotKeptHereIsNotQuotedWhatBeganAway(t *testing.T) {
	h := newHub(t)
	said := h.away(t, "said on the phone")
	h.answer(t, said, "yes")
	reply := func(body string) message.Given {
		m, err := h.post(t, message.KindChat, participant.OwnerID, "mira", body, said.ID)
		require.NoError(t, err)
		return h.answer(t, m, "yes")
	}
	assert.Contains(t, reply("as long as isolated").Content, "said on the phone")

	h.keptHere = "mira"

	assert.NotContains(t, reply("and not").Content, "said on the phone")
}

// What a turn that began away sends begins away too, by a letter's wake,
// a result and the owner's saying it again.
func TestDeliver_WhatBeganAwayIsForASandboxAloneAsIsAllThatComesOfIt(t *testing.T) {
	h, start := working(t)
	h.end(t, "mira", start.ID, v1alpha1.OutcomeDone)
	asked := h.away(t, "ask noor")
	h.deliver(t)
	got, given := h.given(asked.ID)
	require.True(t, given)
	assert.True(t, got.SandboxOnly)

	letter := h.mail(t, asked, "do this")
	h.deliver(t)
	h.deliver(t)

	assert.Equal(t, message.MarkAway, h.marksOf(t, letter.ID))
	wakes := h.wakes(t, "noor")
	require.Len(t, wakes, 1)
	assert.Equal(t, message.MarkAway, h.marksOf(t, wakes[0].ID))
	got, given = h.given(wakes[0].ID)
	require.True(t, given)
	assert.True(t, got.SandboxOnly, "a wake by it")

	require.NoError(t, h.api.FinishMessage("mira", asked.ID, v1alpha1.OutcomeFailed, "no"))
	replies := h.deliver(t)
	require.Len(t, replies, 1)
	assert.Equal(t, message.MarkAway, h.marksOf(t, replies[0].ID))
	again, err := h.Send(t.Context(), message.Draft{Sender: participant.OwnerID, Recipient: "mira", Again: asked.ID})
	require.NoError(t, err)
	h.deliver(t)
	got, given = h.given(again.ID)
	require.True(t, given)
	assert.True(t, got.SandboxOnly, "said again")
}

func TestDeliver_ADaemonThatCannotKeepATaskToASandboxIsGivenNoneThatBeganAway(t *testing.T) {
	h := newHub(t)
	h.boundless = true
	first, second := h.away(t, "one"), h.send(t, "two")

	h.deliver(t)
	h.deliver(t)

	assert.Equal(t, [2]string{"failed", message.ReasonNotBegun}, h.whyOf(t, first.ID))
	assert.True(t, h.waiting(t, second.ID), "what began here is given")
}
