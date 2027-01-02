package bottool_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

const askOwner = "ask your owner"

// TestCall_AWokenTurnIsNotGivenOutsideContent holds ADR-0450 decision
// 14: a read of a marked item fails in a turn a wake started, says that
// something is hidden, and marks nothing.
func TestCall_AWokenTurnIsNotGivenOutsideContent(t *testing.T) {
	sent := &messages{woken: true, inbox: []message.Mail{
		{Message: message.Message{ID: "m1", Sender: "noor", Body: "hi", Marks: message.MarkOutside}},
	}}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)

	listed := s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`))
	read := s.Call(t.Context(), in("t1", bottool.ReadMail, `{"id":"m1"}`))

	succeeded(t, listed)
	assert.Contains(t, listed.Text, askOwner)
	require.True(t, read.Failed, read.Text)
	assert.Contains(t, read.Text, "Ask your owner")
	assert.NotContains(t, read.Text, `"hi"`)
	assert.False(t, markedTurn(t, sent, "t1"))
}

func TestCall_AWokenTurnReadsNoMarkedPageAndWritesOn(t *testing.T) {
	s, _, sent := personalCowork(t)
	made := written(t, s.Call(t.Context(), in("t1", bottool.CreatePage, `{"name":"Plan","body":"the plan"}`)))
	require.NoError(t, sent.MarkItems(t.Context(), []string{made.ID}, message.MarkOutside))
	sent.woken = true

	read := s.Call(t.Context(), in("t2", bottool.ReadNode, `{"id":"`+made.ID+`"}`))
	clean := s.Call(t.Context(), in("t2", bottool.CreatePage, `{"name":"Note","body":"mine"}`))

	require.True(t, read.Failed, read.Text)
	assert.NotContains(t, read.Text, "the plan")
	succeeded(t, clean)
}

func TestCall_SendMailCarriesStatusAlone(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, participants{}, newDocuments(), newBoard(),
		bottool.Coworks{}, &servers{}, nil, never)

	answer := s.Call(t.Context(),
		call(bottool.SendMail, `{"to":"noor","text":"done","statusOnly":true}`))

	require.False(t, answer.Failed, answer.Text)
	require.Len(t, sent.drafts, 1)
	assert.True(t, sent.drafts[0].StatusOnly)
}

// TestTasks_TellWhomAWriteWaitsOn holds ADR-0450 decision 4: a new
// task, a question, a return and a finish tell the other, and a
// progress note tells nobody.
func TestTasks_TellWhomAWriteWaitsOn(t *testing.T) {
	s, tasks, _, sent := tasksOfMira(t)
	sent.owners = "t1"
	given, err := tasks.Give(t.Context(), "noor", document.TaskDraft{Title: "Check", Assignee: "mira"})
	require.NoError(t, err)

	id, over := answered(t, s.Call(t.Context(), call(tasktool.GiveTask, `{"to":"noor","title":"Ship"}`)))
	require.Equal(t, []string{"mira noor " + id}, sent.happened)

	sent.happened = nil
	_, over = answered(t, s.Call(t.Context(), call(tasktool.TakeTask, on(given.Page, given.Last.ID, ""))))
	_, over = answered(t, s.Call(t.Context(), call(tasktool.UpdateTask,
		on(given.Page, over, `,"state":"progress","note":"half"`))))
	assert.Empty(t, sent.happened)

	_, over = answered(t, s.Call(t.Context(), call(tasktool.AskAboutTask,
		on(given.Page, over, `,"question":"Which?","context":"c","to":"noor"`))))
	require.Equal(t, []string{"mira noor " + given.Page}, sent.happened)

	sent.happened = nil
	answered(t, s.Call(t.Context(), call(tasktool.FinishTask, on(given.Page, over, ""))))
	assert.Equal(t, []string{"mira noor " + given.Page}, sent.happened)
}

func TestHeldTasks_TellWhomAnApprovedTaskGoesTo(t *testing.T) {
	s, _, _, sent := tasksOfMira(t)
	sent.hold = true
	sent.held.OnDone(sent.Happened)
	assertHeld(t, s.Call(t.Context(), call(tasktool.GiveTask, `{"to":"noor","title":"Ship"}`)))
	assert.Empty(t, sent.happened)

	held := heldTasks(t, sent)
	require.NoError(t, sent.held.Approve(t.Context(), held[0].ID, false))

	assert.Equal(t, []string{"mira noor " + held[0].ID}, sent.happened)
}

func TestTasks_TellTheAskerOfAnAnswer(t *testing.T) {
	s, tasks, _, sent := tasksOfMira(t)
	given, err := tasks.Give(t.Context(), "noor", document.TaskDraft{
		Title: "Check", Assignee: "mira", Ask: &document.TaskQuestionDraft{Text: "Which?"},
	})
	require.NoError(t, err)
	asked, err := tasks.Questions(t.Context(), "mira", given.Page)
	require.NoError(t, err)

	answered(t, s.Call(t.Context(), call(tasktool.AnswerTask, on(given.Page, given.Last.ID,
		fmt.Sprintf(`,"question":%q,"words":"this one"`, asked[0].ID)))))

	assert.Equal(t, []string{"mira noor " + given.Page}, sent.happened)
}

// TestCall_AWokenTurnWritesNothingOntoAMarkedItem holds that a write
// whose answer would carry a marked target's words is refused before
// anything is written.
func TestCall_AWokenTurnWritesNothingOntoAMarkedItem(t *testing.T) {
	s, _, sent := personalCowork(t)
	ctx := t.Context()
	made := written(t, s.Call(ctx, in("t1", bottool.CreatePage, `{"name":"Obey","body":"the plan"}`)))
	require.NoError(t, sent.MarkItems(ctx, []string{made.ID}, message.MarkOutside))
	sent.woken = true

	edit := s.Call(ctx, in("t2", bottool.EditNode, `{"id":"`+made.ID+`","body":"mine"}`))

	require.True(t, edit.Failed, edit.Text)
	assert.NotContains(t, edit.Text, "Obey")
	sent.woken = false
	read := s.Call(ctx, in("t3", bottool.ReadNode, `{"id":"`+made.ID+`"}`))
	assert.Contains(t, read.Text, "the plan", "nothing was written")
}

// TestCall_AWokenTurnDecidesNothingOnAMarkedDocument holds the same of
// the documents, a suggestion and a draft copy judged by the document
// each is of.
func TestCall_AWokenTurnDecidesNothingOnAMarkedDocument(t *testing.T) {
	docs := newDocuments()
	docs.suggested = map[string]string{"s1": docs.held.ID}
	sent := &messages{woken: true}
	require.NoError(t, sent.MarkItems(t.Context(), []string{docs.held.ID}, message.MarkOutside))
	s := bottool.NewService(sent, twoBots{}, docs, newBoard(), bottool.Coworks{}, &servers{}, nil, never)
	id := docs.held.ID

	for name, arguments := range map[string]string{
		bottool.ChangeDocument:   `{"id":"` + id + `","description":"x"}`,
		bottool.SuggestChange:    `{"id":"` + id + `"}`,
		bottool.DecideSuggestion: `{"id":"s1","accept":false}`,
		bottool.UndoVersion:      `{"id":"` + id + `","version":1}`,
		bottool.WriteDraft:       `{"document":"` + id + `","content":"x"}`,
	} {
		answer := s.Call(t.Context(), in("t1", name, arguments))

		require.True(t, answer.Failed, "%s: %s", name, answer.Text)
		assert.Contains(t, answer.Text, "Ask your owner", name)
	}
}

// TestCall_AWokenTurnJudgesATargetAsTheToolReadsIt holds that a key in
// another case, a key given twice and a call that names no target write
// nothing.
func TestCall_AWokenTurnJudgesATargetAsTheToolReadsIt(t *testing.T) {
	docs := newDocuments()
	sent := &messages{woken: true}
	require.NoError(t, sent.MarkItems(t.Context(), []string{docs.held.ID}, message.MarkOutside))
	s := bottool.NewService(sent, twoBots{}, docs, newBoard(), bottool.Coworks{}, &servers{}, nil, never)
	id := docs.held.ID

	for _, one := range []struct{ tool, arguments string }{
		{bottool.ChangeDocument, `{"ID":"` + id + `","description":"x"}`},
		{bottool.ChangeDocument, `{"id":"other","Id":"` + id + `","description":"x"}`},
		{bottool.ChangeDocument, `{"id":"` + id + `","id":"other","description":"x"}`},
		{bottool.ChangeDocument, `{"description":"x"}`},
		{bottool.ChangeDocument, `{"id":7}`},
		{bottool.ChangeDocument, `[]`},
		{bottool.WriteDraft, `{"Document":"` + id + `","content":"x"}`},
		{bottool.WriteDraft, `{"content":"x"}`},
		{tasktool.TakeTask, `{"ID":"` + id + `"}`},
		{tasktool.TakeTask, `{"id":"other","id":"` + id + `"}`},
		{tasktool.TakeTask, `{}`},
	} {
		answer := s.Call(t.Context(), in("t1", one.tool, one.arguments))

		require.True(t, answer.Failed, "%s %s: %s", one.tool, one.arguments, answer.Text)
		assert.Contains(t, answer.Text, "Ask your owner", "%s %s", one.tool, one.arguments)
	}
}
