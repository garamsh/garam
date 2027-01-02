package task_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/lib/task"
)

func buttons(labels ...string) []task.Button {
	out := []task.Button{}
	for _, l := range labels {
		out = append(out, task.Button{Label: l, Kind: task.ButtonDefault})
	}
	return out
}

func TestQuestionCheck_HoldsItsLimits(t *testing.T) {
	long := func(n int) string { return strings.Repeat("가", n) }
	for name, q := range map[string]task.Question{
		"no buttons": {Text: "What next?"},
		"each kind": {Text: "Deploy it?", Buttons: []task.Button{
			{Label: "Deploy", Kind: task.ButtonPrimary, Note: "to everyone"},
			{Label: "Later", Kind: task.ButtonDefault},
			{Label: "Undo", Kind: task.ButtonDanger},
		}},
		"as long as it may be": {Text: long(200), Buttons: append(buttons("1", "2", "3", "4", "5"),
			task.Button{Label: long(40), Kind: task.ButtonDanger, Note: long(100)})},
	} {
		assert.NoError(t, q.Check(), name)
	}
	for name, q := range map[string]task.Question{
		"no words":        {Text: " \n"},
		"too long":        {Text: long(201)},
		"seven buttons":   {Text: "?", Buttons: buttons("1", "2", "3", "4", "5", "6", "7")},
		"an empty label":  {Text: "?", Buttons: buttons(" ")},
		"a long label":    {Text: "?", Buttons: buttons(long(41))},
		"two lines":       {Text: "?", Buttons: buttons("a\nb")},
		"one label twice": {Text: "?", Buttons: buttons("Yes", "Yes ")},
		"no kind":         {Text: "?", Buttons: []task.Button{{Label: "Yes"}}},
		"a long note":     {Text: "?", Buttons: []task.Button{{Label: "Yes", Kind: task.ButtonDefault, Note: long(101)}}},
		"two primary": {Text: "?", Buttons: []task.Button{
			{Label: "Yes", Kind: task.ButtonPrimary}, {Label: "No", Kind: task.ButtonPrimary},
		}},
	} {
		assert.ErrorIs(t, q.Check(), task.ErrQuestion, name)
	}
}

func TestQuestionCheckAnswer_IsAButtonOrWords(t *testing.T) {
	q := task.Question{Text: "Deploy it?", Buttons: buttons("Yes", "No")}
	at := func(i int) *int { return &i }
	assert.NoError(t, q.CheckAnswer(at(0), nil, ""))
	assert.NoError(t, q.CheckAnswer(at(1), nil, ""))
	assert.NoError(t, q.CheckAnswer(nil, nil, "After lunch"))

	assert.ErrorIs(t, q.CheckAnswer(at(2), nil, ""), task.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(at(-1), nil, ""), task.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(at(0), nil, "and more"), task.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(nil, nil, " "), task.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(nil, nil, strings.Repeat("x", task.MaxAnswerRunes+1)), task.ErrAnswer)
}

func TestQuestionCheck_HoldsContextAndMultiple(t *testing.T) {
	two := []task.Button{{Label: "A", Kind: task.ButtonPrimary}, {Label: "B", Kind: task.ButtonPrimary}}
	assert.NoError(t, task.Question{Text: "?", Context: strings.Repeat("가", 400), Buttons: buttons("A")}.Check())
	assert.NoError(t, task.Question{Text: "?", Buttons: two, Multiple: true}.Check())
	for name, q := range map[string]task.Question{
		"too long":                  {Text: "?", Context: strings.Repeat("가", 401)},
		"blank":                     {Text: "?", Context: " "},
		"an address":                {Text: "?", Context: "see https://example.com"},
		"a bare host":               {Text: "?", Context: "see www.example.com"},
		"a link":                    {Text: "?", Context: "see [it](page)"},
		"a tag":                     {Text: "?", Context: "<img src=x>"},
		"a turned direction":        {Text: "?", Context: "a\u202eb"},
		"several of no button":      {Text: "?", Multiple: true},
		"two suggested of a single": {Text: "?", Buttons: two},
	} {
		assert.ErrorIs(t, q.Check(), task.ErrQuestion, name)
	}
}

func TestQuestionCheckAnswer_TakesSeveralOfAMultipleAlone(t *testing.T) {
	single := task.Question{Text: "?", Buttons: buttons("A", "B")}
	many := task.Question{Text: "?", Buttons: buttons("A", "B"), Multiple: true}
	at := func(i int) *int { return &i }

	assert.NoError(t, many.CheckAnswer(nil, []int{1, 0}, ""))
	assert.NoError(t, many.CheckAnswer(at(1), nil, ""), "an app that knows no multiple")
	for name, err := range map[string]error{
		"a single question": single.CheckAnswer(nil, []int{0}, ""),
		"twice":             many.CheckAnswer(nil, []int{0, 0}, ""),
		"no such place":     many.CheckAnswer(nil, []int{2}, ""),
		"an empty list":     many.CheckAnswer(nil, []int{}, ""),
		"with a button":     many.CheckAnswer(at(0), []int{1}, ""),
		"with words":        many.CheckAnswer(nil, []int{0}, "and"),
	} {
		assert.ErrorIs(t, err, task.ErrAnswer, name)
	}

	button, picks := many.Picked(nil, []int{1, 0})
	assert.Nil(t, button)
	assert.Equal(t, []int{0, 1}, picks)
	button, picks = many.Picked(at(1), nil)
	assert.Equal(t, at(1), button)
	assert.Equal(t, []int{1}, picks)
	button, picks = many.Picked(nil, nil)
	assert.Nil(t, button)
	assert.Nil(t, picks, "words")
	button, picks = single.Picked(at(1), nil)
	assert.Equal(t, at(1), button)
	assert.Nil(t, picks)
}
