package bottool

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

var (
	owners = tasktool.Person{ID: participant.OwnerID}
	mira   = tasktool.Person{ID: "mira", Bot: true}
	noor   = tasktool.Person{ID: "noor", Bot: true}
)

// TestAsks_ATaskIsAnothersByWhoAskedAndWhoHandedItOn holds ADR-0451
// decision 12 over whose task a bot with no sandbox is given.
func TestAsks_ATaskIsAnothersByWhoAskedAndWhoHandedItOn(t *testing.T) {
	assign := func(by tasktool.Person) tasktool.Move { return tasktool.Move{Move: tasktool.MoveAssign, By: by} }
	note := tasktool.Move{Move: tasktool.MoveProgress, By: mira}
	// A change of values hands the task on where it names an assignee.
	reassign := func(by tasktool.Person) tasktool.Move { return tasktool.Move{Move: "change", By: by, To: &noor} }
	for name, one := range map[string]struct {
		page  tasktool.Detail
		given bool
	}{
		"the owner's":               {tasktool.Detail{Moves: []tasktool.Move{assign(owners), note}}, true},
		"its own":                   {tasktool.Detail{Moves: []tasktool.Move{assign(noor)}}, true},
		"given in the owner's name": {tasktool.Detail{Moves: []tasktool.Move{assign(mira)}}, false},
		"the owner handed it on":    {tasktool.Detail{Moves: []tasktool.Move{assign(mira), assign(owners)}}, true},
		"never handed on":           {tasktool.Detail{}, true},
		"passed after the owner":    {tasktool.Detail{Moves: []tasktool.Move{assign(owners), assign(mira), assign(noor)}}, false},
		"passed on by another":      {tasktool.Detail{Moves: []tasktool.Move{assign(mira), assign(noor)}}, false},
		"the earlier are unread":    {tasktool.Detail{More: true, Moves: []tasktool.Move{assign(noor)}}, false},
		"the owner's, more unread":  {tasktool.Detail{More: true, Moves: []tasktool.Move{assign(owners), assign(noor)}}, true},
		"the owner reassigned it":   {tasktool.Detail{Moves: []tasktool.Move{assign(mira), reassign(owners)}}, true},
		"a bot reassigned it":       {tasktool.Detail{Moves: []tasktool.Move{assign(owners), reassign(mira)}}, false},
		"a bot changed its values":  {tasktool.Detail{Moves: []tasktool.Move{assign(owners), {Move: "change", By: mira}}}, true},
		"the hand-over is unread":   {tasktool.Detail{More: true, Moves: []tasktool.Move{note}}, false},
	} {
		one.page.Task.RequestedBy = owners
		assert.Equal(t, one.given, asks(Call{Bot: "noor"}, nil, one.page), name)
	}
	assert.False(t, asks(Call{Bot: "noor"}, nil, tasktool.Detail{Task: tasktool.Task{RequestedBy: mira}}))
}

// TestAskedPage_AGivenTaskHoldsNoWordsOfAnothers holds that of a task it
// is given, such a bot reads no note, question or answer of another bot.
func TestAskedPage_AGivenTaskHoldsNoWordsOfAnothers(t *testing.T) {
	answer := tasktool.Answer{By: mira, Label: "a label of mira's", Words: "words of mira's"}
	p := askedPage(Call{Bot: "noor"}, nil, tasktool.Detail{
		Task:  tasktool.Task{Title: "Ship", Last: tasktool.Move{By: mira, Note: "last of mira's"}},
		Moves: []tasktool.Move{{By: mira, Note: "a note of mira's"}, {By: owners, Note: "the owner's note"}},
		Questions: []tasktool.Question{
			{By: mira, Text: "a question of mira's", Buttons: []tasktool.Button{{Label: "go"}}},
			{By: noor, Text: "noor's question", Answer: &answer},
		},
	})

	assert.Equal(t, "Ship", p.Task.Title)
	assert.Equal(t, waiting, p.Task.Last.Note)
	assert.Equal(t, waiting, p.Moves[0].Note)
	assert.Equal(t, "the owner's note", p.Moves[1].Note)
	assert.Equal(t, waiting, p.Questions[0].Text)
	assert.Empty(t, p.Questions[0].Buttons)
	assert.Equal(t, "noor's question", p.Questions[1].Text)
	assert.Equal(t, waiting, p.Questions[1].Answer.Label)
	assert.Empty(t, p.Questions[1].Answer.Words)
	assert.Equal(t, "words of mira's", answer.Words, "the store's own answer is left as it is")
}

// TestAsks_AStartedTaskIsReadOfThoseWhoStartedIt holds that a task's
// request started by one asker gives its words and none of another's, and
// both once both started it.
func TestAsks_AStartedTaskIsReadOfThoseWhoStartedIt(t *testing.T) {
	kit := tasktool.Person{ID: "kit", Bot: true}
	call := Call{Bot: "noor"}
	page := func() tasktool.Detail {
		return tasktool.Detail{
			Task:  tasktool.Task{RequestedBy: mira, Last: tasktool.Move{By: kit, Note: "kit's last"}},
			Moves: []tasktool.Move{{Move: tasktool.MoveAssign, By: mira, Note: "mira's note"}, {By: kit, Note: "kit's note"}},
			Questions: []tasktool.Question{
				{By: mira, Text: "mira's question"},
				{By: kit, Text: "kit's question", Buttons: []tasktool.Button{{Label: "go"}}},
			},
		}
	}
	assert.False(t, asks(call, nil, page()), "not started")
	assert.False(t, asks(call, []string{"kit"}, page()), "asked by one who did not start it")
	assert.True(t, asks(call, []string{"mira"}, page()))

	one := askedPage(call, []string{"mira"}, page())
	assert.Equal(t, "mira's note", one.Moves[0].Note)
	assert.Equal(t, waiting, one.Moves[1].Note)
	assert.Equal(t, "mira's question", one.Questions[0].Text)
	assert.Equal(t, waiting, one.Questions[1].Text)
	assert.Empty(t, one.Questions[1].Buttons)
	assert.Equal(t, waiting, one.Task.Last.Note)

	both := askedPage(call, []string{"kit", "mira"}, page())
	assert.Equal(t, "kit's note", both.Moves[1].Note)
	assert.Equal(t, "kit's question", both.Questions[1].Text)
}
