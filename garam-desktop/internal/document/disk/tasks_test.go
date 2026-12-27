package disk_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
	"github.com/garamsh/garam/lib/errorx"
)

type everyone struct{}

func (everyone) Resolve(_ context.Context, id string) (participant.Participant, error) {
	if id == "stranger" {
		return participant.Participant{}, errorx.New(errorx.KindNotFound, "no such participant")
	}
	// A group resolves to whoever leads it.
	if id == "group" {
		id = "bot"
	}
	kind := participant.KindBot
	if id == participant.OwnerID || id == "guest" {
		kind = participant.KindPerson
	}
	return participant.Participant{ID: id, Kind: kind, Name: "name of " + id}, nil
}

type ownChats struct{}

func (ownChats) ReadsChat(_ context.Context, who, message string) (bool, error) {
	return who == "owner" && message == "m1", nil
}

type tasks struct {
	*document.TaskService
	store *disk.Store
	now   time.Time
	dir   string
	ring  *pagetest.Keyring
}

func newTasks(t *testing.T) *tasks {
	t.Helper()
	out := &tasks{now: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)}
	now := func() time.Time {
		out.now = out.now.Add(time.Second)
		return out.now
	}
	out.dir, out.ring = filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}
	out.open(t, now)
	return out
}

// open opens the store kept in dir, as a start of the app does.
func (s *tasks) open(t *testing.T, now func() time.Time) {
	t.Helper()
	store, err := disk.Open(t.Context(), s.dir, s.ring, now)
	require.NoError(t, err)
	s.store = store
	s.TaskService = document.NewTaskService(store, everyone{}, ownChats{}, now)
}

func buttons(labels ...string) *document.TaskQuestionDraft {
	q := &document.TaskQuestionDraft{Text: "which?"}
	for _, l := range labels {
		q.Buttons = append(q.Buttons, document.TaskButton{Label: l, Kind: cowork.ButtonDefault})
	}
	return q
}

func TestASecondAnswerToAQuestionGetsTheFirst(t *testing.T) {
	s := newTasks(t)
	task, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "pick", Assignee: "bot", Ask: buttons("a", "b")})
	require.NoError(t, err)
	questions, err := s.Questions(t.Context(), "bot", task.Page)
	require.NoError(t, err)
	require.Len(t, questions, 1)
	assert.True(t, questions[0].Yours)
	n, err := s.store.Node(t.Context(), task.Page)
	require.NoError(t, err)
	assert.Contains(t, n.Body, "[](question:"+questions[0].ID+")")

	first, second := 0, 1
	answered, err := s.Answer(t.Context(), "bot", task.Page, questions[0].ID, document.TaskAnswerDraft{Button: &first})
	require.NoError(t, err)
	assert.Equal(t, "a", answered.Answer.Label)

	again, err := s.Answer(t.Context(), "bot", task.Page, questions[0].ID, document.TaskAnswerDraft{Button: &second})
	require.ErrorIs(t, err, document.ErrAnswered)
	assert.Equal(t, answered.Answer, again.Answer)

	after, err := s.Task(t.Context(), "owner", task.Page)
	require.NoError(t, err)
	assert.Equal(t, cowork.StatusReview, after.Status, "answered by the assignee, it waits on whoever asked")
	assert.Equal(t, cowork.StageYours, after.Stage)
	assert.Equal(t, "answer", after.Last.Move)
}

func TestMovesFollowTheRulesAndNameTheLastOne(t *testing.T) {
	s := newTasks(t)
	task, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "work", Assignee: "bot", Due: "2026-12-30", Origin: "chat/m1"})
	require.NoError(t, err)
	assert.Equal(t, cowork.StageDelivered, task.Stage)
	assert.Equal(t, "chat/m1", task.Origin)
	assert.Equal(t, "2026-12-30", task.Due.Start)

	_, err = s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{Move: cowork.MoveTake, Over: "old"})
	require.ErrorIs(t, err, document.ErrTaskMoved)
	_, err = s.Move(t.Context(), "owner", task.Page, document.TaskMoveDraft{Move: cowork.MoveTake, Over: task.Last.ID})
	require.ErrorIs(t, err, cowork.ErrTaskParty)

	taken, err := s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{Move: cowork.MoveTake, Over: task.Last.ID})
	require.NoError(t, err)
	asked, err := s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{Move: cowork.MoveAsk, Over: taken.Last.ID, Ask: buttons("yes")})
	require.NoError(t, err)
	assert.Equal(t, "owner", asked.Next.ID)

	// Taking it up again without the answer withdraws what was asked.
	_, err = s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{Move: cowork.MoveTake, Over: asked.Last.ID})
	require.NoError(t, err)
	questions, err := s.Questions(t.Context(), "owner", task.Page)
	require.NoError(t, err)
	require.Len(t, questions, 1)
	assert.NotNil(t, questions[0].WithdrawnAt)
	_, err = s.Answer(t.Context(), "owner", task.Page, questions[0].ID, document.TaskAnswerDraft{Words: "yes"})
	require.ErrorIs(t, err, document.ErrQuestionWithdrawn)

	history, err := s.History(t.Context(), task.Page)
	require.NoError(t, err)
	assert.Len(t, history, 4)
}

func TestTheListCountsWhatCallsAndLeavesOutWhatIsPutOff(t *testing.T) {
	s := newTasks(t)
	mine, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "my own"})
	require.NoError(t, err)
	given, err := s.Give(t.Context(), "bot", document.TaskDraft{Title: "for you", Assignee: "owner"})
	require.NoError(t, err)

	list, err := s.Tasks(t.Context(), "owner")
	require.NoError(t, err)
	require.Len(t, list.Tasks, 2)
	assert.Equal(t, 1, list.Counts.Yours, "one given to oneself and not begun is listed and not counted")

	later, err := s.Defer(t.Context(), "owner", given.Page, s.now.Add(time.Hour))
	require.NoError(t, err)
	assert.NotNil(t, later.Later)
	list, err = s.Tasks(t.Context(), "owner")
	require.NoError(t, err)
	assert.Zero(t, list.Counts.Yours)

	done, err := s.Move(t.Context(), "owner", mine.Page, document.TaskMoveDraft{Move: cowork.MoveFinish, Over: mine.Last.ID})
	require.NoError(t, err)
	assert.NotNil(t, done.DoneAt)
	finished, err := s.DoneTasks(t.Context(), "owner")
	require.NoError(t, err)
	require.Len(t, finished, 1)
	list, err = s.Tasks(t.Context(), "owner")
	require.NoError(t, err)
	assert.Equal(t, 1, list.Counts.Done)
}

func TestForOwnerNamesTheOwnerAsWhoAsked(t *testing.T) {
	s := newTasks(t)
	task, err := s.Give(t.Context(), "bot", document.TaskDraft{Title: "asked", Assignee: "other", ForOwner: "owner"})
	require.NoError(t, err)
	assert.Equal(t, "owner", task.RequestedBy.ID)
}

func TestAnOriginTheMakerMayNotReadIsUnknown(t *testing.T) {
	s := newTasks(t)
	_, err := s.Give(t.Context(), "bot", document.TaskDraft{Title: "t", Origin: "chat/m1"})
	require.ErrorIs(t, err, document.ErrUnknownNode)
}

func TestANoticeIsReadOnce(t *testing.T) {
	s := newTasks(t)
	task, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "report", Assignee: "bot"})
	require.NoError(t, err)
	_, err = s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{Move: cowork.MoveFinish, Over: task.Last.ID})
	require.NoError(t, err)

	notices, err := s.Notices(t.Context(), "owner")
	require.NoError(t, err)
	require.Len(t, notices, 1)
	assert.Equal(t, document.NoticeDone, notices[0].Kind)
	assert.False(t, notices[0].Read)

	require.NoError(t, s.ReadNotices(t.Context(), "owner", nil, notices[0].ID))
	notices, err = s.Notices(t.Context(), "owner")
	require.NoError(t, err)
	assert.True(t, notices[0].Read)
}

// A write of a page's values that is no move is recorded as one, and a
// mention in its body is told.
func TestAToDosWriteIsAMove(t *testing.T) {
	s := newTasks(t)
	body := "see [@bot](person:other)"
	node, err := s.store.CreateNode(t.Context(), "owner", document.NodeDraft{
		Name: "todo", Type: document.NodeTodo, Body: &body, Todo: &document.Todo{Assignee: "bot"},
	})
	require.NoError(t, err)
	task, err := s.Task(t.Context(), "bot", node.ID)
	require.NoError(t, err)
	assert.Equal(t, "change", task.Last.Move)
	assert.Equal(t, "owner", task.RequestedBy.ID)
	mentioned, err := s.Notices(t.Context(), "other")
	require.NoError(t, err)
	require.Len(t, mentioned, 1)
	assert.Equal(t, document.NoticeMentioned, mentioned[0].Kind)

	todo := *node.Todo
	todo.Assignee = ""
	_, err = s.store.ChangeNode(t.Context(), "owner", node.ID, document.NodeChange{Todo: &todo})
	require.NoError(t, err)
	_, err = s.Task(t.Context(), "bot", node.ID)
	require.ErrorIs(t, err, cowork.ErrTask)
	history, err := s.History(t.Context(), node.ID)
	require.NoError(t, err)
	assert.Equal(t, "unassign", history[len(history)-1].Move)
}

// A node that is no to-do keeps the task its page is.
func TestAPageGivenToSomeoneStaysATaskThroughNodeWrites(t *testing.T) {
	s := newTasks(t)
	room, err := s.store.CreateNode(t.Context(), "owner", document.NodeDraft{Name: "room", Type: document.NodeChatRoom})
	require.NoError(t, err)
	task, err := s.Move(t.Context(), "owner", room.ID, document.TaskMoveDraft{Move: cowork.MoveAssign, To: "bot"})
	require.NoError(t, err)
	n, err := s.store.Node(t.Context(), room.ID)
	require.NoError(t, err)
	body := "changed"
	_, err = s.store.ChangeNode(t.Context(), "owner", room.ID, document.NodeChange{Version: n.Version, Body: &body})
	require.NoError(t, err)
	after, err := s.Task(t.Context(), "bot", room.ID)
	require.NoError(t, err)
	assert.Equal(t, task.Last, after.Last)
}

func TestServerPropertiesAreRefusedWhereANodeNamesThem(t *testing.T) {
	s := newTasks(t)
	node, err := s.store.CreateNode(t.Context(), "owner", document.NodeDraft{Name: "page", Type: document.NodePage})
	require.NoError(t, err)
	for _, name := range []string{"next", "requested_by", "origin"} {
		_, err = s.store.CreateNode(t.Context(), "owner", document.NodeDraft{Name: "x", Properties: document.Properties{name: "bot"}})
		require.ErrorIs(t, err, document.ErrServerProperty, "making")
		_, err = s.store.ChangeNode(t.Context(), "owner", node.ID, document.NodeChange{Properties: document.Properties{name: "bot"}})
		require.ErrorIs(t, err, document.ErrServerProperty, "properties")
		_, err = s.store.CreateNode(t.Context(), "owner", document.NodeDraft{
			Name: "d", Type: document.NodeDrawer,
			Drawer: &document.Drawer{Fields: []document.Field{{Name: name, Kind: document.FieldPerson}}, DefaultType: document.NodePage, View: document.ViewList},
		})
		require.ErrorIs(t, err, document.ErrServerProperty, "sheet")
	}
}

// asked is a task the bot asked its owner about, with the question's ID.
func (s *tasks) asked(t *testing.T) (document.Task, string) {
	t.Helper()
	task, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "asked", Assignee: "bot"})
	require.NoError(t, err)
	task, err = s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{
		Move: cowork.MoveAsk, Over: task.Last.ID, Ask: buttons("yes", "no"),
	})
	require.NoError(t, err)
	return task, s.question(t, task.Page).ID
}

func (s *tasks) question(t *testing.T, page string) document.TaskQuestion {
	t.Helper()
	questions, err := s.Questions(t.Context(), "owner", page)
	require.NoError(t, err)
	require.Len(t, questions, 1)
	return questions[0]
}

func TestAskersAloneWithdraw(t *testing.T) {
	s := newTasks(t)
	task, question := s.asked(t)

	_, err := s.Withdraw(t.Context(), "owner", task.Page, question)
	require.ErrorIs(t, err, cowork.ErrTaskParty)
	after, err := s.Withdraw(t.Context(), "bot", task.Page, question)
	require.NoError(t, err)
	assert.Equal(t, cowork.StatusDoing, after.Status)
	assert.NotNil(t, s.question(t, task.Page).WithdrawnAt)
}

func TestOnlyWhoIsAskedAnswers(t *testing.T) {
	s := newTasks(t)
	task, question := s.asked(t)

	for _, who := range []string{"bot", "other"} {
		_, err := s.Answer(t.Context(), who, task.Page, question, document.TaskAnswerDraft{Words: "me"})
		require.ErrorIs(t, err, cowork.ErrTaskParty, who)
	}
	assert.Nil(t, s.question(t, task.Page).Answer)
}

func TestOfTwoAnswersAtOnceOneStands(t *testing.T) {
	s := newTasks(t)
	task, question := s.asked(t)

	errs := make(chan error, 2)
	for _, words := range []string{"one", "two"} {
		go func() {
			_, err := s.Answer(t.Context(), "owner", task.Page, question, document.TaskAnswerDraft{Words: words})
			errs <- err
		}()
	}
	first, second := <-errs, <-errs
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.ErrorIs(t, second, document.ErrAnswered)
}

func TestATaskGivenOnTakesBackWhatWasAsked(t *testing.T) {
	for name, give := range map[string]func(*testing.T, *tasks, document.Task){
		"by an assign": func(t *testing.T, s *tasks, task document.Task) {
			_, err := s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{Move: cowork.MoveAssign, Over: task.Last.ID, To: "other"})
			require.NoError(t, err)
		},
		"by a to-do's write": func(t *testing.T, s *tasks, task document.Task) {
			s.writeTodo(t, task.Page, func(todo *document.Todo) { todo.Assignee = "other" })
		},
		"by taking the assignee off": func(t *testing.T, s *tasks, task document.Task) {
			s.writeTodo(t, task.Page, func(todo *document.Todo) { todo.Assignee = "" })
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTasks(t)
			// The owner asks the bot, so the question is not one that
			// leaving review takes back.
			node, err := s.store.CreateNode(t.Context(), "owner", document.NodeDraft{
				Name: "todo", Type: document.NodeTodo, Todo: &document.Todo{Assignee: "bot"},
			})
			require.NoError(t, err)
			task, err := s.Task(t.Context(), "bot", node.ID)
			require.NoError(t, err)
			task, err = s.Move(t.Context(), "owner", task.Page, document.TaskMoveDraft{
				Move: cowork.MoveAssign, Over: task.Last.ID, To: "bot", Ask: buttons("yes"),
			})
			require.NoError(t, err)

			give(t, s, task)

			question := s.question(t, task.Page)
			assert.NotNil(t, question.WithdrawnAt)
			_, err = s.Answer(t.Context(), "bot", task.Page, question.ID, document.TaskAnswerDraft{Words: "yes"})
			require.ErrorIs(t, err, document.ErrQuestionWithdrawn)
		})
	}
}

// writeTodo writes the to-do at id as its screen does.
func (s *tasks) writeTodo(t *testing.T, id string, change func(*document.Todo)) {
	t.Helper()
	n, err := s.store.Node(t.Context(), id)
	require.NoError(t, err)
	todo := *n.Todo
	change(&todo)
	_, err = s.store.ChangeNode(t.Context(), "bot", id, document.NodeChange{Version: n.Version, Todo: &todo})
	require.NoError(t, err)
}

func TestAToDoGivenToAnotherInReviewIsPlanned(t *testing.T) {
	s := newTasks(t)
	node, err := s.store.CreateNode(t.Context(), "owner", document.NodeDraft{
		Name: "todo", Type: document.NodeTodo, Todo: &document.Todo{Assignee: "bot"},
	})
	require.NoError(t, err)
	task, err := s.Task(t.Context(), "bot", node.ID)
	require.NoError(t, err)
	_, err = s.Move(t.Context(), "bot", node.ID, document.TaskMoveDraft{Move: cowork.MoveReturn, Over: task.Last.ID, Note: "no"})
	require.NoError(t, err)

	n, err := s.store.Node(t.Context(), node.ID)
	require.NoError(t, err)
	todo := *n.Todo
	todo.Assignee = "other"
	answered, err := s.store.ChangeNode(t.Context(), "bot", node.ID, document.NodeChange{Version: n.Version, Todo: &todo})
	require.NoError(t, err)
	assert.Equal(t, document.TodoPlanned, answered.Todo.Status, "the answer")
	version, err := s.store.Version(t.Context(), node.ID, answered.Version)
	require.NoError(t, err)
	assert.Equal(t, document.TodoPlanned, version.Todo.Status, "the version")

	after, err := s.Task(t.Context(), "owner", node.ID)
	require.NoError(t, err)
	assert.Equal(t, cowork.StatusPlanned, after.Status)
	assert.Nil(t, after.Next)
	assert.NotEqual(t, cowork.StageYours, after.Stage)
}

func TestAStaleToDoWriteDoesNotUndoAMove(t *testing.T) {
	s := newTasks(t)
	node, err := s.store.CreateNode(t.Context(), "owner", document.NodeDraft{
		Name: "todo", Type: document.NodeTodo, Todo: &document.Todo{Assignee: "bot"},
	})
	require.NoError(t, err)
	task, err := s.Task(t.Context(), "bot", node.ID)
	require.NoError(t, err)
	var told []string
	s.OnChanged(func(page string) { told = append(told, page) })
	_, err = s.Move(t.Context(), "bot", node.ID, document.TaskMoveDraft{
		Move: cowork.MoveAsk, Over: task.Last.ID, Ask: buttons("yes"),
	})
	require.NoError(t, err)
	assert.Equal(t, []string{node.ID}, told)

	stale := *node.Todo
	stale.Due = "2026-12-30"
	_, err = s.store.ChangeNode(t.Context(), "owner", node.ID, document.NodeChange{Version: node.Version, Todo: &stale})

	require.ErrorIs(t, err, document.ErrConflict)
	assert.Nil(t, s.question(t, node.ID).WithdrawnAt)
}

func TestAFieldAPersonMadeUnderAServerNameStaysTheirs(t *testing.T) {
	s := newTasks(t)
	sheet := &document.Drawer{Fields: []document.Field{{Name: "origin", Kind: document.FieldText}}, DefaultType: document.NodePage, View: document.ViewList}
	drawer, err := s.store.CreateNode(t.Context(), "owner", document.NodeDraft{Name: "d", Type: document.NodeDrawer})
	require.NoError(t, err)
	// A field made before the names were the server's.
	s.store.Declare(t, drawer.ID, "origin")

	row, err := s.store.CreateNode(t.Context(), "owner", document.NodeDraft{
		Parent: "d", Name: "row", Properties: document.Properties{"origin": "Lisbon"},
	})
	require.NoError(t, err)
	changed, err := s.store.ChangeNode(t.Context(), "owner", row.ID, document.NodeChange{Properties: document.Properties{"origin": "Porto"}})
	require.NoError(t, err)
	assert.Equal(t, "Porto", changed.Properties["origin"])
	kept := *sheet
	kept.Fields = append(kept.Fields, document.Field{Name: "city", Kind: document.FieldText})
	_, err = s.store.ChangeNode(t.Context(), "owner", drawer.ID, document.NodeChange{Drawer: &kept})
	require.NoError(t, err)
}

func TestALongTitleGivenTwiceIsStillFound(t *testing.T) {
	s := newTasks(t)
	title := strings.Repeat("a", document.MaxNameRunes)
	for range 2 {
		task, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: title})
		require.NoError(t, err)
		n, err := s.store.Node(t.Context(), task.Page)
		require.NoError(t, err)
		assert.LessOrEqual(t, utf8.RuneCountInString(n.Name), document.MaxNameRunes)
	}
}

func TestAnOldToDoWasAskedForByItsMaker(t *testing.T) {
	s := newTasks(t)
	node, err := s.store.CreateNode(t.Context(), "owner", document.NodeDraft{
		Name: "old", Type: document.NodeTodo, Todo: &document.Todo{Assignee: "owner"},
	})
	require.NoError(t, err)
	s.store.Unset(t, node.ID, cowork.PropertyRequestedBy)

	list, err := s.Tasks(t.Context(), "owner")
	require.NoError(t, err)
	require.Len(t, list.Tasks, 1)
	assert.Equal(t, "owner", list.Tasks[0].RequestedBy.ID)
	assert.Zero(t, list.Counts.Yours)
}

func TestATaskNamesThisPCsPersonAndBotsByID(t *testing.T) {
	s := newTasks(t)
	for _, to := range []string{"stranger", "group", "guest"} {
		_, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "t", Assignee: to})
		require.Error(t, err, to)
	}
}

func TestAPageKeepsItsLatestMoves(t *testing.T) {
	s := newTasks(t)
	task, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "long", Assignee: "bot"})
	require.NoError(t, err)
	task, err = s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{Move: cowork.MoveTake, Over: task.Last.ID})
	require.NoError(t, err)
	for range document.MaxTaskMoves {
		task, err = s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{Move: cowork.MoveProgress, Over: task.Last.ID, Note: "on"})
		require.NoError(t, err)
	}
	history, err := s.History(t.Context(), task.Page)
	require.NoError(t, err)
	require.Len(t, history, document.MaxTaskMoves)
	assert.Equal(t, task.Last.ID, history[len(history)-1].ID)
}

// A page can have the words of whoever wrote it at any time, and names
// those its task does.
func TestBots_AreAllWhoWroteThePageOrHaveATaskOfIt(t *testing.T) {
	s := newTasks(t)
	ctx := t.Context()
	began := s.now
	task, err := s.Give(ctx, "maker", document.TaskDraft{Title: "ship", Assignee: "bot"})
	require.NoError(t, err)
	change := func(who string, status cowork.Status) {
		_, err := s.store.SetPageValues(ctx, who, task.Page, map[string]json.RawMessage{
			string(cowork.PropertyStatus): json.RawMessage(`"` + status + `"`),
		})
		require.NoError(t, err)
	}
	change("writer", cowork.StatusDone)
	change("owner", cowork.StatusPlanned)

	bots, err := s.Bots(ctx, task.Page)

	require.NoError(t, err)
	assert.Contains(t, bots.Named, "bot")
	assert.Contains(t, bots.Named, "maker")
	assert.NotContains(t, bots.Named, "")
	at := map[string]time.Time{}
	for _, one := range bots.Writes {
		at[one.By] = one.At
	}
	assert.Len(t, at, 2, "no person is a bot, and the last to write hides none before")
	assert.True(t, at["maker"].After(began))
	assert.True(t, at["writer"].After(at["maker"]))

	// The versions are opened once, and again after the next change.
	kept, err := filepath.Glob(filepath.Join(s.dir, task.Page+".v*"))
	require.NoError(t, err)
	require.NotEmpty(t, kept)
	for _, name := range kept {
		require.NoError(t, os.Remove(name))
	}
	again, err := s.Bots(ctx, task.Page)
	require.NoError(t, err)
	assert.Equal(t, bots, again)
	change("later", cowork.StatusDone)
	change("owner", cowork.StatusPlanned)
	after, err := s.Bots(ctx, task.Page)
	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(after.Writes, func(w document.PageWrite) bool { return w.By == "later" }))

	_, err = s.Bots(ctx, "none")
	assert.ErrorIs(t, err, document.ErrUnknownNode)
}

func TestAKeyGivesOneTaskAndNamesItsMove(t *testing.T) {
	s := newTasks(t)
	ctx := t.Context()
	draft := document.TaskDraft{Title: "ship", Assignee: "bot", Key: "3f0c1f7e-6a53-4d0e-9d0b-0a7d5b1c9e11"}
	did := func(page, key string) bool {
		t.Helper()
		ok, err := s.Did(ctx, page, key)
		require.NoError(t, err)
		return ok
	}
	assert.False(t, did("", draft.Key))
	first, err := s.Give(ctx, "owner", draft)
	require.NoError(t, err)
	assert.Equal(t, draft.Key, first.Page)
	assert.True(t, did("", draft.Key))
	draft.Title = "ship again"
	second, err := s.Give(ctx, "owner", draft)
	require.NoError(t, err)
	assert.Equal(t, first, second, "the page is answered as it stands")

	assert.False(t, did(first.Page, "k"))
	moved, err := s.Move(ctx, "bot", first.Page, document.TaskMoveDraft{Move: cowork.MoveTake, Over: first.Last.ID, Key: "k"})
	require.NoError(t, err)
	assert.Equal(t, "k", moved.Last.ID)
	assert.True(t, did(first.Page, "k"))
}

func TestAMoveOverAPageThatSaysSomethingElseIsStale(t *testing.T) {
	s := newTasks(t)
	ctx := t.Context()
	task, err := s.Give(ctx, "bot", document.TaskDraft{Title: "ship", Body: "All of it."})
	require.NoError(t, err)
	seen, err := s.Seen(ctx, task.Page)
	require.NoError(t, err)
	give := document.TaskMoveDraft{Move: cowork.MoveAssign, Over: task.Last.ID, To: "owner", Seen: &seen}
	_, err = s.store.ChangeNode(ctx, "bot", task.Page, document.NodeChange{Body: new("None of it.")})
	require.NoError(t, err)
	_, err = s.Move(ctx, "bot", task.Page, give)
	require.ErrorIs(t, err, document.ErrTaskMoved, "an edit is no move, and it is told all the same")

	seen, err = s.Seen(ctx, task.Page)
	require.NoError(t, err)
	_, err = s.Move(ctx, "bot", task.Page, give)
	require.NoError(t, err)
}

func TestTheBotsMemoryAndTheTrashTakeNoTask(t *testing.T) {
	s := newTasks(t)
	note, err := s.store.Remember(t.Context(), "mira", document.NodeDraft{Name: "secret", Body: new(string)})
	require.NoError(t, err)
	_, err = s.Move(t.Context(), "bot", note.ID, document.TaskMoveDraft{Move: cowork.MoveAssign, To: "bot"})
	require.ErrorIs(t, err, document.ErrUnknownNode)

	task, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "thrown", Assignee: "bot"})
	require.NoError(t, err)
	_, err = s.store.TrashNode(t.Context(), "owner", task.Page)
	require.NoError(t, err)
	_, err = s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{Move: cowork.MoveTake, Over: task.Last.ID})
	require.ErrorIs(t, err, document.ErrReserved)
	list, err := s.Tasks(t.Context(), "bot")
	require.NoError(t, err)
	assert.Empty(t, list.Tasks)
}

func TestATasksRecordIsSealedAndGoesWithItsPage(t *testing.T) {
	s := newTasks(t)
	task, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "kept", Assignee: "bot"})
	require.NoError(t, err)
	_, err = s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{
		Move: cowork.MoveWait, Over: task.Last.ID, Note: "for the parcel",
	})
	require.NoError(t, err)

	require.NoError(t, filepath.WalkDir(s.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		assert.NotContains(t, string(data), "for the parcel", path)
		return err
	}))
	s.open(t, time.Now)
	history, err := s.History(t.Context(), task.Page)
	require.NoError(t, err)
	assert.Equal(t, "for the parcel", history[len(history)-1].Note)

	_, err = s.store.TrashNode(t.Context(), "owner", task.Page)
	require.NoError(t, err)
	require.NoError(t, s.store.PurgeNode(t.Context(), task.Page))
	_, err = s.History(t.Context(), task.Page)
	require.ErrorIs(t, err, document.ErrUnknownNode)
}

func TestSetPageValuesRefusesServerProperties(t *testing.T) {
	s := newTasks(t)
	parent, err := s.store.CreatePage(t.Context(), "owner", "", "")
	require.NoError(t, err)
	parent, err = s.store.SetPageSheet(t.Context(), "owner", parent.ID, cowork.Sheet{
		Properties: []cowork.Definition{{Name: "next", Kind: cowork.KindText}},
	}, parent.Version)
	require.NoError(t, err)
	own := string(parent.Sheet.Properties[0].ID)
	child, err := s.store.CreatePage(t.Context(), "owner", parent.ID, "")
	require.NoError(t, err)

	for _, name := range []string{"next", "requested_by", "origin"} {
		for _, value := range []string{`"bot"`, `null`} {
			_, err = s.store.SetPageValues(t.Context(), "owner", child.ID, map[string]json.RawMessage{name: json.RawMessage(value)})
			require.ErrorIs(t, err, document.ErrServerProperty, "%s = %s", name, value)
		}
	}
	got, err := s.store.SetPageValues(t.Context(), "owner", child.ID, map[string]json.RawMessage{own: json.RawMessage(`"mine"`)})
	require.NoError(t, err, "a person's own field of the name")
	require.JSONEq(t, `"mine"`, string(got.Properties[own]))
}

func TestAnAssigneeChangedByValueWithdrawsTheQuestion(t *testing.T) {
	s := newTasks(t)
	task, question := s.asked(t)

	_, err := s.store.SetPageValues(t.Context(), "owner", task.Page, map[string]json.RawMessage{
		string(cowork.PropertyAssignee): json.RawMessage(`"other"`),
	})
	require.NoError(t, err)

	require.Equal(t, question, s.question(t, task.Page).ID)
	require.NotNil(t, s.question(t, task.Page).WithdrawnAt)
	after, err := s.Task(t.Context(), "owner", task.Page)
	require.NoError(t, err)
	require.NotEqual(t, task.Last.ID, after.Last.ID, "the move is recorded")
}

func TestAStatusChangedByValueIsRecordedAsAMove(t *testing.T) {
	s := newTasks(t)
	task, _ := s.asked(t)
	require.Contains(t, s.page(t, task.Page).Properties, "next")

	got, err := s.store.SetPageValues(t.Context(), "owner", task.Page, map[string]json.RawMessage{
		string(cowork.PropertyStatus): json.RawMessage(`"` + cowork.StatusDone + `"`),
	})
	require.NoError(t, err)

	after, err := s.Task(t.Context(), "owner", task.Page)
	require.NoError(t, err)
	require.NotEqual(t, task.Last.ID, after.Last.ID)
	require.Empty(t, after.Next, "a done task is nobody's turn")
	require.NotContains(t, got.Properties, "next", "the answer is the page as kept")
}

func TestAnAssigneeRevertedWithdrawsTheQuestion(t *testing.T) {
	s := newTasks(t)
	task, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "asked", Assignee: "other"})
	require.NoError(t, err)
	_, err = s.store.SetPageValues(t.Context(), "owner", task.Page, map[string]json.RawMessage{
		string(cowork.PropertyAssignee): json.RawMessage(`"bot"`),
	})
	require.NoError(t, err)
	task, err = s.Task(t.Context(), "bot", task.Page)
	require.NoError(t, err)
	_, err = s.Move(t.Context(), "bot", task.Page, document.TaskMoveDraft{Move: cowork.MoveAsk, Over: task.Last.ID, Ask: buttons("yes", "no")})
	require.NoError(t, err)

	versions, err := s.store.PageVersions(t.Context(), task.Page)
	require.NoError(t, err)
	i := slices.IndexFunc(versions, func(v document.CoworkPageVersion) bool {
		return string(v.Properties[string(cowork.PropertyAssignee)]) == `"other"`
	})
	require.GreaterOrEqual(t, i, 0)
	got, err := s.store.RevertPage(t.Context(), "owner", task.Page, versions[i].Version, false)
	require.NoError(t, err)
	require.JSONEq(t, `"other"`, string(got.Properties[string(cowork.PropertyAssignee)]))

	require.NotNil(t, s.question(t, task.Page).WithdrawnAt)
}

func (s *tasks) page(t *testing.T, id string) document.CoworkPage {
	t.Helper()
	page, err := s.store.Page(t.Context(), id)
	require.NoError(t, err)
	return page
}
