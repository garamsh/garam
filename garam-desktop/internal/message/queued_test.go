package message_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// spent sends noor as many letters as mira's hour takes and one more,
// and answers that one with the task that sent them.
func spent(t *testing.T, h *hub) (start, last message.Message) {
	t.Helper()
	h.isolated = true
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	for i := range permission.LettersPerHour {
		sent, err := h.act(t, start, message.KindMail, "noor", strconv.Itoa(i), "")
		require.NoError(t, err)
		require.Equal(t, message.StateSent, sent.State)
	}
	last, err = h.act(t, start, message.KindMail, "noor", "one more", "")
	require.NoError(t, err)
	return start, last
}

func TestSend_ALetterPastTheHourIsKeptAndSentWhenTheHourAllows(t *testing.T) {
	h := team(t)
	start, last := spent(t, h)

	h.deliver(t)

	assert.True(t, last.Waits)
	assert.Len(t, h.inbox(t, "noor"), permission.LettersPerHour)
	assert.Empty(t, h.held(t), "it is not the owner's to decide")
	_, err := h.act(t, start, message.KindMail, "owner", "done", "")
	require.NoError(t, err, "the letters do not count against other mail")

	h.later = time.Hour + time.Minute
	h.deliver(t)

	assert.Len(t, h.inbox(t, "noor"), permission.LettersPerHour+1)
}

// TestSend_ALetterThatWaitedIsCountedFromWhenItWent holds that a letter
// kept for the hour takes its place in the hour it goes in.
func TestSend_ALetterThatWaitedIsCountedFromWhenItWent(t *testing.T) {
	h := team(t)
	spent(t, h)

	h.later = time.Hour + time.Minute
	h.deliver(t)
	sent, err := h.kept.LettersSince(t.Context(), "mira", h.now().Add(-time.Hour))

	require.NoError(t, err)
	assert.Equal(t, 1, sent)
}

func TestSend_ALetterThatWaitedAsksTheOwnerWhereItNoLongerGoesByItself(t *testing.T) {
	h := team(t)
	_, last := spent(t, h)

	h.isolated = false
	h.later = time.Hour + time.Minute
	h.deliver(t)

	require.Len(t, h.held(t), 1)
	assert.Equal(t, last.ID, h.held(t)[0].ID)
	assert.Len(t, h.inbox(t, "noor"), permission.LettersPerHour)
}

func TestSend_ALetterThatWaitedGoesOnWaitingWhileIsolationIsNotKnown(t *testing.T) {
	h := team(t)
	spent(t, h)

	h.unsure = true
	h.later = time.Hour + time.Minute
	h.deliver(t)

	assert.Empty(t, h.held(t), "nothing is put to the owner for a daemon that did not answer")
	assert.Len(t, h.inbox(t, "noor"), permission.LettersPerHour)
	h.unsure = false
	h.deliver(t)
	assert.Len(t, h.inbox(t, "noor"), permission.LettersPerHour+1)
}

func TestSend_ALaterLetterGoesBehindOneThatWaits(t *testing.T) {
	h := team(t)
	start, last := spent(t, h)

	h.later = time.Hour + time.Minute
	next, err := h.act(t, start, message.KindMail, "noor", "the newest", "")
	require.NoError(t, err)

	assert.True(t, next.Waits, "it would have arrived before %s", last.ID)
	h.deliver(t)
	all := h.inbox(t, "noor")
	require.Len(t, all, permission.LettersPerHour+2)
	assert.Equal(t, last.ID, all[len(all)-2].ID)
}

func TestSend_ALetterTheHubDropsIsNotTheOwnersRefusal(t *testing.T) {
	h := team(t)
	_, last := spent(t, h)

	require.NoError(t, h.kept.DropQueued(t.Context(), last.ID, h.now()))

	refused, err := h.kept.RefusedMail(t.Context(), "mira", "noor")
	require.NoError(t, err)
	assert.False(t, refused)
}
