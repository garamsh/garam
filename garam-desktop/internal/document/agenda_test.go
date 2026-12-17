package document_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

const (
	owner = participant.OwnerID
	loa   = "loa"
)

var now = time.Date(2026, 12, 14, 9, 20, 0, 0, time.UTC)

func noVersion(int) (string, error) { return "", document.ErrUnknownVersion }

func TestNodeDraftPrepare_GivesAScheduleAndATodoTheirOwnFields(t *testing.T) {
	d, err := document.NodeDraft{Name: "Weekly sync", Type: document.NodeSchedule}.Prepare(nil, owner, now)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC), d.Schedule.Start)
	assert.Empty(t, d.Schedule.Attendees)

	d, err = document.NodeDraft{Name: "Receipts", Type: document.NodeTodo, Todo: &document.Todo{Assignee: loa}}.Prepare(nil, owner, now)
	require.NoError(t, err)
	assert.Equal(t, document.Todo{Assignee: loa, Accountable: loa, Status: document.TodoPlanned, Runs: []document.TodoRun{}}, *d.Todo)

	_, err = document.NodeDraft{Name: "p", Schedule: &document.Schedule{Start: now}}.Prepare(nil, owner, now)
	assert.ErrorIs(t, err, document.ErrSchedule)
}

func TestTodoPrepare_TheAssigneeAnswersByDefault(t *testing.T) {
	prepared, err := document.Todo{Assignee: loa}.Prepare(loa, nil)
	require.NoError(t, err, "a bot answers for what it is assigned")
	assert.Equal(t, loa, prepared.Accountable)
	prepared, err = document.Todo{Accountable: loa}.Prepare(owner, nil)
	require.NoError(t, err)
	assert.Equal(t, loa, prepared.Accountable)
	prepared, err = document.Todo{}.Prepare(loa, nil)
	require.NoError(t, err, "where it is assigned to no one its writer answers")
	assert.Equal(t, loa, prepared.Accountable)
	_, err = document.Todo{Accountable: "a\x00b"}.Prepare(owner, nil)
	assert.ErrorIs(t, err, document.ErrAccountable)
	_, err = document.Todo{Due: "Friday"}.Prepare(owner, nil)
	assert.ErrorIs(t, err, document.ErrTodo)
	_, err = document.Schedule{Start: now, Attendees: []string{loa, loa}}.Valid()
	assert.ErrorIs(t, err, document.ErrSchedule)
}

func TestApplyRun_TakesTheAssigneeBotsRunsAndKeepsThemOnAChange(t *testing.T) {
	cur := document.Node{
		Path: "t", Name: "t", Type: document.NodeTodo, Version: 1, Properties: document.Properties{},
		Todo: &document.Todo{Assignee: loa, Accountable: owner, Status: document.TodoDoing, Runs: []document.TodoRun{}},
	}
	ran, err := document.ApplyRun(cur, loa, document.TodoRun{At: now, Outcome: document.RunDone, Note: "filed"})
	require.NoError(t, err)
	assert.Len(t, ran.Todo.Runs, 1)
	_, err = document.ApplyRun(cur, "other", document.TodoRun{Outcome: document.RunDone})
	assert.ErrorIs(t, err, document.ErrNotAssignee)

	done, err := document.ApplyNode(ran, nil, owner, document.NodeChange{Todo: &document.Todo{Assignee: loa, Status: document.TodoDone}}, noVersion)
	require.NoError(t, err)
	assert.Equal(t, document.TodoDone, done.Todo.Status)
	assert.Equal(t, ran.Todo.Runs, done.Todo.Runs)
}
