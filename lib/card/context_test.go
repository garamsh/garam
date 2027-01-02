package card_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/card"
)

func two() []card.Choice {
	return []card.Choice{{Const: "0", Title: "Yes"}, {Const: "1", Title: "No"}}
}

func several() card.Card {
	c := card.Card{ID: "c1", Kind: card.KindChoose, Message: "Which?", Choices: two(),
		Multiple: true, State: card.StateOpen}
	c.Revision = card.Revision(c, nil)
	return c
}

func TestCheckHoldsContextRecommendationAndMultiple(t *testing.T) {
	draft := func(change func(*card.Draft)) card.Draft {
		d := card.Draft{Kind: card.KindChoose, Message: "Which?", Choices: labels("A", "B")}
		change(&d)
		return d
	}
	for name, d := range map[string]card.Draft{
		"the longest context": draft(func(d *card.Draft) { d.Context = strings.Repeat("가", 400) }),
		"two lines":           draft(func(d *card.Draft) { d.Context = "The build failed.\nIt is due today." }),
		"a smaller than":      draft(func(d *card.Draft) { d.Context = "Fewer than 3 < the usual" }),
		"one recommended":     draft(func(d *card.Draft) { d.Choices[1].Recommended = true }),
		"two of several": draft(func(d *card.Draft) {
			d.Multiple, d.Choices[0].Recommended, d.Choices[1].Recommended = true, true, true
		}),
	} {
		assert.NoError(t, card.Check(d), name)
	}
	for name, d := range map[string]card.Draft{
		"a context too long": draft(func(d *card.Draft) { d.Context = strings.Repeat("가", 401) }),
		"a blank context":    draft(func(d *card.Draft) { d.Context = " " }),
		"an address":         draft(func(d *card.Draft) { d.Context = "See https://example.com" }),
		"a bare host":        draft(func(d *card.Draft) { d.Context = "See WWW.example.com" }),
		"a markdown link":    draft(func(d *card.Draft) { d.Context = "See [it](page)" }),
		"a tag":              draft(func(d *card.Draft) { d.Context = "See <b>this</b>" }),
		"a turned direction": draft(func(d *card.Draft) { d.Context = "a\u202eb" }),
		"two recommended": draft(func(d *card.Draft) {
			d.Choices[0].Recommended, d.Choices[1].Recommended = true, true
		}),
		"several contacts": {Kind: card.KindContact, Message: "Who?", Refs: []string{"a"}, Multiple: true},
		"a recommended card of permission": {Kind: card.KindConnector, Message: "Give it?", Refs: []string{"a"},
			Choices: []card.Choice{{Title: "Give", Recommended: true}}},
	} {
		assert.ErrorIs(t, card.Check(d), card.ErrDraft, name)
	}
}

func TestAnAnswerToAChangedContextOrRecommendationIsRefused(t *testing.T) {
	c := open(card.KindChoose, card.Choice{Const: "0", Title: "Yes"})
	yes := card.Answer{Action: card.Accept, Pick: "0"}
	for name, change := range map[string]func(*card.Card){
		"the context":        func(c *card.Card) { c.Context = "The price went up." },
		"the recommendation": func(c *card.Card) { c.Choices = []card.Choice{{Const: "0", Title: "Yes", Recommended: true}} },
		"several answers":    func(c *card.Card) { c.Multiple = true },
	} {
		changed := c
		change(&changed)
		_, err := card.Answered(changed, card.Revision(c, []byte("effect")), yes)
		require.NoError(t, err, "%s: the stored digest is what is compared", name)
		changed.Revision = card.Revision(changed, []byte("effect"))
		_, err = card.Answered(changed, c.Revision, yes)
		assert.ErrorIs(t, err, card.ErrChanged, name)
	}
}

func TestSeveralAnswersAreTakenOfAMultipleCardAlone(t *testing.T) {
	c := several()
	for name, one := range map[string]struct {
		given card.Answer
		want  card.Answer
	}{
		"both, in the card's order": {
			card.Answer{Action: card.Accept, Picks: []string{"1", "0"}},
			card.Answer{Action: card.Accept, Picks: []string{"0", "1"}},
		},
		"one of the list": {
			card.Answer{Action: card.Accept, Picks: []string{"1"}},
			card.Answer{Action: card.Accept, Pick: "1", Picks: []string{"1"}},
		},
		"one, from an app that knows no multiple": {
			card.Answer{Action: card.Accept, Pick: "1"},
			card.Answer{Action: card.Accept, Pick: "1", Picks: []string{"1"}},
		},
		"words": {
			card.Answer{Action: card.Accept, Words: "neither"},
			card.Answer{Action: card.Accept, Words: "neither"},
		},
	} {
		got, err := card.Answered(c, c.Revision, one.given)
		require.NoError(t, err, name)
		assert.Equal(t, &one.want, got.Answer, name)
	}
	single := open(card.KindChoose, two()...)
	for name, one := range map[string]struct {
		card  card.Card
		given card.Answer
	}{
		"nothing":          {c, card.Answer{Action: card.Accept, Picks: []string{}}},
		"one twice":        {c, card.Answer{Action: card.Accept, Picks: []string{"0", "0"}}},
		"no such place":    {c, card.Answer{Action: card.Accept, Picks: []string{"0", "2"}}},
		"a pick and picks": {c, card.Answer{Action: card.Accept, Pick: "0", Picks: []string{"1"}}},
		"picks and words":  {c, card.Answer{Action: card.Accept, Picks: []string{"0"}, Words: "and"}},
		"declined, picks":  {c, card.Answer{Action: card.Decline, Picks: []string{"0"}}},
		"a single card":    {single, card.Answer{Action: card.Accept, Picks: []string{"0"}}},
	} {
		_, err := card.Answered(one.card, one.card.Revision, one.given)
		assert.ErrorIs(t, err, card.ErrAnswer, name)
	}
}

func TestSchemaOfAMultipleCardTakesAList(t *testing.T) {
	raw, err := card.Schema(several())
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, map[string]any{
		"type": "array", "minItems": float64(1),
		"items": map[string]any{"anyOf": []any{
			map[string]any{"const": "0", "title": "Yes"}, map[string]any{"const": "1", "title": "No"},
		}},
	}, got["properties"].(map[string]any)["picks"])
	assert.NotContains(t, got["properties"], "pick")
}
