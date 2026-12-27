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
