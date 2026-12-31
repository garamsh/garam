package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/card"
)

// cardsKept is what was asked of the cards. A turn refused is answered
// every time it asks.
type cardsKept struct {
	refused error
	asked   []card.Draft
	// questions are the tasks' questions a card was made of, by their
	// text.
	questions []string
	buttons   []card.Choice
	held      []cardask.Ref
}

func (c *cardsKept) Askable(context.Context, string, string) error { return c.refused }

func (c *cardsKept) Ask(_ context.Context, _, _ string, d card.Draft) error {
	if c.refused != nil {
		return c.refused
	}
	c.asked = append(c.asked, d)
	return nil
}

func (c *cardsKept) Question(_ context.Context, _, _, _, _, text string, buttons []card.Choice) error {
	c.questions = append(c.questions, text)
	c.buttons = buttons
	return nil
}

func (c *cardsKept) AskCall(context.Context, string, string, cardask.CallDraft) error {
	return c.refused
}

func (c *cardsKept) Held(_ context.Context, _ string, ref cardask.Ref, _ string) error {
	c.held = append(c.held, ref)
	return nil
}

func asking(cards *cardsKept, restricted bottool.Restricted, options ...bottool.Option) bottool.Service {
	return bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil,
		restricted, append(options, bottool.WithCards(cards))...)
}

const (
	chooseCall    = `{"kind":"choose","question":"Which?","choices":[{"label":"a"}]}`
	connectorCall = `{"kind":"connector","question":"May I?","connector":"linear"}`
)

func TestAskInChat_KeepsACard(t *testing.T) {
	cards := &cardsKept{}

	a := asking(cards, never).Call(t.Context(), call(hubtool.AskInChat, chooseCall))

	require.False(t, a.Failed, a.Text)
	assert.Equal(t, hubtool.Asked, a.Text)
	assert.Equal(t, []card.Draft{{
		Kind: card.KindChoose, Message: "Which?", Choices: []card.Choice{{Title: "a"}},
	}}, cards.asked)
}

func TestAskInChat_ARegisteredBotAsksForNoConnector(t *testing.T) {
	cards := &cardsKept{}
	s := asking(cards, func(context.Context, string) (bool, error) { return true, nil })

	chosen := s.Call(t.Context(), call(hubtool.AskInChat, chooseCall))
	refused := s.Call(t.Context(), call(hubtool.AskInChat, connectorCall))

	assert.False(t, chosen.Failed, chosen.Text)
	assert.True(t, refused.Failed)
	assert.Len(t, cards.asked, 1)
}

func TestAskInChat_ARegisteredBotAsksOnNoTask(t *testing.T) {
	cards := &cardsKept{}
	s := asking(cards, func(context.Context, string) (bool, error) { return true, nil })

	a := s.Call(t.Context(), call(hubtool.AskInChat,
		`{"kind":"choose","question":"Which?","choices":[{"label":"a"}],"task":{"id":"p1","over":"o"}}`))

	connector := s.Call(t.Context(), call(hubtool.AskInChat,
		`{"kind":"connector","question":"Linear","connector":"linear"}`))
	assert.True(t, a.Failed, a.Text)
	// Refused for what it is, before the task is looked at.
	assert.Equal(t, connector.Text, a.Text)
	assert.Empty(t, cards.asked)
	assert.Empty(t, cards.questions)
}

func TestCall_AnOldAskToolAsksWithACard(t *testing.T) {
	cards := &cardsKept{}
	s := asking(cards, never)

	question := s.Call(t.Context(), call(bottool.AskOwner, `{"question":"Go on?","buttons":[{"label":"Yes"}]}`))
	connector := s.Call(t.Context(), call(bottool.AskForConnector, `{"connector":"linear"}`))

	require.False(t, question.Failed, question.Text)
	require.False(t, connector.Failed, connector.Text)
	require.Len(t, cards.asked, 2)
	assert.Equal(t, card.KindChoose, cards.asked[0].Kind)
	assert.Equal(t, card.Draft{Kind: card.KindConnector, Message: "Linear", Refs: []string{"linear"}}, cards.asked[1])
}

func TestCall_AnOldAskToolOfAnotherTurnGoesTheOldWay(t *testing.T) {
	cards := &cardsKept{refused: cardask.ErrOwnersChat}

	a := asking(cards, never).Call(t.Context(), call(bottool.AskForConnector, `{"connector":"linear"}`))

	assert.Contains(t, a.Text, "needs-grant")
}

func TestCall_AnAutomationAsksOnlyWhatItAllowedByTheOldName(t *testing.T) {
	for allowed, want := range map[string]struct{ choose, connector bool }{
		"":                      {},
		bottool.AskOwner:        {choose: true},
		bottool.AskForConnector: {connector: true},
		hubtool.AskInChat:       {choose: true, connector: true},
	} {
		t.Run(allowed, func(t *testing.T) {
			s := asking(&cardsKept{}, never, bottool.WithAutomations(allowList{tools: []string{allowed}}))

			choose := s.Call(t.Context(), call(hubtool.AskInChat, chooseCall))
			connector := s.Call(t.Context(), call(hubtool.AskInChat, connectorCall))

			assert.Equal(t, want.choose, !choose.Failed, choose.Text)
			assert.Equal(t, want.connector, !connector.Failed, connector.Text)
		})
	}
}

func TestCall_AHeldSendIsNoticedForACard(t *testing.T) {
	cards := &cardsKept{}
	s := bottool.NewService(&messages{state: message.StateHeld}, twoBots{}, newDocuments(), newBoard(),
		bottool.Coworks{}, owned(), nil, never, bottool.WithCards(cards))

	a := s.Call(t.Context(), call(bottool.SendMail, `{"to":"noor","text":"hi"}`))

	require.False(t, a.Failed, a.Text)
	assert.Equal(t, []cardask.Ref{cardask.RefHeldMessage}, cards.held)
}

func TestTasks_AHeldGiveIsNoticedForACard(t *testing.T) {
	cards := &cardsKept{}
	s, _, _, sent := tasksOfMira(t, bottool.WithCards(cards))
	sent.hold = true

	a := s.Call(t.Context(), call(tasktool.GiveTask, `{"to":"noor","title":"Ship"}`))

	require.False(t, a.Failed, a.Text)
	assert.Equal(t, []cardask.Ref{cardask.RefHeldTask}, cards.held)
}
