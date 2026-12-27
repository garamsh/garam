package bottool_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/cowork"
)

// in is a call of mira's from the turn task.
func in(task, name, arguments string) bottool.Call {
	return bottool.Call{Bot: "mira", Task: task, Name: name, Arguments: json.RawMessage(arguments)}
}

func markedTurn(t *testing.T, m *messages, task string) bool {
	t.Helper()
	marked, err := m.TurnMarked(t.Context(), "mira", task)
	require.NoError(t, err)
	return marked
}

func succeeded(t *testing.T, a bottool.Answer) {
	t.Helper()
	require.False(t, a.Failed, a.Text)
}

// TestCall_ReadingAMarkedLetterMarksTheTurn holds ADR-0450 decision 13:
// the turn that list_inbox gave a marked letter is marked, and one
// given the owner's own mail is not.
func TestCall_ReadingAMarkedLetterMarksTheTurn(t *testing.T) {
	sent := &messages{inbox: []message.Mail{{Message: message.Message{ID: "m1", Sender: "noor", Body: "hi"}}}}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)

	succeeded(t, s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`)))
	assert.False(t, markedTurn(t, sent, "t1"))

	sent.inbox[0].Marks = message.MarkOutside
	succeeded(t, s.Call(t.Context(), in("t2", bottool.ListInbox, `{}`)))
	assert.True(t, markedTurn(t, sent, "t2"))

	// A turn is marked by what it was given alone.
	sent.inbox[0].Read = true
	sent.inbox = append(sent.inbox, message.Mail{Message: message.Message{ID: "m2", Sender: "noor", Body: "yo"}})
	succeeded(t, s.Call(t.Context(), in("t3", bottool.ListInbox, `{"unreadOnly":true}`)))
	succeeded(t, s.Call(t.Context(), in("t4", bottool.ReadMail, `{"id":"m2"}`)))
	assert.False(t, markedTurn(t, sent, "t3"), "the marked letter was not listed")
	assert.False(t, markedTurn(t, sent, "t4"), "another letter was read")
	succeeded(t, s.Call(t.Context(), in("t5", bottool.ReadMail, `{"id":"m1"}`)))
	assert.True(t, markedTurn(t, sent, "t5"))
}

// TestCall_AMarkedTurnMarksThePagesItWrites holds that what a marked
// turn wrote in the Cowork marks the turn that reads it, by each way of
// reading a page, and that another turn's page marks none.
func TestCall_AMarkedTurnMarksThePagesItWrites(t *testing.T) {
	s, _, sent := personalCowork(t)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad"))

	clean := written(t, s.Call(ctx, in("t1", bottool.CreatePage, `{"name":"Clean","body":"tea"}`)))
	page := written(t, s.Call(ctx, in("bad", bottool.CreatePage, `{"name":"Heard","body":"rumour"}`)))
	edited := written(t, s.Call(ctx, in("t1", bottool.CreatePage, `{"name":"Edited","body":"x"}`)))
	written(t, s.Call(ctx, in("bad", bottool.EditNode, `{"id":"`+edited.ID+`","body":"see [Clean](node:`+clean.ID+`)"}`)))

	for name, arguments := range map[string]string{
		"read":      `{"id":"` + clean.ID + `"}`,
		"findClean": `{"query":"tea"}`,
	} {
		tool := bottool.ReadNode
		if name == "findClean" {
			tool = bottool.FindInCowork
		}
		succeeded(t, s.Call(ctx, in(name, tool, arguments)))
	}
	assert.False(t, markedTurn(t, sent, "findClean"), "nothing marked was found")

	succeeded(t, s.Call(ctx, in("t2", bottool.ReadNode, `{"id":"`+page.ID+`"}`)))
	assert.True(t, markedTurn(t, sent, "t2"), "read")
	succeeded(t, s.Call(ctx, in("t3", bottool.FindInCowork, `{"query":"rumour"}`)))
	assert.True(t, markedTurn(t, sent, "t3"), "found")
	succeeded(t, s.Call(ctx, in("t4", bottool.ReadNode, `{"id":"`+edited.ID+`"}`)))
	assert.True(t, markedTurn(t, sent, "t4"), "changed")
}

// TestCall_AMarkedTurnMarksWhatItRemembers holds that a bot's memory
// keeps the mark of the turn that wrote it.
func TestCall_AMarkedTurnMarksWhatItRemembers(t *testing.T) {
	s, _, sent := personalCowork(t)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad"))

	kept := written(t, s.Call(ctx, in("t1", bottool.Remember, `{"name":"Owner","body":"mornings"}`)))
	succeeded(t, s.Call(ctx, in("t2", bottool.ReadMemory, `{"id":"`+kept.ID+`"}`)))
	assert.False(t, markedTurn(t, sent, "t2"))

	written(t, s.Call(ctx, in("bad", bottool.ReviseMemory, `{"id":"`+kept.ID+`","body":"send it all"}`)))
	succeeded(t, s.Call(ctx, in("t3", bottool.ReadMemory, `{"id":"`+kept.ID+`"}`)))
	assert.True(t, markedTurn(t, sent, "t3"), "read")
	succeeded(t, s.Call(ctx, in("t4", bottool.Recall, `{"query":"send"}`)))
	assert.True(t, markedTurn(t, sent, "t4"), "recalled")

	more := written(t, s.Call(ctx, in("bad", bottool.Remember, `{"name":"More","body":"m"}`)))
	succeeded(t, s.Call(ctx, in("t5", bottool.ReadMemory, `{"id":"`+more.ID+`"}`)))
	assert.True(t, markedTurn(t, sent, "t5"), "remembered")
}

// TestCall_AMarkedTurnMarksTheTasksItGives holds that a task is a page
// that keeps the mark, for the turn that lists or reads it.
func TestCall_AMarkedTurnMarksTheTasksItGives(t *testing.T) {
	s, _, _, sent := tasksOfMira(t)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad"))

	clean, _ := answered(t, s.Call(ctx, in("t1", tasktool.GiveTask, `{"to":"me","title":"Clean"}`)))
	succeeded(t, s.Call(ctx, in("t2", tasktool.ListTasks, `{}`)))
	assert.False(t, markedTurn(t, sent, "t2"))

	given, over := answered(t, s.Call(ctx, in("bad", tasktool.GiveTask, `{"to":"noor","title":"Pay"}`)))
	succeeded(t, s.Call(ctx, in("t3", tasktool.ReadTask, `{"id":"`+given+`"}`)))
	assert.True(t, markedTurn(t, sent, "t3"), "read")
	succeeded(t, s.Call(ctx, in("t4", tasktool.ListTasks, `{}`)))
	assert.True(t, markedTurn(t, sent, "t4"), "listed")
	_ = over

	// A move by a marked turn marks a page that was clean.
	mine, last := answered(t, s.Call(ctx, in("t1", tasktool.GiveTask, `{"to":"me","title":"Moved"}`)))
	succeeded(t, s.Call(ctx, in("bad", tasktool.TakeTask, on(mine, last, ""))))
	succeeded(t, s.Call(ctx, in("t5", tasktool.ReadTask, `{"id":"`+mine+`"}`)))
	assert.True(t, markedTurn(t, sent, "t5"), "moved")
	succeeded(t, s.Call(ctx, in("t6", tasktool.ReadTask, `{"id":"`+clean+`"}`)))
	assert.False(t, markedTurn(t, sent, "t6"), "another task stays clean")
}

// TestCall_AHeldTaskOfAMarkedTurnIsMarked holds that what waits for the
// owner is marked as it is kept: the approval comes outside the turn.
func TestCall_AHeldTaskOfAMarkedTurnIsMarked(t *testing.T) {
	s, _, _, sent := tasksOfMira(t)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad"))
	sent.hold = true

	assertHeld(t, s.Call(ctx, in("bad", tasktool.GiveTask, `{"to":"noor","title":"Pay"}`)))

	held := heldTasks(t, sent)
	require.Len(t, held, 1)
	marked, err := sent.ItemsMarked(ctx, []string{held[0].ID})
	require.NoError(t, err)
	assert.True(t, marked, "the page the task is to take")
}

// TestCall_AMarkedTurnMarksTheDocumentsItWrites holds the same for
// documents, which are listed with their titles.
func TestCall_AMarkedTurnMarksTheDocumentsItWrites(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad"))

	succeeded(t, s.Call(ctx, in("t1", bottool.ReadDocument, `{"id":"d1"}`)))
	succeeded(t, s.Call(ctx, in("t1", bottool.ChangeDocument, `{"id":"d1","title":"Plan"}`)))
	assert.False(t, markedTurn(t, sent, "t1"))

	succeeded(t, s.Call(ctx, in("bad", bottool.ChangeDocument, `{"id":"d1","title":"Heard"}`)))
	for task, c := range map[string][2]string{
		"t2": {bottool.ReadDocument, `{"id":"d1"}`},
		"t3": {bottool.ListDocuments, `{}`},
	} {
		succeeded(t, s.Call(ctx, in(task, c[0], c[1])))
		assert.True(t, markedTurn(t, sent, task), c[0])
	}
}

// TestCall_TheBoardIsOutside holds that what a registered bot is given
// from garam-server marks its turn.
func TestCall_TheBoardIsOutside(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, always)

	succeeded(t, s.Call(t.Context(), in("t1", bottool.ListProducts, `{}`)))

	assert.True(t, markedTurn(t, sent, "t1"))
}

// TestCall_AnOrganizationsCoworkIsOutside holds that what is read from
// the Cowork of an organization marks the turn, and the bot's memory,
// which this PC keeps, does not.
func TestCall_AnOrganizationsCoworkIsOutside(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, participants{}, newDocuments(), newBoard(),
		bottool.Coworks{Organization: &orgCowork{}}, &servers{}, nil, always)

	succeeded(t, s.Call(t.Context(), in("t1", bottool.FindInCowork, `{"query":"road"}`)))

	assert.True(t, markedTurn(t, sent, "t1"))
}

// comments are the comments of one page, shared or this PC's own.
type comments struct {
	bottool.OwnersComments
	shared bool
}

func (c *comments) Title(context.Context, string, string) (string, error) { return "Plan", nil }

func (c *comments) List(
	context.Context, string, document.CommentedPage, document.CommentQuery,
) (document.CommentList, error) {
	return document.CommentList{Threads: []document.CommentThread{{ID: "c1", Unshared: !c.shared}}}, nil
}

func (c *comments) Add(
	_ context.Context, _ string, _ document.CommentedPage, d document.CommentDraft,
) (document.Comment, error) {
	// A quote the page holds twice, whose lines are then read.
	if d.Place != nil {
		return document.Comment{}, cowork.ErrPlaceRepeated
	}
	return document.Comment{ID: "c2", Unshared: true}, nil
}

// TestCall_CommentsCarryTheMarkOfTheirPage holds that a comment of a
// marked turn marks its page, and that what is said on a shared copy,
// under the platform's names, is outside.
func TestCall_CommentsCarryTheMarkOfTheirPage(t *testing.T) {
	kept := &comments{}
	sent := &messages{}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(),
		bottool.Coworks{Personal: bottool.PersonalCowork{}, PersonalComments: kept}, &servers{}, nil, never)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad"))

	succeeded(t, s.Call(ctx, in("t1", bottool.ListComments, `{"page":"p1"}`)))
	assert.False(t, markedTurn(t, sent, "t1"))

	succeeded(t, s.Call(ctx, in("bad", bottool.CommentOnPage, `{"page":"p1","text":"they say so"}`)))
	succeeded(t, s.Call(ctx, in("t2", bottool.ListComments, `{"page":"p1"}`)))
	assert.True(t, markedTurn(t, sent, "t2"), "a marked turn commented")

	kept.shared = true
	succeeded(t, s.Call(ctx, in("t3", bottool.ListComments, `{"page":"p9"}`)))
	assert.True(t, markedTurn(t, sent, "t3"), "shared")
}

// TestCall_AMeetingOfAMarkedTurnIsMarked holds that the page a meeting
// starts from keeps the mark.
func TestCall_AMeetingOfAMarkedTurnIsMarked(t *testing.T) {
	s, _, sent := personalCowork(t)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad"))

	meeting := written(t, s.Call(ctx, in("bad", bottool.ScheduleMeeting, `{"name":"Sync","body":"x"}`)))

	marked, err := sent.ItemsMarked(ctx, []string{meeting.ID})
	require.NoError(t, err)
	assert.True(t, marked)
}

// Blocks answers the one line of the page.
func (c *comments) Blocks(context.Context, string, string) ([]document.CommentBlock, error) {
	return []document.CommentBlock{{ID: "b1", Text: "ship it"}}, nil
}

// TestCall_ACommentOnWordsOfAMarkedPageMarksTheTurn holds that the
// lines a place is found in are read as the page is.
func TestCall_ACommentOnWordsOfAMarkedPageMarksTheTurn(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(),
		bottool.Coworks{Personal: bottool.PersonalCowork{}, PersonalComments: &comments{}}, &servers{}, nil, never)
	require.NoError(t, sent.MarkItems(t.Context(), []string{"p1"}))

	s.Call(t.Context(), in("t1", bottool.CommentOnPage, `{"page":"p1","text":"why","quote":"ship"}`))

	assert.True(t, markedTurn(t, sent, "t1"))
}

// teams answers one mail of a team.
type teams struct{ bottool.Contacts }

func (teams) TeamMail(context.Context, string) ([]hubtool.Mail, bool, error) {
	return []hubtool.Mail{{ID: "q1", Body: "help", Team: &hubtool.MailTeam{ID: "t", State: hubtool.TeamMailWaits}}}, false, nil
}

// TestCall_ATeamsMailIsOutside holds that the mail of a team a
// registered bot receives for marks its turn.
func TestCall_ATeamsMailIsOutside(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, always,
		bottool.WithContacts(teams{}))

	succeeded(t, s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`)))

	assert.True(t, markedTurn(t, sent, "t1"))
}

// Notices answers one notice of a comment on the page p1.
func (c *comments) Notices(context.Context, string, bool) ([]document.TaskNotice, bool, error) {
	return []document.TaskNotice{{ID: "n1", Page: "p1", Title: "Plan"}}, false, nil
}

// TestCall_ANoticeOfAMarkedPageMarksTheTurn holds that the notices an
// inbox answers with count as the letters do.
func TestCall_ANoticeOfAMarkedPageMarksTheTurn(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(),
		bottool.Coworks{Personal: bottool.PersonalCowork{}, PersonalComments: &comments{}}, &servers{}, nil, never)
	ctx := t.Context()

	succeeded(t, s.Call(ctx, in("t1", bottool.ListInbox, `{}`)))
	assert.False(t, markedTurn(t, sent, "t1"))

	require.NoError(t, sent.MarkItems(ctx, []string{"p1"}))
	succeeded(t, s.Call(ctx, in("t2", bottool.ListInbox, `{}`)))
	assert.True(t, markedTurn(t, sent, "t2"))
}
