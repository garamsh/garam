package message_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// notified is the texts one Notify tells of.
func (h *hub) notified(t *testing.T) []string {
	t.Helper()
	var told []string
	require.NoError(t, h.Notify(t.Context(), func(m message.Message) error {
		told = append(told, m.Body)
		return nil
	}))
	return told
}

func (h *hub) reply(t *testing.T, ask, text string) {
	t.Helper()
	m := h.send(t, ask)
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira", m.ID, v1alpha1.OutcomeDone, text))
	h.deliver(t)
}

func TestNotify_TellsOfAReplyOnceAcrossStarts(t *testing.T) {
	h := newHub(t)
	m := h.send(t, "one")
	h.deliver(t)
	assert.Empty(t, h.notified(t))
	h.close()
	require.NoError(t, h.api.FinishMessage("mira", m.ID, v1alpha1.OutcomeDone, "while you were out"))

	h.start(t)
	h.deliver(t)
	h.close()
	h.start(t)
	first := h.notified(t)
	h.close()
	h.start(t)

	assert.Equal(t, []string{"while you were out"}, first)
	assert.Empty(t, h.notified(t))
}

func TestNotify_TellsOfEachReplyOnceUnderConcurrentCalls(t *testing.T) {
	h := newHub(t)
	h.reply(t, "one", "first")
	h.reply(t, "two", "second")
	var mu sync.Mutex
	var told []string
	var calls sync.WaitGroup

	for range 4 {
		calls.Go(func() {
			assert.NoError(t, h.Notify(t.Context(), func(m message.Message) error {
				mu.Lock()
				defer mu.Unlock()
				told = append(told, m.Body)
				return nil
			}))
		})
	}
	calls.Wait()

	assert.ElementsMatch(t, []string{"first", "second"}, told)
}

func TestNotify_DoesNotTellAgainOfAReplyWhoseSendFailed(t *testing.T) {
	h := newHub(t)
	h.reply(t, "one", "first")
	failed := errors.New("no notification server")

	err := h.Notify(t.Context(), func(message.Message) error { return failed })

	assert.ErrorIs(t, err, failed)
	assert.Empty(t, h.notified(t))
}

func TestNotify_TellsOfABotsChatToThePersonOnceAndOfItsMailNever(t *testing.T) {
	h := newHub(t)
	task, err := h.ask(t, "mira", "keep me posted")
	require.NoError(t, err)
	chat, err := h.act(t, task, message.KindChat, participant.OwnerID, "halfway there", "")
	require.NoError(t, err)
	require.Equal(t, message.StateSent, chat.State)
	mail, err := h.act(t, task, message.KindMail, participant.OwnerID, "the notes", "")
	require.NoError(t, err)
	require.Equal(t, message.StateSent, mail.State)

	first := h.notified(t)
	h.close()
	h.start(t)

	assert.Equal(t, []string{"halfway there"}, first, "the chat is told of, the mail is not")
	assert.Empty(t, h.notified(t))
}
