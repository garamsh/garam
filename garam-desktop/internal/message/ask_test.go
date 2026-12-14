package message_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func TestAskOwner_KeepsTheQuestionWithTheChoicesInTheScreensOrder(t *testing.T) {
	h := team(t)
	task, err := h.ask(t, "mira", "build the report")
	require.NoError(t, err)

	a, err := h.AskOwner(t.Context(), "mira", " The build failed twice. ",
		[]message.Choice{message.ChoiceReply, message.ChoiceRetry, message.ChoiceReply})
	require.NoError(t, err)

	assert.Equal(t, "The build failed twice.", a.Question)
	assert.Equal(t, []message.Choice{message.ChoiceRetry, message.ChoiceReply}, a.Choices)
	assert.Equal(t, task.ID, a.Task, "the task in hand is the one a retry runs")
	open, err := h.Asks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []message.Ask{a}, open)
}

func TestAskOwner_OffersLeaveAndReplyWhereNoneAreNamed(t *testing.T) {
	h := team(t)
	a, err := h.AskOwner(t.Context(), "noor", "Shall I go on?", nil)
	require.NoError(t, err)
	assert.Equal(t, []message.Choice{message.ChoiceLeave, message.ChoiceReply}, a.Choices)
	assert.Empty(t, a.Task, "a bot with no task in hand asks from none")
}

func TestAskOwner_RefusesWhatTheCoreCannotDo(t *testing.T) {
	h := team(t)
	_, err := h.ask(t, "mira", "go")
	require.NoError(t, err)

	cases := map[string]struct {
		bot, question string
		choices       []message.Choice
		want          error
	}{
		"an empty question":    {"mira", "  ", nil, message.ErrQuestion},
		"a long question":      {"mira", strings.Repeat("a", message.MaxQuestionRunes+1), nil, message.ErrQuestion},
		"a choice not known":   {"mira", "ok?", []message.Choice{"delete"}, message.ErrChoice},
		"a retry with no task": {"noor", "ok?", []message.Choice{message.ChoiceRetry}, message.ErrChoice},
		"a retry of its own":   {"mira", "ok?", []message.Choice{message.ChoiceRetry}, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := h.AskOwner(t.Context(), c.bot, c.question, c.choices)
			if c.want == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, c.want)
		})
	}
}

func TestAnswerAsk_RetryGivesTheBotItsTaskAgainAsTheOwnersChat(t *testing.T) {
	h := team(t)
	task, err := h.ask(t, "mira", "build the report")
	require.NoError(t, err)
	a, err := h.AskOwner(t.Context(), "mira", "It failed.", []message.Choice{message.ChoiceRetry, message.ChoiceLeave})
	require.NoError(t, err)

	answered, err := h.AnswerAsk(t.Context(), a.ID, message.ChoiceRetry)
	require.NoError(t, err)

	assert.Equal(t, message.AskAnswered, answered.State)
	assert.Equal(t, message.ChoiceRetry, answered.Choice)
	assert.False(t, answered.AnsweredAt.IsZero())
	chat, err := h.Conversation(t.Context(), participant.OwnerID, "mira")
	require.NoError(t, err)
	require.Len(t, chat, 2)
	assert.Equal(t, task.Body, chat[1].Body)
	assert.Equal(t, message.TaskPending, chat[1].Task)
	open, err := h.Asks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, open)
}

func TestAnswerAsk_LeaveAndReplyAnswerWithoutASend(t *testing.T) {
	h := team(t)
	for _, choice := range []message.Choice{message.ChoiceLeave, message.ChoiceReply} {
		a, err := h.AskOwner(t.Context(), "noor", "Shall I go on?", nil)
		require.NoError(t, err)
		answered, err := h.AnswerAsk(t.Context(), a.ID, choice)
		require.NoError(t, err)
		assert.Equal(t, choice, answered.Choice)
	}
	chat, err := h.Conversation(t.Context(), participant.OwnerID, "noor")
	require.NoError(t, err)
	assert.Empty(t, chat)
}

func TestAnswerAsk_AnswersOnceWithAChoiceTheAskOffers(t *testing.T) {
	h := team(t)
	a, err := h.AskOwner(t.Context(), "noor", "Shall I go on?", nil)
	require.NoError(t, err)

	_, err = h.AnswerAsk(t.Context(), a.ID, message.ChoiceRetry)
	assert.ErrorIs(t, err, message.ErrChoice, "retry was not offered")
	_, err = h.AnswerAsk(t.Context(), "missing", message.ChoiceLeave)
	assert.ErrorIs(t, err, message.ErrUnknown)
	_, err = h.AnswerAsk(t.Context(), a.ID, message.ChoiceLeave)
	require.NoError(t, err)
	_, err = h.AnswerAsk(t.Context(), a.ID, message.ChoiceReply)
	assert.ErrorIs(t, err, message.ErrUnknown, "an ask is answered once")
}

func TestAnswerAsk_ARetryWhoseTaskIsNoLongerInHandSaysSoAndKeepsTheAsk(t *testing.T) {
	h := team(t)
	task := h.send(t, "build the report")
	h.deliver(t)
	a, err := h.AskOwner(t.Context(), "mira", "It failed.", []message.Choice{message.ChoiceRetry, message.ChoiceLeave})
	require.NoError(t, err)
	require.NoError(t, h.api.FinishMessage("mira", task.ID, v1alpha1.OutcomeDone, "done"))
	h.deliver(t)

	_, err = h.AnswerAsk(t.Context(), a.ID, message.ChoiceRetry)

	assert.ErrorIs(t, err, message.ErrTaskGone)
	open, err := h.Asks(t.Context())
	require.NoError(t, err)
	assert.Len(t, open, 1, "the ask is open again")
}

func TestAskOwner_ReturnsNothingWhenTheAskIsNotKept(t *testing.T) {
	h := team(t)

	a, err := h.AskOwner(t.Context(), "nobody", "ok?", nil)

	assert.Error(t, err)
	assert.Zero(t, a.ID)
}
