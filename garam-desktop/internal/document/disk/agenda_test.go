package disk_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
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

	data, err := os.ReadFile(filepath.Join(root, "Weekly sync.md"))
	require.NoError(t, err)
	assert.Contains(t, string(data), `schedule: {"start":"2026-12-14T10:00:00Z","attendees":["owner","loa"],"room":"`+room.ID+`"}`)

	again, err := disk.Open(root, time.Now)
	require.NoError(t, err)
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
