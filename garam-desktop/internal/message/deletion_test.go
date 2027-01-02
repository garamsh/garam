package message_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// cutOff is a deletion of mira's chat that the app's end stops while the
// daemon is being asked to forget.
func (h *hub) cutOff(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	h.forgetting, h.unforgetting = cancel, message.ErrUnreachable
	_, err := h.DeleteChat(ctx, "mira")
	require.Error(t, err)
	h.forgetting, h.unforgetting = nil, nil
}

// dropped notes what a resumed deletion dropped, and fails with err.
type dropped struct {
	chats []string
	err   error
}

func (d *dropped) drop(_ context.Context, bot, chat string, until time.Time) error {
	if until.IsZero() {
		return errors.New("no bound")
	}
	d.chats = append(d.chats, bot+"/"+chat)
	return d.err
}

// bodies is what is said in mira's chat, oldest first.
func (h *hub) bodies(t *testing.T) []string {
	t.Helper()
	all := []string{}
	for _, m := range h.said(t) {
		all = append(all, m[1])
	}
	return all
}

func TestResumeDeletions_FinishesADeletionThatWasCutOff(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	h.cutOff(t)
	h.close()
	h.start(t)
	var d dropped

	require.NoError(t, h.ResumeDeletions(t.Context(), d.drop))

	assert.Equal(t, []string{"mira/mira"}, d.chats)
	assert.Empty(t, h.said(t))
	require.NoError(t, h.ResumeDeletions(t.Context(), d.drop))
	assert.Len(t, d.chats, 1)
}

func TestResumeDeletions_TriesAgainAfterAWaitThatGrows(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	h.cutOff(t)
	var d dropped
	h.unforgetting = message.ErrUnreachable
	require.ErrorIs(t, h.ResumeDeletions(t.Context(), d.drop), message.ErrUnreachable)

	require.NoError(t, h.ResumeDeletions(t.Context(), d.drop), "it is not due yet")
	h.later += 6 * time.Second
	require.ErrorIs(t, h.ResumeDeletions(t.Context(), d.drop), message.ErrUnreachable)
	h.later += 6 * time.Second
	require.NoError(t, h.ResumeDeletions(t.Context(), d.drop), "the second wait is longer")
	h.unforgetting = nil
	h.later += 6 * time.Second
	require.NoError(t, h.ResumeDeletions(t.Context(), d.drop))

	assert.Len(t, d.chats, 1)
	assert.Empty(t, h.said(t))
}

func TestResumeDeletions_LeavesADeletionThatAnsweredWithAFailure(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	h.unforgetting = message.ErrUnreachable
	_, err := h.DeleteChat(t.Context(), "mira")
	require.ErrorIs(t, err, message.ErrUnreachable)
	h.unforgetting = nil
	var d dropped

	require.NoError(t, h.ResumeDeletions(t.Context(), d.drop))

	assert.Empty(t, d.chats)
	assert.Len(t, h.said(t), 1)
}

// said after the asking, by the owner or the bot, and also while the
// resumed deletion runs.
func TestResumeDeletions_KeepsWhatWasSaidSinceItWasAskedFor(t *testing.T) {
	h := newHub(t)
	first := h.send(t, "one")
	h.deliver(t)
	h.cutOff(t)
	h.send(t, "still here")
	_, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: "mira", Recipient: participant.OwnerID, Body: "a late answer", Task: first.ID,
	})
	require.NoError(t, err)
	h.forgetting = func() {
		h.forgetting = nil
		h.send(t, "while it goes")
	}

	require.NoError(t, h.ResumeDeletions(t.Context(), (&dropped{}).drop))

	assert.Equal(t, []string{"still here", "while it goes"}, h.bodies(t))
}

// What a bot wrote in the turn of a deleted message goes with it, the
// turn's result too.
func TestResumeDeletions_TakesTheResultOfATurnItDeletes(t *testing.T) {
	h := newHub(t)
	first := h.send(t, "one")
	h.deliver(t)
	h.cutOff(t)
	require.NoError(t, h.api.FinishMessage("mira", first.ID, v1alpha1.OutcomeDone, "the result"))
	require.Len(t, h.deliver(t), 1)

	require.NoError(t, h.ResumeDeletions(t.Context(), (&dropped{}).drop))

	assert.Empty(t, h.said(t))
}

func TestDeleteChat_TakesWhatWasThereThoughTheClockWentBack(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	h.later -= time.Hour

	_, err := h.DeleteChat(t.Context(), "mira")

	require.NoError(t, err)
	assert.Empty(t, h.said(t))
}

// A message's sequence is given again once the last one is gone.
func TestResumeDeletions_KeepsWhatTookTheSequenceOfAnotherChatsMessage(t *testing.T) {
	h := team(t)
	h.send(t, "one")
	_, err := h.ask(t, "noor", "the newest")
	require.NoError(t, err)
	h.cutOff(t)
	_, err = h.DeleteChat(t.Context(), "noor")
	require.NoError(t, err)
	h.send(t, "two")

	require.NoError(t, h.ResumeDeletions(t.Context(), (&dropped{}).drop))

	assert.Equal(t, []string{"two"}, h.bodies(t))
}

func TestResumeDeletions_KeepsTheDeletionUntilWhatGoesWithTheChatIsDropped(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.cutOff(t)
	d := dropped{err: errors.New("the cards stay")}
	require.ErrorIs(t, h.ResumeDeletions(t.Context(), d.drop), d.err)
	h.send(t, "anew")

	d.err = nil
	h.later += time.Minute
	require.NoError(t, h.ResumeDeletions(t.Context(), d.drop))

	assert.Equal(t, []string{"mira/mira", "mira/mira"}, d.chats)
	assert.Equal(t, []string{"anew"}, h.bodies(t), "its sequence is one the deleted had")
	require.NoError(t, h.ResumeDeletions(t.Context(), d.drop))
	assert.Len(t, d.chats, 2)
}

func TestDeleteChat_IsResumedUntilItIsEnded(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	_, err := h.DeleteChat(t.Context(), "mira")
	require.NoError(t, err)
	var d dropped
	require.NoError(t, h.ResumeDeletions(t.Context(), d.drop))
	assert.Equal(t, []string{"mira/mira"}, d.chats)

	_, err = h.DeleteChat(t.Context(), "mira")
	require.NoError(t, err)
	require.NoError(t, h.EndDeletion(t.Context(), "mira"))
	require.NoError(t, h.ResumeDeletions(t.Context(), d.drop))
	assert.Len(t, d.chats, 1)
}

// A deletion read before the owner asked again takes nothing.
func TestDeleteCut_TakesNothingForADeletionAskedAgainSince(t *testing.T) {
	h := newHub(t)
	first := h.send(t, "one")
	old, err := h.kept.BeginDeletion(t.Context(), "mira", h.now())
	require.NoError(t, err)
	h.later += time.Second
	_, err = h.kept.BeginDeletion(t.Context(), "mira", h.now())
	require.NoError(t, err)

	err = h.kept.DeleteCut(t.Context(), old, []string{first.ID})

	require.ErrorIs(t, err, message.ErrDeletedAgain)
	assert.Len(t, h.said(t), 1)
}

func TestDeleteChat_RemovesTheNameThatCameFromWhatItDeletes(t *testing.T) {
	for namedBy, kept := range map[bool]string{false: "", true: "Plans"} {
		h := newHub(t)
		h.send(t, "one")
		h.deliver(t)
		if namedBy {
			name := "Plans"
			require.NoError(t, h.SetChat(t.Context(), "mira", message.ChatChange{Name: &name}))
		}
		h.forgetting = func() {
			h.forgetting = nil
			h.send(t, "meanwhile")
		}

		_, err := h.DeleteChat(t.Context(), "mira")

		require.NoError(t, err)
		assert.Equal(t, kept, h.chat(t).Name, "named by the owner: %v", namedBy)
	}
}

func TestTakeLeft_SaysOnceWhatAResumedDeletionLeft(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	h.cutOff(t)
	h.keptBy = "codex"
	require.NoError(t, h.ResumeDeletions(t.Context(), (&dropped{}).drop))

	left, err := h.TakeLeft(t.Context(), "mira")

	require.NoError(t, err)
	assert.Equal(t, "codex", left.KeptBy)
	again, err := h.TakeLeft(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, message.Deletion{}, again)
}

func TestResumeDeletions_LeavesADeletionThatIsUnderWay(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	var d dropped
	h.forgetting = func() {
		h.forgetting = nil
		require.NoError(t, h.ResumeDeletions(t.Context(), d.drop))
	}

	_, err := h.DeleteChat(t.Context(), "mira")

	require.NoError(t, err)
	assert.Empty(t, d.chats)
}

func TestResumeDeletions_TakesNothingBegunAfterTheOwnerDeletedAgain(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	h.cutOff(t)
	_, err := h.DeleteChat(t.Context(), "mira")
	require.NoError(t, err)
	require.NoError(t, h.EndDeletion(t.Context(), "mira"))
	h.send(t, "anew")

	require.NoError(t, h.ResumeDeletions(t.Context(), (&dropped{}).drop))

	assert.Equal(t, []string{"anew"}, h.bodies(t))
}

func TestResumeDeletions_LeavesWhatStaysToANewRecordAtTheEngine(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	before, err := h.kept.ChatConversation(t.Context(), "mira", "unused")
	require.NoError(t, err)

	h.cutOff(t)
	after, err := h.kept.ChatConversation(t.Context(), "mira", "fresh")

	require.NoError(t, err)
	assert.NotEqual(t, before, after)
	assert.Equal(t, "fresh", after)
}

// deleteSaid deletes the messages ids as a deletion of the chat does.
func deleteSaid(ctx context.Context, r *sqlite.Repository, chat string, ids ...string) error {
	cut, err := r.BeginDeletion(ctx, chat, time.Now())
	if err != nil {
		return err
	}
	return r.DeleteCut(ctx, cut, ids)
}
