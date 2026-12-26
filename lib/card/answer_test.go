package card_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/card"
)

func open(kind card.Kind, choices ...card.Choice) card.Card {
	c := card.Card{ID: "c1", Kind: kind, Message: "Which?", Choices: choices, State: card.StateOpen}
	c.Revision = card.Revision(c, []byte("effect"))
	return c
}

func TestAnswered(t *testing.T) {
	choose := open(card.KindChoose, card.Choice{Const: "0", Title: "Yes"}, card.Choice{Const: "1", Title: "No"})
	send := open(card.KindSend, card.Choice{Const: card.AllowOnce}, card.Choice{Const: card.RejectOnce})
	for name, one := range map[string]struct {
		card   card.Card
		answer card.Answer
		want   error
	}{
		"a button":             {choose, card.Answer{Action: card.Accept, Pick: "1"}, nil},
		"one's own words":      {choose, card.Answer{Action: card.Accept, Words: "Neither,\nask later"}, nil},
		"declined":             {choose, card.Answer{Action: card.Decline}, nil},
		"closed":               {choose, card.Answer{Action: card.Cancel}, nil},
		"a send's button":      {send, card.Answer{Action: card.Accept, Pick: card.AllowOnce}, nil},
		"no such place":        {choose, card.Answer{Action: card.Accept, Pick: "2"}, card.ErrAnswer},
		"a label for a place":  {choose, card.Answer{Action: card.Accept, Pick: "Yes"}, card.ErrAnswer},
		"a button and words":   {choose, card.Answer{Action: card.Accept, Pick: "0", Words: "and"}, card.ErrAnswer},
		"neither":              {choose, card.Answer{Action: card.Accept}, card.ErrAnswer},
		"words too long":       {choose, card.Answer{Action: card.Accept, Words: strings.Repeat("가", 2001)}, card.ErrAnswer},
		"words on a send":      {send, card.Answer{Action: card.Accept, Words: "send it"}, card.ErrAnswer},
		"a send's place unset": {send, card.Answer{Action: card.Accept, Pick: card.AllowAlways}, card.ErrAnswer},
		"closed with a button": {choose, card.Answer{Action: card.Cancel, Pick: "0"}, card.ErrAnswer},
		"no action":            {choose, card.Answer{Pick: "0"}, card.ErrAnswer},
	} {
		got, err := card.Answered(one.card, one.card.Revision, one.answer)
		if one.want != nil {
			assert.ErrorIs(t, err, one.want, name)
			continue
		}
		require.NoError(t, err, name)
		assert.Equal(t, card.StateAnswered, got.State, name)
		assert.Equal(t, &one.answer, got.Answer, name)
	}
}

func TestTheFirstAnswerStandsAndAChangedCardIsNotAnswered(t *testing.T) {
	c := open(card.KindChoose, card.Choice{Const: "0", Title: "Yes"})
	yes := card.Answer{Action: card.Accept, Pick: "0"}
	answered, err := card.Answered(c, c.Revision, yes)
	require.NoError(t, err)

	_, err = card.Answered(answered, c.Revision, yes)
	assert.ErrorIs(t, err, card.ErrAnswered)

	_, err = card.Answered(c, card.Revision(c, []byte("another effect")), yes)
	assert.ErrorIs(t, err, card.ErrChanged)

	c.State = card.StateWithdrawn
	_, err = card.Answered(c, c.Revision, yes)
	assert.ErrorIs(t, err, card.ErrWithdrawn)
}
