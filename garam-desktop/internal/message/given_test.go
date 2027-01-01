package message_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// aTask is work given on one task.
var aTask = message.GivenWork{
	Thing: "grn:acme/iam/task/t1", On: message.GivenTask, Changes: 2, Comments: 1, Conversation: "c1",
}

// startGiven begins work for mira as the turn id.
func (h *hub) startGiven(t *testing.T, id string, work message.GivenWork) {
	t.Helper()
	require.NoError(t, h.StartGiven(t.Context(), "mira", id, work, false))
}

// gaveTurn is what the turn id was given.
func (h *hub) gaveTurn(t *testing.T, id string) message.Given {
	t.Helper()
	given, ok := h.given(id)
	require.True(t, ok, "the turn was given")
	return given
}

func TestStartGiven_BeginsATurnThatCountsWhatCameAndIsInNoChat(t *testing.T) {
	r := &told{}
	h := hubOfRuns(t, r)
	h.startGiven(t, "g1", aTask)

	h.deliver(t)

	given := h.gaveTurn(t, "g1")
	assert.Contains(t, given.Content, "From garam, not the owner")
	assert.Contains(t, given.Content, "2 changes and 1 comment on the task grn:acme/iam/task/t1")
	assert.True(t, r.begun["g1"].Given)
	assert.False(t, r.begun["g1"].ByPerson)
	assert.Empty(t, h.said(t), "the owner's chat holds none of it")

	work, err := h.GivenWork(t.Context(), "mira", "g1")
	require.NoError(t, err)
	assert.True(t, work)
	woken, err := h.Woken(t.Context(), "mira", "g1")
	require.NoError(t, err)
	assert.False(t, woken)
	turn, err := h.Turn(t.Context(), "g1")
	require.NoError(t, err)
	assert.False(t, turn.Wake, "a letter it answers starts no chain of wakes")
}

func TestGivenWork_IsFalseOfTheOwnersTurn(t *testing.T) {
	h := newHub(t)
	m := h.send(t, "hello")
	h.deliver(t)

	work, err := h.GivenWork(t.Context(), "mira", m.ID)
	require.NoError(t, err)
	assert.False(t, work)
	work, err = h.GivenWork(t.Context(), "mira", "unknown")
	require.NoError(t, err)
	assert.False(t, work)
}

// TestStartGiven_GoesOnInTheConversationOfItsThing holds that work on one
// thing is one conversation, which is none of another's nor the owner's.
func TestStartGiven_GoesOnInTheConversationOfItsThing(t *testing.T) {
	h := newHub(t)
	turn := func(id, conversation string) string {
		work := aTask
		work.Conversation = conversation
		h.startGiven(t, id, work)
		h.deliver(t)
		require.NoError(t, h.api.FinishMessage("mira", id, v1alpha1.OutcomeDone, "ok"))
		h.deliver(t)
		return h.gaveTurn(t, id).Conversation
	}
	chat := h.turn(t, "mira", "hello", "hi").Conversation

	first, second, other := turn("g1", "c1"), turn("g2", "c1"), turn("g3", "c2")
	none, noneToo := turn("g4", ""), turn("g5", "")

	assert.Equal(t, first, second)
	assert.NotEqual(t, first, other)
	assert.NotEqual(t, none, noneToo, "work with no conversation of its own shares none")
	assert.NotContains(t, []string{first, other, none}, chat)
	assert.NotContains(t, first, "c1", "garam's name for it goes to no engine")
	assert.Equal(t, chat, h.turn(t, "mira", "still there?", "yes").Conversation)
}

// TestStartGiven_AnAnsweredCallOfTheOwnersChatIsATurnOfIt holds that the
// bot goes on in the chat that asked for the call.
func TestStartGiven_AnAnsweredCallOfTheOwnersChatIsATurnOfIt(t *testing.T) {
	h := newHub(t)
	chat := h.turn(t, "mira", "pay it", "I asked").Conversation
	h.startGiven(t, "g1", message.GivenWork{Calls: []string{"c-1"}, Owners: true})

	given := h.answer(t, message.Message{ID: "g1", Recipient: "mira"}, "Paid.")

	assert.Equal(t, chat, given.Conversation)
	assert.Contains(t, given.Content, "1 call that you asked a person for was answered: c-1. Read how each ended with read_connection_call")
	assert.NotContains(t, given.Content, "pay it", "the engine holds the chat itself")
	said := h.said(t)
	assert.Equal(t, [3]string{"mira", "Paid.", ""}, said[len(said)-1])
	work, err := h.GivenWork(t.Context(), "mira", "g1")
	require.NoError(t, err)
	assert.False(t, work, "its turn has ended")
}

func TestMayBeginGiven_WaitsForWhatTheBotHasInHand(t *testing.T) {
	h := newHub(t)
	may := func(late bool) bool {
		ok, err := h.MayBeginGiven(t.Context(), "mira", late)
		require.NoError(t, err)
		return ok
	}
	require.True(t, may(false))

	m := h.send(t, "hello")
	assert.False(t, may(false), "the owner's words go first")
	assert.True(t, may(true), "but not before work that is late")
	h.deliver(t)
	assert.False(t, may(true), "one turn at a time")
	require.NoError(t, h.api.FinishMessage("mira", m.ID, v1alpha1.OutcomeDone, "hi"))
	h.deliver(t)
	assert.True(t, may(false))

	h.startGiven(t, "g1", aTask)
	assert.False(t, may(true), "one given work at a time")
}

func TestMayBeginGiven_NothingBeginsWhileTheBotsAreStopped(t *testing.T) {
	h := newHub(t)
	h.flip(t, true)

	may, err := h.MayBeginGiven(t.Context(), "mira", false)
	require.NoError(t, err)
	assert.False(t, may)
	require.ErrorIs(t, h.StartGiven(t.Context(), "mira", "g1", aTask, false), message.ErrStopped)

	h.flip(t, false)
	may, err = h.MayBeginGiven(t.Context(), "mira", false)
	require.NoError(t, err)
	assert.True(t, may)
}

func TestMayBeginGiven_WaitsForAKeyOfTheEngine(t *testing.T) {
	h := newHub(t)
	h.onKey, h.givenKey = false, true

	may, err := h.MayBeginGiven(t.Context(), "mira", false)

	require.NoError(t, err)
	assert.False(t, may)
}

// TestDeliver_TheOwnersWordsGoBeforeGivenWorkThatIsNotLate holds both
// orders of ADR-0481 decision 15.
func TestDeliver_TheOwnersWordsGoBeforeGivenWorkThatIsNotLate(t *testing.T) {
	for name, late := range map[string]bool{"in time": false, "late": true} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			first := h.send(t, "one")
			h.deliver(t)
			next := h.send(t, "two")
			work := aTask
			work.Late = late
			h.startGiven(t, "g1", work)

			require.NoError(t, h.api.FinishMessage("mira", first.ID, v1alpha1.OutcomeDone, "hi"))
			h.deliver(t)
			h.deliver(t)

			_, began := h.given("g1")
			assert.Equal(t, late, began)
			_, chats := h.given(next.ID)
			assert.Equal(t, !late, chats)
		})
	}
}

// TestDeliver_WhatBeganByItselfWaitsForWorkAboutToStart holds that given
// work is not kept from a bot that always has something of its own, nor
// late work from one whose owner writes on.
func TestDeliver_WhatBeganByItselfWaitsForWorkAboutToStart(t *testing.T) {
	for name, c := range map[string]struct{ byItself, late, waits bool }{
		"what began by itself":       {byItself: true, waits: true},
		"the owner's words":          {},
		"the owner's words, if late": {late: true, waits: true},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			h.workWaits, h.workLate = true, c.late
			m, err := h.Send(t.Context(), message.Draft{
				Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "go", Own: true, ByItself: c.byItself,
			})
			require.NoError(t, err)

			h.deliver(t)
			_, began := h.given(m.ID)
			assert.Equal(t, !c.waits, began)

			h.workWaits = false
			h.deliver(t)
			_, began = h.given(m.ID)
			assert.True(t, began, "nothing waits any more")
		})
	}
}

// TestDeliver_GivenWorkIsStoppedAfterAnHour holds the longest one turn of
// it goes on, which the owner's turn has not.
func TestDeliver_GivenWorkIsStoppedAfterAnHour(t *testing.T) {
	h := newHub(t)
	h.startGiven(t, "g1", aTask)
	h.deliver(t)
	require.NoError(t, h.api.StartMessageTask("mira", "report", "g1"))
	h.deliver(t)
	require.Zero(t, h.stops)

	h.later = 2 * time.Hour
	h.deliver(t)
	h.deliver(t)
	assert.Equal(t, 1, h.stops)
}

// TestDeliver_GivenWorkThePCCutOffIsNotDoneAgainByItself holds that the
// turn ends where the daemon says it started the task over.
func TestDeliver_GivenWorkThePCCutOffIsNotDoneAgainByItself(t *testing.T) {
	h := newHub(t)
	h.startGiven(t, "g1", aTask)
	h.deliver(t)
	h.restarted = true

	h.deliver(t)
	h.deliver(t)
	assert.Equal(t, 1, h.stops)

	h = newHub(t)
	h.send(t, "hello")
	h.deliver(t)
	h.restarted = true
	h.deliver(t)
	assert.Zero(t, h.stops, "the owner's turn is done again")
}

// TestSend_AgainBeginsNoGivenWork holds that what follows a turn of given
// work at the owner's press is the owner's own run.
func TestSend_AgainBeginsNoGivenWork(t *testing.T) {
	r := &told{}
	h := hubOfRuns(t, r)
	h.startGiven(t, "g1", message.GivenWork{Calls: []string{"c-1"}, Owners: true})
	h.end(t, "mira", "g1", v1alpha1.OutcomeFailed)

	again, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Again: "g1",
	})
	require.NoError(t, err)
	h.deliver(t)

	assert.Equal(t, message.RunStart{}, r.begun[again.ID], "a press, of the owner")
	assert.True(t, again.Own)
	assert.False(t, again.Wake)
}

func TestFollowing_OfGivenWorkIsTheOwners(t *testing.T) {
	h := newHub(t)
	h.startGiven(t, "g1", message.GivenWork{Calls: []string{"c-1"}, Owners: true})
	turn, err := h.Turn(t.Context(), "g1")
	require.NoError(t, err)

	next, err := h.Following(turn, "Monday", "card", "note", true)

	require.NoError(t, err)
	assert.True(t, next.Own)
	assert.False(t, next.Wake)
	assert.True(t, next.Pressed)
}
