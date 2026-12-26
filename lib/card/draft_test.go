package card_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/lib/card"
)

func labels(titles ...string) []card.Choice {
	out := make([]card.Choice, 0, len(titles))
	for _, t := range titles {
		out = append(out, card.Choice{Title: t})
	}
	return out
}

func TestCheck(t *testing.T) {
	choose := func(change func(*card.Draft)) card.Draft {
		d := card.Draft{Kind: card.KindChoose, Message: "Which day?", Choices: labels("Monday", "Tuesday")}
		change(&d)
		return d
	}
	ids := func(kind card.Kind, refs ...string) card.Draft {
		return card.Draft{Kind: kind, Message: "Which one?", Refs: refs}
	}
	taken := map[string]card.Draft{
		"two labels": choose(func(*card.Draft) {}),
		"one label":  choose(func(d *card.Draft) { d.Choices = labels("Yes") }),
		"six labels": choose(func(d *card.Draft) { d.Choices = labels("1", "2", "3", "4", "5", "6") }),
		"the longest of each": choose(func(d *card.Draft) {
			d.Message = strings.Repeat("가", 200)
			d.Choices = []card.Choice{{Title: strings.Repeat("가", 40), Note: strings.Repeat("가", 100)}}
		}),
		"a question of two lines": choose(func(d *card.Draft) { d.Message = "Which day?\nThe report waits." }),
		"six contacts":            ids(card.KindContact, "a", "b", "c", "d", "e", "f"),
		"three skills":            ids(card.KindSkill, "a", "b", "c"),
		"a connector":             ids(card.KindConnector, "a"),
	}
	for name, d := range taken {
		assert.NoError(t, card.Check(d), name)
	}
	refused := map[string]card.Draft{
		"no question":          choose(func(d *card.Draft) { d.Message = "  " }),
		"a question too long":  choose(func(d *card.Draft) { d.Message = strings.Repeat("가", 201) }),
		"no label":             choose(func(d *card.Draft) { d.Choices = nil }),
		"seven labels":         choose(func(d *card.Draft) { d.Choices = labels("1", "2", "3", "4", "5", "6", "7") }),
		"an empty label":       choose(func(d *card.Draft) { d.Choices = labels(" ") }),
		"a label too long":     choose(func(d *card.Draft) { d.Choices = labels(strings.Repeat("가", 41)) }),
		"two labels alike":     choose(func(d *card.Draft) { d.Choices = labels("Yes", " Yes ") }),
		"a label of two lines": choose(func(d *card.Draft) { d.Choices = labels("Yes\nNo") }),
		"a note too long":      choose(func(d *card.Draft) { d.Choices[0].Note = strings.Repeat("가", 101) }),
		"a place of the bot's": choose(func(d *card.Draft) { d.Choices[0].Const = card.AllowAlways }),
		"a turned direction":   choose(func(d *card.Draft) { d.Choices = labels("\u202egnp.exe") }),
		"an escape":            choose(func(d *card.Draft) { d.Message = "Which\x1b[2J?" }),
		"not text":             choose(func(d *card.Draft) { d.Message = "\xff" }),
		"labels with IDs":      choose(func(d *card.Draft) { d.Refs = []string{"a"} }),
		"IDs with labels":      {Kind: card.KindContact, Message: "Who?", Refs: []string{"a"}, Choices: labels("Kim")},
		"no contact":           ids(card.KindContact),
		"seven contacts":       ids(card.KindContact, "a", "b", "c", "d", "e", "f", "g"),
		"one contact twice":    ids(card.KindContact, "a", "a"),
		"an empty ID":          ids(card.KindContact, ""),
		"four skills":          ids(card.KindSkill, "a", "b", "c", "d"),
		"two connectors":       ids(card.KindConnector, "a", "b"),
		"a send":               ids(card.KindSend, "a"),
		"a kind nobody knows":  ids(card.Kind("secret"), "a"),
	}
	for name, d := range refused {
		assert.ErrorIs(t, card.Check(d), card.ErrDraft, name)
	}
}
