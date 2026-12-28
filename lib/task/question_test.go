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
	assert.NoError(t, q.CheckAnswer(at(0), ""))
	assert.NoError(t, q.CheckAnswer(at(1), ""))
	assert.NoError(t, q.CheckAnswer(nil, "After lunch"))

	assert.ErrorIs(t, q.CheckAnswer(at(2), ""), task.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(at(-1), ""), task.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(at(0), "and more"), task.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(nil, " "), task.ErrAnswer)
	assert.ErrorIs(t, q.CheckAnswer(nil, strings.Repeat("x", task.MaxAnswerRunes+1)), task.ErrAnswer)
}
