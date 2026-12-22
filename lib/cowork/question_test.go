package cowork_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/lib/cowork"
)

func buttons(labels ...string) []cowork.Button {
	out := []cowork.Button{}
	for _, l := range labels {
		out = append(out, cowork.Button{Label: l, Kind: cowork.ButtonDefault})
	}
	return out
}

func TestQuestionCheck_HoldsItsLimits(t *testing.T) {
	long := func(n int) string { return strings.Repeat("가", n) }
	for name, q := range map[string]cowork.Question{
		"no buttons": {Text: "What next?"},
		"each kind": {Text: "Deploy it?", Buttons: []cowork.Button{
			{Label: "Deploy", Kind: cowork.ButtonPrimary, Note: "to everyone"},
			{Label: "Later", Kind: cowork.ButtonDefault},
			{Label: "Undo", Kind: cowork.ButtonDanger},
		}},
		"as long as it may be": {Text: long(200), Buttons: append(buttons("1", "2", "3", "4", "5"),
			cowork.Button{Label: long(40), Kind: cowork.ButtonDanger, Note: long(100)})},
	} {
		assert.NoError(t, q.Check(), name)
	}
	for name, q := range map[string]cowork.Question{
		"no words":        {Text: " \n"},
		"too long":        {Text: long(201)},
		"seven buttons":   {Text: "?", Buttons: buttons("1", "2", "3", "4", "5", "6", "7")},
		"an empty label":  {Text: "?", Buttons: buttons(" ")},
		"a long label":    {Text: "?", Buttons: buttons(long(41))},
		"two lines":       {Text: "?", Buttons: buttons("a\nb")},
		"one label twice": {Text: "?", Buttons: buttons("Yes", "Yes ")},
		"no kind":         {Text: "?", Buttons: []cowork.Button{{Label: "Yes"}}},
		"a long note":     {Text: "?", Buttons: []cowork.Button{{Label: "Yes", Kind: cowork.ButtonDefault, Note: long(101)}}},
		"two primary": {Text: "?", Buttons: []cowork.Button{
			{Label: "Yes", Kind: cowork.ButtonPrimary}, {Label: "No", Kind: cowork.ButtonPrimary},
		}},
	} {
		assert.ErrorIs(t, q.Check(), cowork.ErrQuestion, name)
	}
}

func TestQuestionCheckAnswer_IsAButtonOrWords(t *testing.T) {
	q := cowork.Question{Text: "Deploy it?", Buttons: buttons("Yes", "No")}
	at := func(i int) *int { return &i }
	assert.NoError(t, q.CheckAnswer(at(0), ""))
	assert.NoError(t, q.CheckAnswer(at(1), ""))
	assert.NoError(t, q.CheckAnswer(nil, "After lunch"))

	assert.ErrorIs(t, q.CheckAnswer(at(2), ""), cowork.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(at(-1), ""), cowork.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(at(0), "and more"), cowork.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(nil, " "), cowork.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(nil, strings.Repeat("x", cowork.MaxAnswerRunes+1)), cowork.ErrAnswer)
}
