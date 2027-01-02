package bottool_test

import (
	"context"
	"errors"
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

func (c *cardsKept) Held(_ context.Context, _, task string, ref cardask.Ref, _ string) error {
	if task == "" {
		return errors.New("a held action's card is of the turn that held it")
	}
	c.held = append(c.held, ref)
	return nil
}

func asking(cards *cardsKept, restricted bottool.Restricted, options ...bottool.Option) bottool.Service {
	return bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil,
		restricted, append(options, bottool.WithCards(cards))...)
}

const (
	chooseCall    = `{"kind":"choose","question":"Which?","context":"c","choices":[{"label":"a","note":"n"}]}`
	connectorCall = `{"kind":"connector","question":"May I?","context":"c","connector":"linear"}`
)

func TestAskInChat_KeepsACard(t *testing.T) {
	cards := &cardsKept{}

	a := asking(cards, never).Call(t.Context(), call(hubtool.AskInChat, chooseCall))

	require.False(t, a.Failed, a.Text)
	assert.Equal(t, hubtool.Asked, a.Text)
	assert.Equal(t, []card.Draft{{
		Kind: card.KindChoose, Message: "Which?", Context: "c", Choices: []card.Choice{{Title: "a", Note: "n"}},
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

func TestCall_AnOldAskToolAsksWithACard(t *testing.T) {
	cards := &cardsKept{}
	s := asking(cards, never)

	question := s.Call(t.Context(), call(bottool.AskOwner, `{"question":"Go on?","context":"c","buttons":[{"label":"Yes","note":"n"}]}`))
	connector := s.Call(t.Context(), call(bottool.AskForConnector, `{"connector":"linear","context":"c"}`))

	require.False(t, question.Failed, question.Text)
	require.False(t, connector.Failed, connector.Text)
	require.Len(t, cards.asked, 2)
	assert.Equal(t, card.KindChoose, cards.asked[0].Kind)
	assert.Equal(t, card.Draft{Kind: card.KindConnector, Message: "Linear", Context: "c", Refs: []string{"linear"}}, cards.asked[1])
}

func TestCall_AnOldAskToolOfAnotherTurnGoesTheOldWay(t *testing.T) {
	cards := &cardsKept{refused: cardask.ErrOwnersChat}

	a := asking(cards, never).Call(t.Context(), call(bottool.AskForConnector, `{"connector":"linear","context":"c"}`))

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

// TestAsk_MakesNoCardWithoutContextOrANote holds the PC's bots to it,
// by the card's tool and by the old names that ask with a card.
func TestAsk_MakesNoCardWithoutContextOrANote(t *testing.T) {
	cards := &cardsKept{}
	s := asking(cards, never)

	for _, one := range []struct{ tool, arguments, told string }{
		{hubtool.AskInChat, `{"kind":"choose","question":"Which?","choices":[{"label":"a","note":"n"}]}`, "context is missing"},
		{hubtool.AskInChat, `{"kind":"choose","question":"Which?","context":"c","choices":[{"label":"a"}]}`, `the choice "a" has no note`},
		{bottool.AskOwner, `{"question":"Go on?"}`, "context is missing"},
		{bottool.AskOwner, `{"question":"Go on?","context":"c","buttons":[{"label":"Yes"}]}`, `the choice "Yes" has no note`},
		{bottool.AskForConnector, `{"connector":"linear"}`, "context is missing"},
	} {
		a := s.Call(t.Context(), call(one.tool, one.arguments))

		assert.True(t, a.Failed, one.arguments)
		assert.Contains(t, a.Text, one.told, one.arguments)
	}
	assert.Empty(t, cards.asked)
}
