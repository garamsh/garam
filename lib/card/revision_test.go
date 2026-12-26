package card_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/lib/card"
)

func TestRevisionChangesWithEveryPartOfWhatAPressDoes(t *testing.T) {
	base := func() card.Card {
		return card.Card{
			Kind: card.KindContact, Message: "Who?",
			Choices: []card.Choice{{Const: "0", Title: "A", Note: "n"}},
			Facts:   []card.Fact{{Name: card.FactName, Value: "Kim", Of: "0"}},
		}
	}
	want := card.Revision(base(), []byte("kim"))
	for name, change := range map[string]func(*card.Card){
		"the kind":         func(c *card.Card) { c.Kind = card.KindChoose },
		"the question":     func(c *card.Card) { c.Message = "Whom?" },
		"a place":          func(c *card.Card) { c.Choices[0].Const = "1" },
		"a label":          func(c *card.Card) { c.Choices[0].Title = "B" },
		"a note":           func(c *card.Card) { c.Choices[0].Note = "m" },
		"a button more":    func(c *card.Card) { c.Choices = append(c.Choices, card.Choice{}) },
		"a fact's name":    func(c *card.Card) { c.Facts[0].Name = "org" },
		"a fact's value":   func(c *card.Card) { c.Facts[0].Value = "Lee" },
		"a fact's button":  func(c *card.Card) { c.Facts[0].Of = "" },
		"a fact more":      func(c *card.Card) { c.Facts = append(c.Facts, card.Fact{}) },
		"a moved boundary": func(c *card.Card) { c.Choices[0].Title, c.Choices[0].Note = "An", "" },
	} {
		c := base()
		change(&c)
		assert.NotEqual(t, want, card.Revision(c, []byte("kim")), name)
	}
	assert.NotEqual(t, want, card.Revision(base(), []byte("lee")), "the effect")

	same := base()
	same.ID, same.State = "c2", card.StateAnswered
	assert.Equal(t, want, card.Revision(same, []byte("kim")))
}
