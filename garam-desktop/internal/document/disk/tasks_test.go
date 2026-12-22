package disk_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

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
	return participant.Participant{ID: id, Name: "name of " + id}, nil
}

type ownChats struct{}

func (ownChats) ReadsChat(_ context.Context, who, message string) (bool, error) {
	return who == "owner" && message == "m1", nil
}

type tasks struct {
	*document.TaskService
	store *disk.Store
	now   time.Time
}

func newTasks(t *testing.T) *tasks {
	t.Helper()
	out := &tasks{now: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)}
	now := func() time.Time {
		out.now = out.now.Add(time.Second)
		return out.now
	}
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, now)
	require.NoError(t, err)
	out.store = store
	out.TaskService = document.NewTaskService(store, everyone{}, ownChats{}, now)
	return out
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
