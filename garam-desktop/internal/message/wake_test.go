package message_test

import (
	"crypto/rand"
	"testing"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// handOff is actor's handing of the item draft from the process from
// owns to the one to owns, from the task it has in hand.
func handOff(actor, task, from, to string) message.Wake {
	return message.Wake{
		ID: rand.Text(), Actor: actor, Task: task, From: from, To: to, Item: "draft",
		Text: "The item Draft is yours in Review.",
	}
}

func (h *hub) wake(t *testing.T, w message.Wake) message.Woken {
	t.Helper()
	woken, err := h.Wake(t.Context(), w)
	require.NoError(t, err)
	return woken
}

// kept is the entry id of the chat between a and b.
func (h *hub) kept(t *testing.T, a, b, id string) message.Entry {
	t.Helper()
	all, err := h.Conversation(t.Context(), a, b)
	require.NoError(t, err)
	for _, e := range all {
		if e.ID == id {
			return e
		}
	}
	require.Failf(t, "not in the conversation", "%s between %s and %s", id, a, b)
	return message.Entry{}
}

func TestWake_TheOwnersHandOffGivesTheBotOneTaskInANewChain(t *testing.T) {
	h := team(t)
	w := handOff(participant.OwnerID, "", participant.OwnerID, "mira")

	assert.Equal(t, message.WokenTask, h.wake(t, w))
	h.deliver(t)

	input, given := h.inputs.Load(w.ID)
	require.True(t, given)
	assert.Equal(t, "From: owner (the owner)\n\n"+w.Text, input)
	e := h.kept(t, participant.OwnerID, "mira", w.ID)
	assert.Equal(t, message.TaskGiven, e.Task)
	assert.Equal(t, "draft", e.Item)
	assert.Equal(t, w.ID, e.Chain, "the owner's hand-off starts a chain")
	assert.Zero(t, e.Depth, "and wakes at depth 1")
}

func TestWake_ABotHandsOnInTheChainOfItsTaskOneDeeper(t *testing.T) {
	h := team(t)
	start := handOff(participant.OwnerID, "", participant.OwnerID, "mira")
	h.wake(t, start)
	h.deliver(t)
	w := handOff("mira", start.ID, "mira", "noor")

	assert.Equal(t, message.WokenTask, h.wake(t, w))

	e := h.kept(t, "mira", "noor", w.ID)
	assert.Equal(t, start.ID, e.Chain)
	assert.Equal(t, 1, e.Depth)
	assert.Equal(t, message.TaskPending, e.Task)

	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 1, Wakes: 32})
	assert.Equal(t, message.WokenDenied, h.wake(t, handOff("mira", start.ID, "mira", "noor")),
		"a wake at depth 2")
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 8, Wakes: 2})
	assert.Equal(t, message.WokenDenied, h.wake(t, handOff("mira", start.ID, "mira", "noor")),
		"a third wake of the chain")
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 8, Wakes: 3})
	assert.Equal(t, message.WokenTask, h.wake(t, handOff("mira", start.ID, "mira", "noor")),
		"within both limits")
}

func TestWake_ABotHandsOnOnlyFromATaskOfItsOwn(t *testing.T) {
	h := team(t)
	mine, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	theirs, err := h.ask(t, "noor", "start")
	require.NoError(t, err)

	for name, task := range map[string]string{
		"no task named":      "",
		"another bot's task": theirs.ID,
		"no task of the hub": "unknown",
	} {
		_, err := h.Wake(t.Context(), handOff("mira", task, "mira", "noor"))
		assert.ErrorIs(t, err, message.ErrNoTask, name)
	}
	assert.Equal(t, message.WokenTask, h.wake(t, handOff("mira", mine.ID, "mira", "noor")))
}

func TestWake_AskedAgainAfterItsTaskEndedStaysInThatChain(t *testing.T) {
	h := team(t)
	start := handOff(participant.OwnerID, "", participant.OwnerID, "mira")
	h.wake(t, start)
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira", start.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	_, err := h.act(t, message.Message{ID: start.ID, Recipient: "mira"}, message.KindChat, "noor", "hi", "")
	require.ErrorIs(t, err, message.ErrNoTask, "the task is no longer in hand")

	w := handOff("mira", start.ID, "mira", "noor")
	assert.Equal(t, message.WokenTask, h.wake(t, w))

	e := h.kept(t, "mira", "noor", w.ID)
	assert.Equal(t, start.ID, e.Chain)
	assert.Equal(t, 1, e.Depth)
}

func TestWake_ToAGroupWakesItsLead(t *testing.T) {
	h := team(t)
	crew, err := h.participants.CreateGroup(t.Context(),
		participant.NewGroup{Name: "Crew", Lead: "noor", Members: []string{"mira"}})
	require.NoError(t, err)
	w := handOff(participant.OwnerID, "", participant.OwnerID, crew.ID)

	assert.Equal(t, message.WokenTask, h.wake(t, w))
	h.deliver(t)

	e := h.kept(t, participant.OwnerID, "noor", w.ID)
	assert.Equal(t, crew.ID, e.Group)
	assert.Equal(t, message.TaskGiven, e.Task)
}

func TestWake_ToAGroupThePersonLeadsNotifiesThem(t *testing.T) {
	h := team(t)
	desk, err := h.participants.CreateGroup(t.Context(),
		participant.NewGroup{Name: "Desk", Lead: participant.OwnerID, Members: []string{"mira"}})
	require.NoError(t, err)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	w := handOff("mira", start.ID, "mira", desk.ID)

	assert.Equal(t, message.WokenNotified, h.wake(t, w))

	var told []message.Message
	require.NoError(t, h.Notify(t.Context(), func(m message.Message) error {
		told = append(told, m)
		return nil
	}))
	require.Len(t, told, 1)
	assert.Equal(t, w.ID, told[0].ID)
	assert.Equal(t, desk.ID, told[0].Group)
	assert.Equal(t, participant.OwnerID, told[0].Recipient)
}

func TestWake_BotToBotWithTheSwitchOffIsDenied(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	h.limits(t, permission.Settings{BotToBot: false, MailsPerHour: 30, WakeDepth: 8, Wakes: 32})

	assert.Equal(t, message.WokenDenied, h.wake(t, handOff("mira", start.ID, "mira", "noor")))
	assert.Equal(t, message.WokenNotified, h.wake(t, handOff("mira", start.ID, "mira", participant.OwnerID)),
		"a bot hands on to the owner with the switch off")
	assert.Empty(t, h.held(t))
}

func TestWake_HoldsAHandOffFromAProcessTheBotDoesNotOwn(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	once := handOff("mira", start.ID, participant.OwnerID, "noor")

	assert.Equal(t, message.WokenHeld, h.wake(t, once), "a chat grant is no wake grant")
	h.deliver(t)
	require.Len(t, h.held(t), 1)
	assert.Equal(t, "draft", h.held(t)[0].Item)
	assert.False(t, h.content(t, "noor", once.ID), "a held wake wakes nobody")

	require.NoError(t, h.Approve(t.Context(), once.ID, false))
	h.deliver(t)
	assert.True(t, h.content(t, "noor", once.ID))
	assert.Equal(t, message.WokenTask, h.wake(t, once), "asked again it answers as it now stands")

	again := handOff("mira", start.ID, participant.OwnerID, "noor")
	assert.Equal(t, message.WokenHeld, h.wake(t, again), "approved once only")
	require.NoError(t, h.Approve(t.Context(), again.ID, true))
	assert.Equal(t, message.WokenTask, h.wake(t, handOff("mira", start.ID, participant.OwnerID, "noor")),
		"approved for good grants the wake")
}

func TestWake_RefusingAHeldHandOffWakesNobody(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	w := handOff("mira", start.ID, participant.OwnerID, "noor")
	require.Equal(t, message.WokenHeld, h.wake(t, w))

	require.NoError(t, h.Refuse(t.Context(), w.ID))
	h.deliver(t)

	assert.False(t, h.content(t, "noor", w.ID))
	assert.Empty(t, h.held(t))
	assert.Equal(t, message.WokenDenied, h.wake(t, w))
}

func TestWake_TellsTheOwnerOfAHandOffOnceAcrossStarts(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	w := handOff("mira", start.ID, "mira", participant.OwnerID)
	require.Equal(t, message.WokenNotified, h.wake(t, w))
	e := h.kept(t, participant.OwnerID, "mira", w.ID)
	assert.Equal(t, w.Text, e.Body, "it shows in the conversation")

	h.close()
	h.start(t)
	first := h.notified(t)
	h.close()
	h.start(t)

	assert.Equal(t, []string{w.Text}, first)
	assert.Empty(t, h.notified(t))
}

func TestWake_TheSameIDAnswersTheFirstOutcomeAndWakesNobodyTwice(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	woken := handOff("mira", start.ID, "mira", "noor")
	held := handOff("mira", start.ID, participant.OwnerID, "noor")
	told := handOff("mira", start.ID, "mira", participant.OwnerID)
	h.limits(t, permission.Settings{BotToBot: false, MailsPerHour: 30, WakeDepth: 8, Wakes: 32})
	denied := handOff("mira", start.ID, "mira", "noor")
	require.Equal(t, message.WokenDenied, h.wake(t, denied))
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 8, Wakes: 32})
	for _, w := range []message.Wake{woken, held, told} {
		h.wake(t, w)
	}

	assert.Equal(t, message.WokenDenied, h.wake(t, denied), "denied when first asked")
	assert.Equal(t, message.WokenTask, h.wake(t, woken))
	assert.Equal(t, message.WokenHeld, h.wake(t, held))
	assert.Equal(t, message.WokenNotified, h.wake(t, told))

	assert.Len(t, h.held(t), 1)
	assert.Equal(t, []string{told.Text}, h.notified(t))
	var noor []string
	for _, e := range h.chatOf(t, "mira", "noor") {
		noor = append(noor, e.ID)
	}
	assert.Equal(t, []string{woken.ID}, noor, "one task, and nothing denied or held in the chat")
}

func TestWake_ThePersonHandingToThemselfIsToldNothing(t *testing.T) {
	h := team(t)
	w := handOff(participant.OwnerID, "", participant.OwnerID, participant.OwnerID)

	assert.Equal(t, message.WokenNobody, h.wake(t, w))

	assert.Empty(t, h.notified(t))
	assert.Empty(t, h.held(t))
}

func TestWake_ABotCreatingForItselfOrAGroupItLeadsWakesNobody(t *testing.T) {
	h := team(t)
	crew, err := h.participants.CreateGroup(t.Context(),
		participant.NewGroup{Name: "Crew", Lead: "mira", Members: []string{"mira"}})
	require.NoError(t, err)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	own := handOff("mira", start.ID, "", "mira")
	led := handOff("mira", start.ID, "", crew.ID)

	assert.Equal(t, message.WokenNobody, h.wake(t, own))
	assert.Equal(t, message.WokenNobody, h.wake(t, led))
	h.deliver(t)

	assert.Empty(t, h.held(t), "the owner approves no bot's wake of itself")
	assert.Empty(t, h.chatOf(t, "mira", "mira"))
	other := handOff("mira", start.ID, "", "noor")
	assert.Equal(t, message.WokenHeld, h.wake(t, other),
		"the control: the same creation in another's process is held")
}

func TestOutcome_FollowsTheOwnersAnswerToAHeldWake(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	approved := handOff("mira", start.ID, participant.OwnerID, "noor")
	refused := handOff("mira", start.ID, participant.OwnerID, "noor")
	for _, w := range []message.Wake{approved, refused} {
		require.Equal(t, message.WokenHeld, h.wake(t, w))
		held, err := h.Outcome(t.Context(), w.ID)
		require.NoError(t, err)
		require.Equal(t, message.WokenHeld, held)
	}

	require.NoError(t, h.Approve(t.Context(), approved.ID, false))
	require.NoError(t, h.Refuse(t.Context(), refused.ID))

	for w, want := range map[string]message.Woken{approved.ID: message.WokenTask, refused.ID: message.WokenDenied} {
		got, err := h.Outcome(t.Context(), w)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	_, err = h.Outcome(t.Context(), "never")
	assert.ErrorIs(t, err, message.ErrUnknown)
}

func TestRefuseHandOffs_RefusesOnlyTheHeldWakesAboutTheItems(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	gone := handOff("mira", start.ID, participant.OwnerID, "noor")
	kept := handOff("mira", start.ID, participant.OwnerID, "noor")
	kept.Item = "staying"
	for _, w := range []message.Wake{gone, kept} {
		require.Equal(t, message.WokenHeld, h.wake(t, w))
	}

	require.NoError(t, h.RefuseHandOffs(t.Context(), []string{gone.Item, "other"}))

	held := h.held(t)
	require.Len(t, held, 1)
	assert.Equal(t, kept.ID, held[0].ID, "a wake about another item stays held")
	assert.Equal(t, message.WokenDenied, h.wake(t, gone))
	assert.ErrorIs(t, h.Approve(t.Context(), gone.ID, false), message.ErrUnknown)
}

// chatOf is the chat between a and b.
func (h *hub) chatOf(t *testing.T, a, b string) []message.Entry {
	t.Helper()
	all, err := h.Conversation(t.Context(), a, b)
	require.NoError(t, err)
	return all
}
