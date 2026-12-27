package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// pressedCards are the cards of the chats, and what was said of the one
// that was answered.
type pressedCards struct {
	waitingCards
	err error

	id, revision, said string
	answer             card.Answer
	from               cardask.Away
}

func (c *pressedCards) AnswerAway(
	_ context.Context, id, revision string, a card.Answer, said string, from cardask.Away,
) (cardask.Card, error) {
	c.id, c.revision, c.answer, c.said, c.from = id, revision, a, said, from
	return cardask.Card{}, c.err
}

func answering(t *testing.T, speech *app.Speech) (remoteHub, *pressedCards) {
	t.Helper()
	at := time.UnixMilli(5000)
	cards := &pressedCards{waitingCards: waitingCards{
		{Card: card.Card{
			ID: "choice", Kind: card.KindChoose, Message: "Which?", Revision: "R1", State: card.StateOpen,
			Choices: []card.Choice{{Const: "0", Title: "Red"}, {Const: "1", Title: "Blue"}},
		}, Bot: "mira", Task: "TURN"},
		{Card: card.Card{
			ID: "person", Kind: card.KindContact, Message: "Whom?", Revision: "R2", State: card.StateAnswered,
			Choices: []card.Choice{{Const: "0"}}, Facts: []card.Fact{{Name: card.FactName, Value: "Noah", Of: "0"}},
			Answer: &card.Answer{Action: card.Accept, Pick: "0", At: at},
		}, Bot: "mira", Contacts: []string{"noah"}, Device: "My phone", Press: "P"},
		asked("task", "mira", card.KindChoose, cardask.RefQuestion, false),
		asked("send", "mira", card.KindSend, cardask.RefHeldMessage, false),
	}}
	h := newRemoteHub(t)
	h.WithWaiting(app.Waits{Cards: cards, Inbox: waitingInbox{}, Messages: allHeld{}, Speech: speech})
	return h, cards
}

func TestRemoteHub_TellsTheChoicesOfAChatAlsoOnceAnswered(t *testing.T) {
	h, _ := answering(t, nil)

	all, err := h.Cards(t.Context(), "mira")

	require.NoError(t, err)
	require.Len(t, all, 2, "whom a decided send was to is not known, and a task's question is the task's")
	assert.Equal(t, remote.Waiting{
		Key: "card:choice", Kind: "choose", Bot: "mira", InChat: true, Turn: "TURN", Text: "Which?", Digest: "R1", State: "open",
		Buttons: []format.Button{{Const: "0", Title: "Red"}, {Const: "1", Title: "Blue"}},
		Made:    []remote.Made{{Bot: "mira"}},
	}, all[0])
	assert.Equal(t, []string{"noah"}, all[1].Also, "whom it offers is told by name")
	assert.Equal(t, "P", all[1].Press)
	assert.Equal(t, &format.EntryAnswer{Action: "accept", Pick: "0", At: 5000, Device: "My phone"}, all[1].Answer)
}

func TestRemoteHub_AnswersInTheWordsOfTheCardsScreen(t *testing.T) {
	korean := app.NewSpeech(nil, "ko_KR.UTF-8")
	for _, one := range []struct {
		card   string
		answer card.Answer
		speech *app.Speech
		said   string
	}{
		{"choice", card.Answer{Action: card.Accept, Pick: "1"}, nil, "Blue"},
		{"person", card.Answer{Action: card.Accept, Pick: "0"}, nil, "Noah"},
		{"choice", card.Answer{Action: card.Accept, Words: "neither"}, nil, "neither"},
		{"choice", card.Answer{Action: card.Decline}, nil, "Not now"},
		{"choice", card.Answer{Action: card.Cancel}, nil, "Closed"},
		{"choice", card.Answer{Action: card.Decline}, korean, "하지 않음"},
		{"choice", card.Answer{Action: card.Cancel}, korean, "닫음"},
		{"choice", card.Answer{Action: card.Accept, Pick: "9"}, nil, ""},
		{"send", card.Answer{Action: card.Accept, Pick: card.AllowOnce}, nil, "Send"},
		{"send", card.Answer{Action: card.Accept, Pick: card.RejectOnce}, nil, "Don’t send"},
		{"send", card.Answer{Action: card.Accept, Pick: card.AllowOnce}, korean, "보내기"},
		{"send", card.Answer{Action: card.Accept, Pick: card.RejectOnce}, korean, "보내지 않기"},
	} {
		h, cards := answering(t, one.speech)
		require.NoError(t, h.Answer(t.Context(), remote.Press{
			Card: "card:" + one.card, Bot: "mira", Digest: "shown", Device: "My phone", ID: "P1",
			Action: string(one.answer.Action), Pick: one.answer.Pick, Words: one.answer.Words,
		}))
		assert.Equal(t, one.card, cards.id)
		assert.Equal(t, "shown", cards.revision, "what the person saw, and not what it is by now")
		assert.Equal(t, one.answer, cards.answer)
		assert.Equal(t, one.said, cards.said)
		assert.Equal(t, cardask.Away{Device: "My phone", Press: "P1"}, cards.from)
	}
}

func TestRemoteHub_TellsWhyAnAnswerIsNotTaken(t *testing.T) {
	away := errorx.New(errorx.KindUnavailable, "away")
	h, cards := answering(t, nil)
	press := remote.Press{Card: "card:choice", Bot: "mira", Action: "decline"}
	for given, want := range map[error]error{
		card.ErrChanged: remote.ErrCardChanged, card.ErrAnswered: remote.ErrCardChanged, card.ErrWithdrawn: remote.ErrCardChanged,
		cardask.ErrHere: remote.ErrAnswerHere, card.ErrAnswer: format.ErrWord, cardask.ErrSaid: format.ErrWord, away: away,
	} {
		cards.err = given
		assert.ErrorIs(t, h.Answer(t.Context(), press), want)
	}
	cards.err = &cardask.Ended{Err: away}
	assert.ErrorIs(t, h.Answer(t.Context(), press), remote.ErrCardChanged, "it could no longer be sent, so nothing went")
	press.Card = "card:none"
	assert.ErrorIs(t, h.Answer(t.Context(), press), remote.ErrNoBot)
	assert.ErrorIs(t, newRemoteHub(t).Answer(t.Context(), press), remote.ErrNoBot, "a PC that was given no cards")
}

func TestRemoteNotices_TellOfEachSend(t *testing.T) {
	var told []app.Notification
	notices := app.NewRemoteNotices(func(n app.Notification) error { told = append(told, n); return nil }, app.NewSpeech(nil, "ko_KR"))
	one := remote.SendApproved{Browser: "Firefox", Bot: "Mira", Recipient: "Noah", At: time.UnixMilli(1)}
	require.NoError(t, notices.SendApproved(t.Context(), one))
	one.At = time.UnixMilli(2)
	require.NoError(t, notices.SendApproved(t.Context(), one))
	require.Len(t, told, 2)
	assert.NotEqual(t, told[0].ID, told[1].ID, "one replaces no other")
	for _, name := range []string{"Firefox", "Mira", "Noah"} {
		assert.Contains(t, told[0].Body, name)
	}
}
