package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// marksOf is the marks the hub kept for the message id.
func (h *hub) marksOf(t *testing.T, id string) message.Marks {
	t.Helper()
	m, err := h.Turn(t.Context(), id)
	require.NoError(t, err)
	return m.Marks
}

func TestSend_MarksWhatARequestFromOutsideStarted(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionMailSend, "noor")
	owners := h.send(t, "hello")

	fired, err := h.sendFiring(t, message.Draft{Body: "Sum it up", Automation: "A", Outside: "body"})

	require.NoError(t, err)
	assert.Equal(t, message.MarkOutside, h.marksOf(t, fired.ID))
	assert.Zero(t, h.marksOf(t, owners.ID))
}

func TestSend_ABotPassesOnTheMarksOfItsTask(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionMailSend, "noor")
	// A second reason, as a later one would be, passes on with the first.
	const later message.Marks = 1 << 1
	asked, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "Sum it up",
		Automation: "A", Outside: "body", Marks: later,
	})
	require.NoError(t, err)

	sent, err := h.act(t, asked, message.KindMail, "noor", "do this", "")

	require.NoError(t, err)
	assert.Equal(t, message.MarkOutside|later, h.marksOf(t, sent.ID))
}

func TestDeliver_MarksTheResultOfAMarkedTask(t *testing.T) {
	h := team(t)
	fired, err := h.sendFiring(t, message.Draft{Body: "Sum it up", Automation: "A", Outside: "body"})
	require.NoError(t, err)
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira", fired.ID, v1alpha1.OutcomeDone, "done"))

	replies := h.deliver(t)

	require.Len(t, replies, 1)
	assert.Equal(t, message.MarkOutside, h.marksOf(t, replies[0].ID))
}

func TestReceive_MarksWhatTheMessageServerCarried(t *testing.T) {
	h := newHub(t)
	require.NoError(t, h.participants.EnsureCorrespondent(t.Context(), "acme", "Acme"))

	m, err := h.Receive(t.Context(), "mira", "acme", "hello", string(message.StandingInOrg))

	require.NoError(t, err)
	assert.Equal(t, message.MarkOutside, h.marksOf(t, m.ID))
}

func TestFollowing_HoldsWhatTheAskingTurnWasHeldFor(t *testing.T) {
	h := newHub(t)
	asked := h.send(t, "hello")
	asked.Marks = message.MarkOutside

	next, err := h.Following(asked, "yes", "c1", "")

	require.NoError(t, err)
	assert.Equal(t, message.MarkOutside, next.Marks)
}

func TestSend_AgainKeepsTheMarks(t *testing.T) {
	h := newHub(t)
	first, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "report",
		Marks: message.MarkOutside,
	})
	require.NoError(t, err)

	again, err := h.Send(t.Context(), message.Draft{Sender: participant.OwnerID, Recipient: "mira", Again: first.ID})

	require.NoError(t, err)
	assert.Equal(t, message.MarkOutside, h.marksOf(t, again.ID))
}
