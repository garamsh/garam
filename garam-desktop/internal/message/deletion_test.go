package message_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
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

func TestResumeDeletions_FinishesADeletionTheAppsEndCutOff(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	h.cutOff(t)
	h.close()
	h.start(t)

	finished, err := h.ResumeDeletions(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []message.Unfinished{{Chat: "mira", Bot: "mira"}}, finished)
	assert.Empty(t, h.said(t))
	again, err := h.ResumeDeletions(t.Context())
	require.NoError(t, err)
	assert.Empty(t, again)
}

func TestResumeDeletions_KeepsADeletionItCouldNotFinish(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	h.cutOff(t)
	h.unforgetting = message.ErrUnreachable

	finished, err := h.ResumeDeletions(t.Context())
	require.ErrorIs(t, err, message.ErrUnreachable)
	assert.Empty(t, finished)

	h.unforgetting = nil
	finished, err = h.ResumeDeletions(t.Context())
	require.NoError(t, err)
	assert.Len(t, finished, 1)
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

	finished, err := h.ResumeDeletions(t.Context())

	require.NoError(t, err)
	assert.Empty(t, finished)
	assert.Len(t, h.said(t), 1)
}

func TestResumeDeletions_LeavesAChatTheOwnerWroteInSince(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	h.cutOff(t)
	_, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "still here", Own: true,
	})
	require.NoError(t, err)

	finished, err := h.ResumeDeletions(t.Context())

	require.NoError(t, err)
	assert.Empty(t, finished)
	assert.Len(t, h.said(t), 2)
}
