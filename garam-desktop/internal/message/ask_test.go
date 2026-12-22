package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

func TestAnswerAsk_AnswersOnceWithAChoiceTheAskOffers(t *testing.T) {
	h := team(t)
	a, err := h.AskToRegister(t.Context(), "noor", painter)
	require.NoError(t, err)

	_, err = h.AnswerAsk(t.Context(), a.ID, "retry")
	assert.ErrorIs(t, err, message.ErrChoice, "retry is a choice no more")
	_, err = h.AnswerAsk(t.Context(), "missing", message.ChoiceLeave)
	assert.ErrorIs(t, err, message.ErrUnknown)
	answered, err := h.AnswerAsk(t.Context(), a.ID, message.ChoiceLeave)
	require.NoError(t, err)
	assert.Equal(t, message.AskAnswered, answered.State)
	assert.False(t, answered.AnsweredAt.IsZero())
	_, err = h.AnswerAsk(t.Context(), a.ID, message.ChoiceRegister)
	assert.ErrorIs(t, err, message.ErrUnknown, "an ask is answered once")
	assert.Empty(t, h.applications.sent)
}

func TestAskToRegister_ReturnsNothingWhenTheAskIsNotKept(t *testing.T) {
	h := team(t)

	a, err := h.AskToRegister(t.Context(), "nobody", painter)

	assert.Error(t, err)
	assert.Zero(t, a.ID)
}
