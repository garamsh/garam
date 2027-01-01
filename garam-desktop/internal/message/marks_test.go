package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/store"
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

	next, err := h.Following(asked, "yes", "c1", "", true)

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

// A turn that read a marked letter is marked (bottool holds that), and
// these hold what it sends from then on, the owner's own turn too.
func TestMarkTurn_MarksAllTheTurnSendsFromThenOn(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionMailSend, "noor")
	asked := h.send(t, "read your mail")
	h.deliver(t)
	before, err := h.act(t, asked, message.KindMail, "noor", "one", "")
	require.NoError(t, err)

	require.NoError(t, h.MarkTurn(t.Context(), "mira", asked.ID, message.MarkOutside))
	after, err := h.act(t, asked, message.KindMail, "noor", "two", "")
	require.NoError(t, err)

	assert.Zero(t, h.marksOf(t, before.ID))
	assert.Equal(t, message.MarkOutside, h.marksOf(t, after.ID))
	assert.Equal(t, message.MarkOutside, h.marksOf(t, asked.ID), "what follows from the turn is held as it was")
	marked, err := h.TurnMarked(t.Context(), "mira", asked.ID)
	require.NoError(t, err)
	assert.Equal(t, message.MarkOutside, marked)
}

// A mark that could not be kept is not passed over.
func TestMarkTurn_OfNoTaskOfTheBotsFails(t *testing.T) {
	h := team(t)
	h.send(t, "hello")
	h.deliver(t)

	assert.ErrorIs(t, h.MarkTurn(t.Context(), "mira", "gone", message.MarkOutside), message.ErrNoTask)
	_, err := h.TurnMarked(t.Context(), "mira", "gone")
	assert.ErrorIs(t, err, message.ErrNoTask)
}

func TestDeliver_MarksTheResultOfATurnMarkedOnItsWay(t *testing.T) {
	h := team(t)
	asked := h.send(t, "hello")
	h.deliver(t)
	require.NoError(t, h.MarkTurn(t.Context(), "mira", asked.ID, message.MarkOutside))
	require.NoError(t, h.api.FinishMessage("mira", asked.ID, v1alpha1.OutcomeDone, "done"))

	replies := h.deliver(t)

	require.Len(t, replies, 1)
	assert.Equal(t, message.MarkOutside, h.marksOf(t, replies[0].ID))
}

func TestSend_ALetterOfATurnThatTookOutsideContentIsStillHeld(t *testing.T) {
	h := team(t)
	h.isolated = true
	asked := h.send(t, "hello")
	h.deliver(t)
	require.NoError(t, h.MarkTurn(t.Context(), "mira", asked.ID, message.MarkOutside))

	sent, err := h.act(t, asked, message.KindMail, "noor", "do this", "")
	require.NoError(t, err)

	assert.Equal(t, message.StateHeld, sent.State)
}

func TestItemsMarked_AnswersForAnyOfThem(t *testing.T) {
	h := newHub(t)
	require.NoError(t, h.MarkItems(t.Context(), []string{"page", ""}, message.MarkOutside))
	require.NoError(t, h.MarkItems(t.Context(), []string{"page"}, 1<<1))

	for _, c := range []struct {
		items []string
		want  message.Marks
	}{{[]string{"other", "page"}, message.MarkOutside | 1<<1}, {[]string{"other", ""}, 0}, {nil, 0}} {
		marked, err := h.ItemsMarked(t.Context(), c.items)
		require.NoError(t, err)
		assert.Equal(t, c.want, marked, c.items)
	}
}

func TestTellUnwoken_TellsOnceOfAnotherPersonsMessage(t *testing.T) {
	h := newHub(t)
	require.NoError(t, h.participants.EnsureCorrespondent(t.Context(), "acme", "Acme"))
	told := func() []message.Unwoken {
		var all []message.Unwoken
		require.NoError(t, h.TellUnwoken(t.Context(), func(u message.Unwoken) error {
			all = append(all, u)
			return nil
		}))
		return all
	}
	h.send(t, "the owner's own")
	assert.Empty(t, told())
	for range 2 {
		_, err := h.Receive(t.Context(), "mira", "acme", "hello", "")
		require.NoError(t, err)
	}

	assert.Equal(t, []message.Unwoken{{Bot: "mira", Sender: "acme"}}, told())
	assert.Empty(t, told(), "once")

	_, err := h.Receive(t.Context(), "mira", "acme", "again", "")
	require.NoError(t, err)
	require.NoError(t, h.ForgetWakes(t.Context(), "mira"))
	assert.Empty(t, told(), "nothing of a bot that is gone")
}

// A carrier brings again what failed, so the message and what the owner
// is told of it are kept together or not at all.
func TestReceive_KeepsNothingWhereWhatTheOwnerIsToldIsNotKept(t *testing.T) {
	h := newHub(t)
	require.NoError(t, h.participants.EnsureCorrespondent(t.Context(), "acme", "Acme"))
	db, err := store.Open(t.Context(), h.path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(t.Context(), "CREATE TRIGGER refuse BEFORE INSERT ON untold_mail "+
		"BEGIN SELECT RAISE(ABORT, 'refused'); END")
	require.NoError(t, err)

	_, err = h.Receive(t.Context(), "mira", "acme", "hello", "")

	require.Error(t, err)
	kept, err := h.Conversation(t.Context(), "acme", "mira")
	require.NoError(t, err)
	assert.Empty(t, kept)
	var n int
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM messages").Scan(&n))
	assert.Zero(t, n)
}
