package bottool_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
)

// withheld begins what a list says in place of a marked item's words.
const withheld = "[Hidden: it came from outside."

// in is a call of mira's from the turn task.
func in(task, name, arguments string) bottool.Call {
	return bottool.Call{Bot: "mira", Task: task, Name: name, Arguments: json.RawMessage(arguments)}
}

func markedTurn(t *testing.T, m *messages, task string) bool {
	t.Helper()
	marked, err := m.TurnMarked(t.Context(), "mira", task)
	require.NoError(t, err)
	return marked.Outside()
}

func succeeded(t *testing.T, a bottool.Answer) {
	t.Helper()
	require.False(t, a.Failed, a.Text)
}

// TestCall_ReadingAMarkedLetterMarksTheTurn holds ADR-0450 decision 13:
// list_inbox withholds a marked letter and marks nothing, and
// read_mail gives it and marks the turn.
func TestCall_ReadingAMarkedLetterMarksTheTurn(t *testing.T) {
	sent := &messages{inbox: []message.Mail{{Message: message.Message{ID: "m1", Sender: "noor", Body: "hi"}}}}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)

	succeeded(t, s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`)))
	assert.False(t, markedTurn(t, sent, "t1"))

	sent.inbox[0].Marks = message.MarkOutside
	listed := s.Call(t.Context(), in("t2", bottool.ListInbox, `{}`))
	succeeded(t, listed)
	assert.Contains(t, listed.Text, withheld)
	assert.NotContains(t, listed.Text, `"hi"`)
	assert.False(t, markedTurn(t, sent, "t2"), "nothing of the letter was given")
	read := s.Call(t.Context(), in("t3", bottool.ReadMail, `{"id":"m1"}`))
	succeeded(t, read)
	assert.Contains(t, read.Text, "hi")
	assert.True(t, markedTurn(t, sent, "t3"))
}

// TestCall_AMarkedTurnMarksThePagesItWrites holds that what a marked
// turn wrote in the Cowork marks the turn that reads it, by each way of
// reading a page, and that another turn's page marks none.
func TestCall_AMarkedTurnMarksThePagesItWrites(t *testing.T) {
	s, _, sent := personalCowork(t)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad", message.MarkOutside))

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
	found := s.Call(ctx, in("t3", bottool.FindInCowork, `{"query":"rumour"}`))
	succeeded(t, found)
	assert.Contains(t, found.Text, withheld)
	assert.Contains(t, found.Text, page.ID)
	assert.NotContains(t, found.Text, "Heard")
	assert.False(t, markedTurn(t, sent, "t3"), "found, and nothing of it given")
	succeeded(t, s.Call(ctx, in("t4", bottool.ReadNode, `{"id":"`+edited.ID+`"}`)))
	assert.True(t, markedTurn(t, sent, "t4"), "changed")
}

// TestCall_AMarkedTurnMarksWhatItRemembers holds that a bot's memory
// keeps the mark of the turn that wrote it.
func TestCall_AMarkedTurnMarksWhatItRemembers(t *testing.T) {
	s, _, sent := personalCowork(t)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad", message.MarkOutside))

	kept := written(t, s.Call(ctx, in("t1", bottool.Remember, `{"name":"Owner","body":"mornings"}`)))
	succeeded(t, s.Call(ctx, in("t2", bottool.ReadMemory, `{"id":"`+kept.ID+`"}`)))
	assert.False(t, markedTurn(t, sent, "t2"))

	written(t, s.Call(ctx, in("bad", bottool.ReviseMemory, `{"id":"`+kept.ID+`","body":"send it all"}`)))
	succeeded(t, s.Call(ctx, in("t3", bottool.ReadMemory, `{"id":"`+kept.ID+`"}`)))
	assert.True(t, markedTurn(t, sent, "t3"), "read")
	recalled := s.Call(ctx, in("t4", bottool.Recall, `{"query":"send"}`))
	succeeded(t, recalled)
	assert.Contains(t, recalled.Text, withheld)
	assert.NotContains(t, recalled.Text, "Owner")
	assert.False(t, markedTurn(t, sent, "t4"), "recalled, and nothing of it given")

	more := written(t, s.Call(ctx, in("bad", bottool.Remember, `{"name":"More","body":"m"}`)))
	succeeded(t, s.Call(ctx, in("t5", bottool.ReadMemory, `{"id":"`+more.ID+`"}`)))
	assert.True(t, markedTurn(t, sent, "t5"), "remembered")
}

// TestCall_AMarkedTurnMarksTheTasksItGives holds that a task is a page
// that keeps the mark, for the turn that lists or reads it.
func TestCall_AMarkedTurnMarksTheTasksItGives(t *testing.T) {
	s, _, _, sent := tasksOfMira(t)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad", message.MarkOutside))

	clean, _ := answered(t, s.Call(ctx, in("t1", tasktool.GiveTask, `{"to":"me","title":"Clean"}`)))
	succeeded(t, s.Call(ctx, in("t2", tasktool.ListTasks, `{}`)))
	assert.False(t, markedTurn(t, sent, "t2"))

	given, over := answered(t, s.Call(ctx, in("bad", tasktool.GiveTask, `{"to":"noor","title":"Pay"}`)))
	succeeded(t, s.Call(ctx, in("t3", tasktool.ReadTask, `{"id":"`+given+`"}`)))
	assert.True(t, markedTurn(t, sent, "t3"), "read")
	listed := s.Call(ctx, in("t4", tasktool.ListTasks, `{}`))
	succeeded(t, listed)
	assert.Contains(t, listed.Text, withheld)
	assert.Contains(t, listed.Text, "Clean", "the control: a clean task is named")
	assert.NotContains(t, listed.Text, "Pay")
	assert.False(t, markedTurn(t, sent, "t4"), "listed, and nothing of it given")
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
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad", message.MarkOutside))
	sent.hold = true

	assertHeld(t, s.Call(ctx, in("bad", tasktool.GiveTask, `{"to":"noor","title":"Pay"}`)))

	held := heldTasks(t, sent)
	require.Len(t, held, 1)
	marked, err := sent.ItemsMarked(ctx, []string{held[0].ID})
	require.NoError(t, err)
	assert.True(t, marked.Outside(), "the page the task is to take")
}

// TestCall_AMarkedTurnMarksTheDocumentsItWrites holds the same for
// documents, which are listed with their titles.
func TestCall_AMarkedTurnMarksTheDocumentsItWrites(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad", message.MarkOutside))

	succeeded(t, s.Call(ctx, in("t1", bottool.ReadDocument, `{"id":"d1"}`)))
	succeeded(t, s.Call(ctx, in("t1", bottool.ChangeDocument, `{"id":"d1","title":"Plan"}`)))
	assert.False(t, markedTurn(t, sent, "t1"))

	succeeded(t, s.Call(ctx, in("bad", bottool.ChangeDocument, `{"id":"d1","title":"Heard"}`)))
	listed := s.Call(ctx, in("t2", bottool.ListDocuments, `{}`))
	succeeded(t, listed)
	assert.Contains(t, listed.Text, withheld)
	assert.NotContains(t, listed.Text, "next steps")
	assert.False(t, markedTurn(t, sent, "t2"))
	for _, name := range []string{bottool.ReadDocument, bottool.ListSuggestions, bottool.ListVersions} {
		succeeded(t, s.Call(ctx, in(name, name, `{"id":"d1"}`)))
		assert.True(t, markedTurn(t, sent, name), name)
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
	// rows are answered in place of the one notice.
	rows []bottool.Notice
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
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad", message.MarkOutside))

	succeeded(t, s.Call(ctx, in("t1", bottool.ListComments, `{"page":"p1"}`)))
	assert.False(t, markedTurn(t, sent, "t1"))

	succeeded(t, s.Call(ctx, in("bad", bottool.CommentOnPage, `{"page":"p1","text":"they say so"}`)))
	succeeded(t, s.Call(ctx, in("t2", bottool.ListComments, `{"page":"p1"}`)))
	assert.True(t, markedTurn(t, sent, "t2"), "a marked turn commented")
	succeeded(t, s.Call(ctx, in("t4", bottool.ListComments, `{"page":"p1","thread":"c1","unshared":true}`)))
	assert.True(t, markedTurn(t, sent, "t4"), "one conversation read")

	kept.shared = true
	succeeded(t, s.Call(ctx, in("t3", bottool.ListComments, `{"page":"p9"}`)))
	assert.True(t, markedTurn(t, sent, "t3"), "shared")
}

// TestCall_AMeetingOfAMarkedTurnIsMarked holds that the page a meeting
// starts from keeps the mark.
func TestCall_AMeetingOfAMarkedTurnIsMarked(t *testing.T) {
	s, _, sent := personalCowork(t)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad", message.MarkOutside))

	meeting := written(t, s.Call(ctx, in("bad", bottool.ScheduleMeeting, `{"name":"Sync","body":"x"}`)))

	marked, err := sent.ItemsMarked(ctx, []string{meeting.ID})
	require.NoError(t, err)
	assert.True(t, marked.Outside())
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
	require.NoError(t, sent.MarkItems(t.Context(), []string{"p1"}, message.MarkOutside))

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
func (c *comments) Notices(context.Context, string, bool) ([]bottool.Notice, bool, error) {
	if c.rows != nil {
		return c.rows, false, nil
	}
	return []bottool.Notice{{ID: "n1", Page: "p1", Title: "Plan"}}, false, nil
}

// TestCall_ANoticeOfAMarkedPageHasItsTitleWithheld holds that the
// notices an inbox answers with are a list as the letters are.
func TestCall_ANoticeOfAMarkedPageHasItsTitleWithheld(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(),
		bottool.Coworks{Personal: bottool.PersonalCowork{}, PersonalComments: &comments{}}, &servers{}, nil, never)
	ctx := t.Context()

	clean := s.Call(ctx, in("t1", bottool.ListInbox, `{}`))
	succeeded(t, clean)
	assert.Contains(t, clean.Text, "Plan")

	require.NoError(t, sent.MarkItems(ctx, []string{"p1"}, message.MarkOutside))
	marked := s.Call(ctx, in("t2", bottool.ListInbox, `{}`))
	succeeded(t, marked)
	assert.Contains(t, marked.Text, withheld)
	assert.NotContains(t, marked.Text, "Plan")
	assert.False(t, markedTurn(t, sent, "t2"))
}

// TestCall_AWriteWhoseMarkIsNotKeptIsNotMade holds that what a marked
// turn writes is marked first.
func TestCall_AWriteWhoseMarkIsNotKeptIsNotMade(t *testing.T) {
	s, store, sent := personalCowork(t)
	documents := newDocuments()
	said := &comments{}
	others := bottool.NewService(sent, twoBots{}, documents, newBoard(),
		bottool.Coworks{Personal: bottool.PersonalCowork{}, PersonalComments: said}, &servers{}, nil, never)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad", message.MarkOutside))
	sent.markFails = errors.New("the disk is full")

	for _, name := range []string{bottool.CreatePage, bottool.ScheduleMeeting, bottool.Remember} {
		assert.True(t, s.Call(ctx, in("bad", name, `{"name":"Heard","body":"rumour"}`)).Failed, name)
	}
	for name, arguments := range map[string]string{
		bottool.ChangeDocument: `{"id":"d1","title":"Heard"}`,
		bottool.CreateDocument: `{"title":"Heard","format":"md","content":""}`,
		bottool.CommentOnPage:  `{"page":"p1","text":"they say so"}`,
	} {
		a := others.Call(ctx, in("bad", name, arguments))
		assert.True(t, a.Failed, name)
		assert.Contains(t, a.Text, "the disk is full", name)
	}

	found, err := store.Search(ctx, "", "rumour")
	require.NoError(t, err)
	assert.Empty(t, found, "no page was written")
	assert.Empty(t, documents.writers, "no document was written")
}

// sharedRoad is an organization's Cowork of one marked-by-nobody page.
type sharedRoad struct{ bottool.Cowork }

var road = document.Node{ID: "n1", Name: "Roadmap", Type: document.NodePage, Path: "Plans/Roadmap", Body: "ship"}

func (sharedRoad) Children(context.Context, string, string) ([]document.Node, error) {
	return []document.Node{road}, nil
}

func (sharedRoad) Node(context.Context, string, string) (document.Node, error) { return road, nil }

func (sharedRoad) Search(context.Context, string, string, string) ([]document.Node, error) {
	return []document.Node{road}, nil
}

func (sharedRoad) Backlinks(context.Context, string, string) ([]document.Node, error) {
	return nil, nil
}

func (sharedRoad) Create(context.Context, string, document.NodeDraft) (document.Node, error) {
	return road, nil
}

func (sharedRoad) Change(context.Context, string, string, document.NodeChange) (document.Node, error) {
	return road, nil
}

// answeringTasks are an organization's tasks that answer a list, a page
// and an answered question.
type answeringTasks struct{ *orgTasks }

func (a answeringTasks) As(string, string) tasktool.Tasks { return a }

func (answeringTasks) List(context.Context, bool) (tasktool.List, error) {
	return tasktool.List{Tasks: []tasktool.Task{{ID: "t9", Title: "Ship"}}}, nil
}

func (answeringTasks) Read(context.Context, string) (tasktool.Detail, error) {
	return tasktool.Detail{Task: tasktool.Task{ID: "t9", Title: "Ship"}}, nil
}

func (answeringTasks) Answer(context.Context, string, string, tasktool.AnswerDraft) (tasktool.Task, error) {
	return tasktool.Task{ID: "t9", Title: "Ship"}, nil
}

// TestCall_WhatAnOrganizationsToolsAnswerIsGivenAndMarks holds that a
// registered bot is given what garam-server holds as it is, lists too,
// and that each such answer marks the turn.
func TestCall_WhatAnOrganizationsToolsAnswerIsGivenAndMarks(t *testing.T) {
	for name, arguments := range map[string]string{
		bottool.FindInCowork: `{}`,
		bottool.ReadNode:     `{"id":"n1","follow":true}`,
		bottool.CreatePage:   `{"name":"Roadmap","body":"ship"}`,
		bottool.EditNode:     `{"id":"n1","body":"ship"}`,
		bottool.ListComments: `{"page":"n1"}`,
		bottool.ListInbox:    `{}`,
		tasktool.ListTasks:   `{}`,
		tasktool.ReadTask:    `{"id":"t9"}`,
		tasktool.GiveTask:    `{"to":"me","title":"Ship"}`,
		tasktool.AnswerTask:  `{"id":"t9","question":"q1","button":0,"over":"e1"}`,
	} {
		sent := &messages{owners: "t1"}
		s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{
			Organization: sharedRoad{}, OrganizationTasks: answeringTasks{&orgTasks{}},
			OrganizationComments: &comments{shared: true, rows: []bottool.Notice{{ID: "n1", Title: "Plan", Outside: true}}},
		}, &servers{}, nil, always)

		a := s.Call(t.Context(), in("t1", name, arguments))

		require.False(t, a.Failed, "%s: %s", name, a.Text)
		assert.NotContains(t, a.Text, withheld, name)
		assert.True(t, markedTurn(t, sent, "t1"), name)
	}
}

// saidTasks are an organization's tasks of which garam-server says
// whether outside words are in what they answer.
type saidTasks struct {
	answeringTasks
	outside, titled bool
}

func (s saidTasks) As(string, string) tasktool.Tasks { return s }

func (s saidTasks) Outside() bool { return s.outside }

func (s saidTasks) Titled() bool { return s.titled }

// TestCall_AnOrganizationsTasksMarkAsGaramSays holds ADR-0481 decision 17
// for a list, a read and a write, and that work given to the bot is given
// a task that a marked turn of this PC wrote, which garam-server judged.
func TestCall_AnOrganizationsTasksMarkAsGaramSays(t *testing.T) {
	for name, arguments := range map[string]string{
		tasktool.ListTasks:  `{}`,
		tasktool.ReadTask:   `{"id":"t9"}`,
		tasktool.AnswerTask: `{"id":"t9","question":"q1","button":0,"over":"e1"}`,
	} {
		for _, outside := range []bool{false, true} {
			sent := &messages{owners: "t1"}
			s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(),
				bottool.Coworks{OrganizationTasks: saidTasks{answeringTasks{&orgTasks{}}, outside, false}}, &servers{}, nil, always)
			succeeded(t, s.Call(t.Context(), in("t1", name, arguments)))
			assert.Equal(t, outside, markedTurn(t, sent, "t1"), "%s, outside: %t", name, outside)
		}
	}

	// What this PC marked itself counts beside what garam says.
	for name, arguments := range map[string]string{
		tasktool.ListTasks: `{}`, tasktool.ReadTask: `{"id":"t9"}`, bottool.ListInbox: `{}`,
	} {
		sent := &messages{work: true, items: map[string]message.Marks{"t9": message.MarkOutside}}
		s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), orgWords(false, false), &servers{}, nil, always)
		succeeded(t, s.Call(t.Context(), in("t1", name, arguments)))
		assert.True(t, markedTurn(t, sent, "t1"), name)
	}
}

// orgWords are the task t9 of an organization and the one row of
// the bot's Inbox, which is of it, with what is said of their words.
func orgWords(outside, titled bool) bottool.Coworks {
	return bottool.Coworks{
		OrganizationTasks:    saidTasks{answeringTasks{&orgTasks{}}, outside, titled},
		OrganizationComments: &comments{rows: []bottool.Notice{{ID: "n1", Task: "t9", Title: "Ship", Outside: outside}}},
	}
}

// TestCall_TheInboxOfAnOrganizationMarksAsGaramSays holds ADR-0481
// decision 17 for the rows of list_inbox.
func TestCall_TheInboxOfAnOrganizationMarksAsGaramSays(t *testing.T) {
	for _, outside := range []bool{false, true} {
		sent := &messages{}
		s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), orgWords(outside, false), &servers{}, nil, always)
		answer := s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`))
		succeeded(t, answer)
		assert.Contains(t, answer.Text, "Ship")
		assert.Equal(t, outside, markedTurn(t, sent, "t1"))
	}
}

// TestCall_WhatATaskLinksIsNamedUnmarkedInWorkGaramHoldsApart holds that
// the title of a link marks every turn but one of given work whose run
// the call names, in which garam names no marked page.
func TestCall_WhatATaskLinksIsNamedUnmarkedInWorkGaramHoldsApart(t *testing.T) {
	for name, c := range map[string]struct {
		apart, named, outside, want bool
	}{
		"given work":                          {apart: true, named: true},
		"given work that names no run":        {apart: true, want: true},
		"a run of the owner's":                {named: true, want: true},
		"given work with a marked task in it": {apart: true, named: true, outside: true, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			sent := &messages{apart: c.apart, work: c.apart}
			s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), orgWords(c.outside, true), &servers{}, nil, always,
				bottool.WithRuns(func(ctx context.Context, _, _ string) (context.Context, error) {
					if !c.named {
						return ctx, nil
					}
					return botrun.WithID(ctx, "run-1"), nil
				}))
			succeeded(t, s.Call(t.Context(), in("t1", tasktool.ReadTask, `{"id":"t9"}`)))
			assert.Equal(t, c.want, markedTurn(t, sent, "t1"))
		})
	}
}

// TestCall_ABotWithNoSandboxReadsNoOrganizationsWords holds ADR-0451
// decision 12 for what bears no mark too.
func TestCall_ABotWithNoSandboxReadsNoOrganizationsWords(t *testing.T) {
	for name, arguments := range map[string]string{
		tasktool.ListTasks: `{}`, tasktool.ReadTask: `{"id":"t9"}`, bottool.ListInbox: `{}`,
	} {
		for _, open := range []bool{false, true} {
			s := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(), orgWords(false, false), &servers{}, nil, always,
				bottool.WithUnisolated(func(context.Context, string) (bool, error) { return open, nil }))
			answer := s.Call(t.Context(), in("t1", name, arguments))
			assert.Equal(t, !open, strings.Contains(answer.Text, "Ship"), "%s: %s", name, answer.Text)
			assert.Equal(t, open, strings.Contains(answer.Text, "something waits for your owner"), "%s: %s", name, answer.Text)
		}
	}
}

// TestCall_TheMemoryOfARegisteredBotIsNotOutside holds that the
// memory of a registered bot, which this PC keeps, marks nothing.
func TestCall_TheMemoryOfARegisteredBotIsNotOutside(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	sent := &messages{}
	s := bottool.NewService(sent, participants{}, newDocuments(), newBoard(),
		bottool.Coworks{Organization: bottool.PersonalCowork{Nodes: store}}, &servers{}, nil, always)

	kept := written(t, s.Call(t.Context(), in("t1", bottool.Remember, `{"name":"Owner","body":"mornings"}`)))
	succeeded(t, s.Call(t.Context(), in("t1", bottool.ReadMemory, `{"id":"`+kept.ID+`"}`)))
	succeeded(t, s.Call(t.Context(), in("t1", bottool.Recall, `{"query":"morn"}`)))

	assert.False(t, markedTurn(t, sent, "t1"))
}

// TestCall_ACanvasOfAMarkedDocumentMarksTheTurn holds it for the two
// tools that read a canvas.
func TestCall_ACanvasOfAMarkedDocumentMarksTheTurn(t *testing.T) {
	sent := &messages{}
	s := bottool.NewService(sent, participants{}, canvasDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never)
	require.NoError(t, sent.MarkItems(t.Context(), []string{"d1"}, message.MarkOutside))

	for name, arguments := range map[string]string{
		bottool.ReadCanvas:       `{"id":"d1"}`,
		bottool.ExportCanvasPage: `{"id":"d1","page":"p1"}`,
	} {
		succeeded(t, s.Call(t.Context(), in(name, name, arguments)))
		assert.True(t, markedTurn(t, sent, name), name)
	}
}

// TestCall_AHeldMoveOfAMarkedTurnMarksItsPage holds that what waits for
// the owner is marked as it is kept: the page to be moved.
func TestCall_AHeldMoveOfAMarkedTurnMarksItsPage(t *testing.T) {
	s, _, _, sent := tasksOfMira(t)
	ctx := t.Context()
	sent.owners = "t1"
	mine, last := answered(t, s.Call(ctx, in("t1", tasktool.GiveTask, `{"to":"me","title":"Ship"}`)))
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad", message.MarkOutside))
	sent.hold = true

	assertHeld(t, s.Call(ctx, in("bad", tasktool.AskAboutTask, on(mine, last, `,"question":"Which?","context":"c","to":"noor"`))))

	marked, err := sent.ItemsMarked(ctx, []string{mine})
	require.NoError(t, err)
	assert.True(t, marked.Outside())
}

// found are an organization's contacts that find one.
type found struct{ *organization }

func (found) Find(context.Context, string, hubtool.ContactSearch) (hubtool.ContactsFound, error) {
	return hubtool.ContactsFound{}, nil
}

// orgSkills is a list of one skill of an organization's and one of the
// owner's.
type orgSkills struct{}

func (orgSkills) List(context.Context, string) ([]hubtool.Skill, error) {
	return []hubtool.Skill{{ID: "org", Name: "org", From: "organization"}, {ID: "own", Name: "own"}}, nil
}

func (orgSkills) Read(context.Context, string, string) (hubtool.SkillText, error) {
	return hubtool.SkillText{Name: "s"}, nil
}

// TestCall_WhatOthersWroteOfSkillsContactsAndSitesMarksTheTurn holds it
// for the answers that bear no mark of their own.
func TestCall_WhatOthersWroteOfSkillsContactsAndSitesMarksTheTurn(t *testing.T) {
	cases := []struct {
		name, arguments string
		registered      bool
		option          bottool.Option
		marked          bool
	}{
		{hubtool.ListSkills, `{}`, false, bottool.WithOwnSkills(orgSkills{}), true},
		{hubtool.ReadSkill, `{"skill":"org"}`, false, bottool.WithOwnSkills(orgSkills{}), true},
		{hubtool.ReadSkill, `{"skill":"own"}`, false, bottool.WithOwnSkills(orgSkills{}), false},
		{hubtool.ListSkills, `{}`, false, bottool.WithOwnSkills(skillsNamed("own")), false},
		{hubtool.ReadSkill, `{"skill":"own"}`, true, bottool.WithSkills(skillsNamed("own")), true},
		{hubtool.FindSkills, `{"work":"mail"}`, false, bottool.WithSkillFinder(finderFor{}), true},
		{bottool.ListContacts, `{}`, true, bottool.WithContacts(found{&organization{}}), true},
		{bottool.FindContacts, `{"query":["refund"]}`, true, bottool.WithContacts(found{&organization{}}), true},
		{bottool.SendWithSecret, `{"secret":"search","url":"https://api.search.example"}`, false, nil, true},
	}
	for _, c := range cases {
		sent := &messages{}
		var options []bottool.Option
		if c.option != nil {
			options = append(options, c.option)
		}
		s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, standInSecrets{},
			func(context.Context, string) (bool, error) { return c.registered, nil }, options...)

		a := s.Call(t.Context(), in("t1", c.name, c.arguments))

		require.False(t, a.Failed, "%s: %s", c.name, a.Text)
		assert.Equal(t, c.marked, markedTurn(t, sent, "t1"), "%s %s registered=%v", c.name, c.arguments, c.registered)
	}
}

// TestCall_AReasonThatIsNotFromOutsideTravelsAndHidesNothing holds
// that the marks are passed on as they are, and that a list withholds
// only what began outside.
func TestCall_AReasonThatIsNotFromOutsideTravelsAndHidesNothing(t *testing.T) {
	const other message.Marks = 1 << 5
	s, _, sent := personalCowork(t)
	ctx := t.Context()
	require.NoError(t, sent.MarkTurn(ctx, "mira", "bad", other))

	page := written(t, s.Call(ctx, in("bad", bottool.CreatePage, `{"name":"Heard","body":"rumour"}`)))
	found := s.Call(ctx, in("t1", bottool.FindInCowork, `{"query":"rumour"}`))
	succeeded(t, found)
	succeeded(t, s.Call(ctx, in("t2", bottool.ReadNode, `{"id":"`+page.ID+`"}`)))

	assert.Contains(t, found.Text, "Heard")
	marks, err := sent.TurnMarked(ctx, "mira", "t2")
	require.NoError(t, err)
	assert.Equal(t, other, marks)
}

// marking is how what a tool answers or writes is held to ADR-0450
// decision 13.
type marking string

const (
	// Its answer is another's words, so it marks the turn.
	marksAlways marking = "marks always"
	// It marks the turn where what it reads is marked.
	marksRead marking = "marks a marked item read"
	// A list: it withholds a marked item's words and marks nothing.
	withholds marking = "withholds"
	// What a marked turn writes by it is marked first.
	marksWritten marking = "marks what is written"
	// It answers nothing another wrote and writes nothing that keeps
	// words, or message marks what it sends.
	marksNone marking = "none"
)

// markings decides each tool the hub serves. A tool added to the hub is
// added here, with the test that holds its decision.
var markings = map[string]marking{
	bottool.SendChat: marksNone, bottool.SendMail: marksNone,
	bottool.ListInbox: withholds, bottool.ReadMail: marksRead,
	bottool.ListContacts: marksAlways, bottool.FindContacts: marksAlways,
	hubtool.ListSkills: marksAlways, hubtool.ReadSkill: marksAlways, hubtool.FindSkills: marksAlways,
	bottool.ListConnectors: marksNone, hubtool.AskInChat: marksNone,
	bottool.ApplyForSeat: marksNone,
	bottool.ListSecrets:  marksNone, bottool.SendWithSecret: marksAlways,
	bottool.MakeWait: marksNone, bottool.ListWaits: marksNone, bottool.CancelWait: marksNone,
	bottool.ListDocuments: withholds, bottool.ReadDocument: marksRead,
	bottool.CreateDocument: marksWritten, bottool.ChangeDocument: marksWritten,
	bottool.SuggestChange: marksWritten, bottool.ListSuggestions: marksRead,
	bottool.DecideSuggestion: marksWritten, bottool.WriteDraft: marksWritten,
	bottool.ReadDraft: marksRead, bottool.DecideDraft: marksWritten,
	bottool.ListVersions: marksRead, bottool.UndoVersion: marksWritten,
	bottool.ReadCanvas: marksRead, bottool.ExportCanvasPage: marksRead,
	bottool.FindInCowork: withholds, bottool.ReadNode: marksRead,
	bottool.CreatePage: marksWritten, bottool.EditNode: marksWritten,
	bottool.ScheduleMeeting: marksWritten, bottool.WriteMeetingNotes: marksWritten,
	bottool.PostInRoom: marksWritten,
	bottool.Recall:     withholds, bottool.ReadMemory: marksRead,
	bottool.Remember: marksWritten, bottool.ReviseMemory: marksWritten, bottool.Forget: marksNone,
	bottool.ListComments: marksRead, bottool.CommentOnPage: marksWritten,
	bottool.ResolveConversation: marksNone, bottool.MarkNoticesRead: marksNone,
	tasktool.ListTasks: withholds, tasktool.ReadTask: marksRead,
	tasktool.GiveTask: marksWritten, tasktool.TakeTask: marksWritten,
	tasktool.UpdateTask: marksWritten, tasktool.AskAboutTask: marksWritten,
	tasktool.AnswerTask: marksWritten, tasktool.ReturnTask: marksWritten,
	tasktool.FinishTask:    marksWritten,
	tasktool.CommentOnTask: marksWritten,
	hubtool.NameWork:       marksNone,
	bottool.ListProducts:   marksAlways, bottool.ReadProduct: marksAlways,
	bottool.ListItems: marksAlways, bottool.ReadItem: marksAlways,
	bottool.CreateItem: marksAlways, bottool.ChangeItem: marksAlways,
	bottool.HandOnItem: marksAlways, bottool.FinishItem: marksAlways,
	bottool.PlaceOrder: marksAlways, bottool.ListOrders: marksAlways,
	bottool.ReadOrder: marksAlways, bottool.ListAppConnections: marksAlways,
}

func TestCall_EveryToolTheHubServesHasItsMarkDecided(t *testing.T) {
	served := map[string]bool{}
	for _, registered := range []func(context.Context, string) (bool, error){never, always} {
		lists, err := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(),
			bottool.Coworks{}, &servers{}, nil, registered).Lists(t.Context())
		require.NoError(t, err)
		for _, name := range names(lists.For("mira")) {
			served[name] = true
		}
	}

	for name := range served {
		assert.Contains(t, markings, name, "decide how %s is marked", name)
	}
	for name := range markings {
		assert.Contains(t, served, name, "%s is not served", name)
	}
}

// TestCall_ATasksRowIsHeldAsItsListIs holds that the words of a task's
// row are withheld from its bot as those of a list of tasks are.
func TestCall_ATasksRowIsHeldAsItsListIs(t *testing.T) {
	unisolated := func(context.Context, string) (bool, error) { return true, nil }
	for name, c := range map[string]struct {
		by string
		// lineBy wrote the row's line, by where empty.
		lineBy       string
		marked       bool
		title, words bool
	}{
		"the owner's":        {participant.OwnerID, "", false, true, true},
		"another bot's line": {"noor", "", false, true, false},
		"of a marked task":   {participant.OwnerID, "", true, false, false},
		// A row of an answer says the question it answered.
		"the owner's answer to another bot": {participant.OwnerID, "noor", false, true, false},
		"another's answer to the bot":       {"noor", "mira", false, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			sent := &messages{}
			rows := []bottool.Notice{{
				ID: "n1", Kind: "task", Task: "k1", Title: "the title", Line: "the words",
				By: document.CommentPerson{ID: c.by}, LineBy: cmp.Or(c.lineBy, c.by),
			}}
			s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(),
				bottool.Coworks{PersonalComments: &comments{rows: rows}}, &servers{}, nil, never,
				bottool.WithUnisolated(unisolated))
			if c.marked {
				require.NoError(t, sent.MarkItems(t.Context(), []string{"k1"}, message.MarkOutside))
			}

			got := s.Call(t.Context(), in("t1", bottool.ListInbox, `{}`))

			succeeded(t, got)
			assert.Contains(t, got.Text, `"task":"k1"`)
			assert.Equal(t, c.title, strings.Contains(got.Text, "the title"), got.Text)
			assert.Equal(t, c.words, strings.Contains(got.Text, "the words"), got.Text)
		})
	}
}
