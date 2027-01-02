package bottool_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
)

// noSandbox is how the daemon runs the bot of a test.
type noSandbox struct {
	on    bool
	err   error
	asked int
}

func (n *noSandbox) of(context.Context, string) (bool, error) {
	n.asked++
	return n.on, n.err
}

const waits = "waits for your owner"

func given(t *testing.T, tasks *observed, who, to, title string) shown {
	t.Helper()
	task, err := tasks.Give(t.Context(), who, document.TaskDraft{Title: title, Assignee: to})
	require.NoError(t, err)
	return task
}

// pageOf makes a page of the personal Cowork.
func pageOf(t *testing.T, store *disk.Store, name string) document.Node {
	t.Helper()
	n, err := store.CreateNode(t.Context(), participant.OwnerID, document.NodeDraft{Name: name, Type: document.NodePage})
	require.NoError(t, err)
	return n
}

// givenAt gives the task copied from the page at.
func givenAt(t *testing.T, tasks *observed, at, who, to, title string) shown {
	t.Helper()
	task, err := tasks.giveAt(t.Context(), at, who, document.TaskDraft{Title: title, Assignee: to})
	require.NoError(t, err)
	return task
}

func moved(t *testing.T, tasks *observed, who, id string, d document.TaskMoveDraft) shown {
	t.Helper()
	d.Over = lastOf(t, tasks, id)
	task, err := tasks.Move(t.Context(), who, id, d)
	require.NoError(t, err)
	return task
}

func lastOf(t *testing.T, tasks *observed, id string) string {
	t.Helper()
	history, err := tasks.History(t.Context(), id)
	require.NoError(t, err)
	return history[len(history)-1].ID
}

// TestCall_ABotWithNoSandboxWritesNothingOnAnothersTask holds ADR-0451
// decision 12 where a write would answer what the task says.
func TestCall_ABotWithNoSandboxWritesNothingOnAnothersTask(t *testing.T) {
	d := &noSandbox{on: true}
	s, tasks, _, _ := tasksOfMira(t, bottool.WithUnisolated(d.of))
	theirs := given(t, tasks, "noor", "mira", "noor's title")
	over := lastOf(t, tasks, theirs.Page)

	for name, arguments := range map[string]string{
		tasktool.TakeTask:      on(theirs.Page, over, ""),
		bottool.AskOwner:       on(theirs.Page, over, `,"question":"which?","context":"c"`),
		bottool.ChangeDocument: fmt.Sprintf(`{"id":%q,"title":"x"}`, theirs.Page),
	} {
		got := s.Call(t.Context(), in("t1", name, arguments))

		assert.True(t, got.Failed, name)
		assert.Contains(t, got.Text, waits, name)
		assert.NotContains(t, got.Text, "noor's title", name)
	}
	assert.Equal(t, over, lastOf(t, tasks, theirs.Page), "nothing was written")
}

// TestCall_ABotWithNoSandboxAskingAgainIsNotReadOutTheTask holds that
// the answer to a question that already waits is held as a read is.
func TestCall_ABotWithNoSandboxAskingAgainIsNotReadOutTheTask(t *testing.T) {
	d := &noSandbox{}
	s, tasks, _, _ := tasksOfMira(t, bottool.WithUnisolated(d.of))
	theirs := given(t, tasks, "noor", "mira", "noor's title")
	ask := func() bottool.Answer {
		return s.Call(t.Context(), in("t1", bottool.AskOwner,
			on(theirs.Page, lastOf(t, tasks, theirs.Page), `,"question":"which?","context":"c"`)))
	}
	succeeded(t, ask())

	d.on = true
	got := ask()

	succeeded(t, got)
	assert.NotContains(t, got.Text, "noor's title")
	assert.Contains(t, got.Text, waits)
}

// TestCall_ABotWithNoSandboxIsNotReadOutOthersWordsOnItsOwnersTask holds
// that of a task its owner gave it, another bot's notes and questions
// wait, in a list, a read of the task and a read of its page.
func TestCall_ABotWithNoSandboxIsNotReadOutOthersWordsOnItsOwnersTask(t *testing.T) {
	d := &noSandbox{on: true}
	s, tasks, store, _ := tasksOfMira(t, bottool.WithUnisolated(d.of))
	page := pageOf(t, store, "the books")
	owners := givenAt(t, tasks, page.ID, participant.OwnerID, "noor", "the books")
	moved(t, tasks, "noor", owners.Page, document.TaskMoveDraft{
		Move: cowork.MoveAsk, To: participant.OwnerID,
		Ask: &document.TaskQuestionDraft{Text: "noor's question?"},
	})
	moved(t, tasks, participant.OwnerID, owners.Page, document.TaskMoveDraft{Move: cowork.MoveAssign, To: "mira"})
	// The page the task was copied from holds where the question was.
	asked, err := tasks.Questions(t.Context(), participant.OwnerID, owners.Page)
	require.NoError(t, err)
	body := "[](question:" + asked[0].ID + ")"
	_, err = store.ChangeNode(t.Context(), participant.OwnerID, page.ID, document.NodeChange{Version: page.Version, Body: &body})
	require.NoError(t, err)

	reads := map[string]string{
		tasktool.ListTasks: `{}`,
		tasktool.ReadTask:  fmt.Sprintf(`{"id":%q}`, owners.Page),
		bottool.ReadNode:   fmt.Sprintf(`{"id":%q}`, owners.Page),
	}
	for name, arguments := range reads {
		got := s.Call(t.Context(), in("t1", name, arguments))

		succeeded(t, got)
		assert.Contains(t, got.Text, "the books", name)
		assert.NotContains(t, got.Text, "noor's question", name)
	}

	d.on = false
	got := s.Call(t.Context(), in("t2", tasktool.ReadTask, reads[tasktool.ReadTask]))
	succeeded(t, got)
	assert.Contains(t, got.Text, "noor's question")
}

// notedTasks answer a task its owner asked for whose last move is another
// bot's, which the moves of the personal Cowork do not make today.
type notedTasks struct{ bottool.OwnersTasks }

func (notedTasks) As(string, string) tasktool.Tasks { return lastNoted{} }

type lastNoted struct{ tasktool.Tasks }

func (notedTasks) Any(ctx context.Context, _ string) (tasktool.Detail, bool, error) {
	page, err := lastNoted{}.Read(ctx, "t9")
	return page, true, err
}

func notedTask() tasktool.Task {
	owner := tasktool.Person{ID: participant.OwnerID}
	return tasktool.Task{
		ID: "t9", Title: "the books", RequestedBy: owner,
		Last: tasktool.Move{ID: "e2", Move: "note", By: tasktool.Person{ID: "noor"}, Note: "noor's note"},
	}
}

func (lastNoted) List(context.Context, bool) (tasktool.List, error) {
	return tasktool.List{Tasks: []tasktool.Task{notedTask()}}, nil
}

func (lastNoted) Read(context.Context, string) (tasktool.Detail, error) {
	owner := tasktool.Person{ID: participant.OwnerID}
	return tasktool.Detail{Task: notedTask(), Moves: []tasktool.Move{
		{Move: tasktool.MoveAssign, By: owner, To: &tasktool.Person{ID: "mira"}}, notedTask().Last,
	}}, nil
}

// TestCall_ABotWithNoSandboxIsNotReadOutAnothersLastNote holds that a
// list and a read give no note of the last move where another made it.
func TestCall_ABotWithNoSandboxIsNotReadOutAnothersLastNote(t *testing.T) {
	d := &noSandbox{on: true}
	s := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(),
		bottool.Coworks{PersonalTasks: notedTasks{}}, &servers{}, nil, never, bottool.WithUnisolated(d.of))

	for name, arguments := range map[string]string{tasktool.ListTasks: `{}`, tasktool.ReadTask: `{"id":"t9"}`} {
		got := s.Call(t.Context(), in("t1", name, arguments))

		succeeded(t, got)
		assert.Contains(t, got.Text, "the books", name)
		assert.NotContains(t, got.Text, "noor's note", name)
	}
}

// TestCall_ABotWithNoSandboxIsNotReadOutAnOutsideTask holds that what is
// marked as outside waits, its owner's own task too.
func TestCall_ABotWithNoSandboxIsNotReadOutAnOutsideTask(t *testing.T) {
	d := &noSandbox{on: true}
	s, tasks, _, sent := tasksOfMira(t, bottool.WithUnisolated(d.of))
	owners := given(t, tasks, participant.OwnerID, "mira", "a page's words")
	require.NoError(t, sent.MarkItems(t.Context(), []string{owners.Page}, message.MarkOutside))

	listed := s.Call(t.Context(), in("t1", tasktool.ListTasks, `{}`))
	succeeded(t, listed)
	assert.NotContains(t, listed.Text, "a page's words")
	assert.Contains(t, listed.Text, waits)

	read := in("t2", tasktool.ReadTask, fmt.Sprintf(`{"id":%q}`, owners.Page))
	got := s.Call(t.Context(), read)
	assert.True(t, got.Failed, got.Text)
	assert.Contains(t, got.Text, waits)
	got = s.Call(t.Context(), in("t3", tasktool.TakeTask, on(owners.Page, lastOf(t, tasks, owners.Page), "")))
	assert.True(t, got.Failed, got.Text)
	assert.NotContains(t, got.Text, "a page's words")

	d.on = false
	got = s.Call(t.Context(), read)
	succeeded(t, got)
	assert.Contains(t, got.Text, "a page's words")
}

// TestCall_ABotWithNoSandboxThatCannotBeToldIsReadOutNoTask holds that a
// daemon that cannot be read hands over no task and no page.
func TestCall_ABotWithNoSandboxThatCannotBeToldIsReadOutNoTask(t *testing.T) {
	d := &noSandbox{err: assert.AnError}
	s, tasks, _, _ := tasksOfMira(t, bottool.WithUnisolated(d.of))
	theirs := given(t, tasks, "noor", "mira", "noor's title")

	for name, arguments := range map[string]string{
		tasktool.ListTasks: `{}`,
		tasktool.ReadTask:  fmt.Sprintf(`{"id":%q}`, theirs.Page),
		bottool.ReadNode:   fmt.Sprintf(`{"id":%q}`, theirs.Page),
		tasktool.TakeTask:  on(theirs.Page, lastOf(t, tasks, theirs.Page), ""),
	} {
		got := s.Call(t.Context(), in("t1", name, arguments))

		assert.True(t, got.Failed, name)
		assert.NotContains(t, got.Text, "noor's title", name)
	}
}

// TestCall_AListAsksOnceWhetherItsBotHasNoSandbox holds that a long list
// does not ask the daemon once an item.
func TestCall_AListAsksOnceWhetherItsBotHasNoSandbox(t *testing.T) {
	for _, on := range []bool{true, false} {
		d := &noSandbox{on: on}
		s, tasks, _, _ := tasksOfMira(t, bottool.WithUnisolated(d.of))
		for i := range 100 {
			given(t, tasks, "noor", "mira", fmt.Sprintf("task %d", i))
		}

		succeeded(t, s.Call(t.Context(), in("t1", tasktool.ListTasks, `{}`)))

		assert.Equal(t, 1, d.asked, "unisolated %v", on)
	}
}

// TestCall_ABotWithNoSandboxLeavesWithheldMailUnread holds that mail it
// is not given is not taken from what is unread.
func TestCall_ABotWithNoSandboxLeavesWithheldMailUnread(t *testing.T) {
	d := &noSandbox{on: true}
	sent := &messages{inbox: []message.Mail{
		{Message: message.Message{ID: "m1", Sender: participant.OwnerID, Body: "do the books"}},
		{Message: message.Message{ID: "m2", Sender: "noor", Body: "noor's words"}},
	}}
	s := bottool.NewService(sent, twoBots{}, newDocuments(), newBoard(), bottool.Coworks{}, &servers{}, nil, never,
		bottool.WithUnisolated(d.of))

	succeeded(t, s.Call(t.Context(), in("t1", bottool.ReadMail, `{"id":"m2"}`)))
	assert.Empty(t, sent.read)

	succeeded(t, s.Call(t.Context(), in("t2", bottool.ReadMail, `{"id":"m1"}`)))
	d.on = false
	succeeded(t, s.Call(t.Context(), in("t3", bottool.ReadMail, `{"id":"m2"}`)))
	assert.Equal(t, []string{"m1", "m2"}, sent.read)
}

// anothers answer a task another bot asked for.
type anothers struct{ bottool.OwnersTasks }

func (anothers) As(string, string) tasktool.Tasks { return anothersPage{} }

type anothersPage struct{ tasktool.Tasks }

func (anothers) Any(ctx context.Context, _ string) (tasktool.Detail, bool, error) {
	page, err := anothersPage{}.Read(ctx, "t9")
	return page, true, err
}

func (anothersPage) Read(context.Context, string) (tasktool.Detail, error) {
	return tasktool.Detail{Task: tasktool.Task{ID: "t9", RequestedBy: tasktool.Person{ID: "noor"}}}, nil
}

// TestCall_ABotWithNoSandboxIsNotReadOutTheCommentsOfAnothersTask holds
// that what is said on such a task waits as the task does: it quotes its
// title and its lines.
func TestCall_ABotWithNoSandboxIsNotReadOutTheCommentsOfAnothersTask(t *testing.T) {
	d := &noSandbox{on: true}
	s := bottool.NewService(&messages{}, twoBots{}, newDocuments(), newBoard(),
		bottool.Coworks{Personal: bottool.PersonalCowork{}, PersonalTasks: anothers{}, PersonalComments: &comments{}},
		&servers{}, nil, never, bottool.WithUnisolated(d.of))
	list := in("t1", bottool.ListComments, `{"page":"t9"}`)

	got := s.Call(t.Context(), list)

	assert.True(t, got.Failed, got.Text)
	assert.Contains(t, got.Text, waits)

	d.on = false
	got = s.Call(t.Context(), list)
	succeeded(t, got)
	assert.Contains(t, got.Text, "Plan")
}
