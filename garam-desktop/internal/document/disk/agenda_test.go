package disk_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// The clock of open starts at 2026-12-13 09:00 UTC.
var tomorrow = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

func TestSchedulesAndTodos_KeepTheirFieldsInTheNodeFile(t *testing.T) {
	s, root := open(t)
	room := create(t, s, document.NodeDraft{Name: "Launch chat", Type: document.NodeChatRoom})
	page := create(t, s, document.NodeDraft{Name: "Notes"})
	sync := create(t, s, document.NodeDraft{
		Name: "Weekly sync", Type: document.NodeSchedule,
		Schedule: &document.Schedule{Start: tomorrow, Attendees: []string{"owner", "loa"}, Room: room.ID},
	})
	_, err := s.CreateNode(t.Context(), "owner", document.NodeDraft{
		Name: "Elsewhere", Type: document.NodeSchedule, Schedule: &document.Schedule{Start: tomorrow, Room: page.ID},
	})
	assert.ErrorIs(t, err, document.ErrRoom)

	again := reopen(t, root)
	read, err := again.Node(t.Context(), sync.ID)
	require.NoError(t, err)
	assert.Equal(t, sync.Schedule, read.Schedule, "the file reads back as it was written")
}

func TestMySchedule_AndMyTodos_GatherTheWholeSpace(t *testing.T) {
	s, _ := open(t)
	create(t, s, document.NodeDraft{Name: "Work", Type: document.NodeDrawer})
	later := create(t, s, document.NodeDraft{
		Parent: "Work", Name: "Review", Type: document.NodeSchedule, Schedule: &document.Schedule{Start: tomorrow.Add(time.Hour)},
	})
	sooner := create(t, s, document.NodeDraft{Name: "Sync", Type: document.NodeSchedule, Schedule: &document.Schedule{Start: tomorrow}})
	create(t, s, document.NodeDraft{
		Name: "Over", Type: document.NodeSchedule, Schedule: &document.Schedule{Start: tomorrow.Add(-48 * time.Hour)},
	})
	gone := create(t, s, document.NodeDraft{Name: "Gone", Type: document.NodeSchedule})
	_, err := s.TrashNode(t.Context(), "owner", gone.ID)
	require.NoError(t, err)

	mine, err := s.MySchedule(t.Context())
	require.NoError(t, err)
	require.Len(t, mine, 2)
	assert.Equal(t, []string{sooner.ID, later.ID}, []string{mine[0].ID, mine[1].ID})

	undated := create(t, s, document.NodeDraft{Parent: "Work", Name: "Tidy", Type: document.NodeTodo})
	due := create(t, s, document.NodeDraft{Name: "Receipts", Type: document.NodeTodo, Todo: &document.Todo{Assignee: "loa", Due: "2026-12-18"}})
	done := create(t, s, document.NodeDraft{Name: "Filed", Type: document.NodeTodo, Todo: &document.Todo{Status: document.TodoDone}})
	assert.Equal(t, "loa", due.Todo.Accountable, "the assignee answers for what it is given")

	todos, err := s.MyTodos(t.Context())
	require.NoError(t, err)
	require.Len(t, todos, 2, "what is done is off the list")
	assert.Equal(t, []string{due.ID, undated.ID}, []string{todos[0].ID, todos[1].ID})
	assert.NotEqual(t, done.ID, todos[1].ID)
}

func TestRecordRun_KeepsTheBotsRunsAsVersions(t *testing.T) {
	s, _ := open(t)
	todo := create(t, s, document.NodeDraft{Name: "Receipts", Type: document.NodeTodo, Todo: &document.Todo{Assignee: "loa"}})

	_, err := s.RecordRun(t.Context(), "other", todo.ID, document.TodoRun{Outcome: document.RunDone})
	assert.ErrorIs(t, err, document.ErrNotAssignee)
	ran, err := s.RecordRun(t.Context(), "loa", todo.ID, document.TodoRun{Outcome: document.RunDone, Note: "filed three"})
	require.NoError(t, err)
	require.Len(t, ran.Todo.Runs, 1)
	assert.Equal(t, "loa", ran.Editor)

	versions, err := s.Versions(t.Context(), todo.ID)
	require.NoError(t, err)
	require.Len(t, versions, 2)
	assert.Equal(t, document.VersionRun, versions[1].Kind)
	assert.Len(t, versions[1].Todo.Runs, 1)

	done, err := s.ChangeNode(t.Context(), "owner", todo.ID, document.NodeChange{Todo: &document.Todo{Assignee: "loa", Status: document.TodoDone}})
	require.NoError(t, err)
	assert.Equal(t, ran.Todo.Runs, done.Todo.Runs, "the owner's change keeps the runs")
}

func TestMeetings_AreTheScheduledOnesOutsideTheTrashByWhenTheyStart(t *testing.T) {
	s, _ := open(t)
	later := create(t, s, document.NodeDraft{
		Name: "Review", Type: document.NodeSchedule, Schedule: &document.Schedule{Start: tomorrow.Add(time.Hour), Attendees: []string{"loa", "mira"}},
	})
	sooner := create(t, s, document.NodeDraft{Name: "Sync", Type: document.NodeSchedule, Schedule: &document.Schedule{Start: tomorrow}})
	gone := create(t, s, document.NodeDraft{Name: "Gone", Type: document.NodeSchedule, Schedule: &document.Schedule{Start: tomorrow}})
	create(t, s, document.NodeDraft{Name: "Notes"})
	_, err := s.TrashNode(t.Context(), "owner", gone.ID)
	require.NoError(t, err)

	got, err := s.Meetings(t.Context())

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, sooner.ID, got[0].ID)
	assert.Equal(t, later.ID, got[1].ID)
	assert.Equal(t, "Review", got[1].Title)
	assert.Equal(t, tomorrow.Add(time.Hour), got[1].Starts)
	assert.Equal(t, []string{"loa", "mira"}, got[1].Calls)
}

func TestKeepUnder_KeepsAPageInThePageItIsGivenByID(t *testing.T) {
	s, _ := open(t)
	drawer := create(t, s, document.NodeDraft{Name: "Work", Type: document.NodeDrawer})

	kept, err := s.KeepUnder(drawer.ID, document.Node{ID: "old-1", Name: "Kept", Type: document.NodePage, Version: 1}, nil)
	require.NoError(t, err)
	assert.Equal(t, "Work/Kept", kept.Path)
	top, err := s.KeepUnder("", document.Node{ID: "old-2", Name: "Top", Type: document.NodePage, Version: 1}, nil)
	require.NoError(t, err)
	assert.Equal(t, "Top", top.Path)
	_, err = s.KeepUnder("nope", document.Node{ID: "old-3", Name: "Lost", Type: document.NodePage, Version: 1}, nil)
	assert.ErrorIs(t, err, document.ErrUnknownNode)
}

func TestReadable_SaysWhetherAPageIsAPlainOneOutsideTheTrash(t *testing.T) {
	s, _ := open(t)
	note := create(t, s, document.NodeDraft{Name: "Notes", Body: ptr("hi")})
	drawer := create(t, s, document.NodeDraft{Name: "Work", Type: document.NodeDrawer})
	binned := create(t, s, document.NodeDraft{Name: "Old"})
	_, err := s.TrashNode(t.Context(), "owner", binned.ID)
	require.NoError(t, err)

	for id, want := range map[string]bool{note.ID: true, drawer.ID: false, binned.ID: false} {
		p, plain, err := s.Readable(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, id, p.ID)
		assert.Equal(t, want, plain, id)
	}
	_, _, err = s.Readable(t.Context(), "nope")
	assert.ErrorIs(t, err, document.ErrUnknownNode)
}
