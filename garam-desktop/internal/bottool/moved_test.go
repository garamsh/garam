package bottool_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// TestTasks_ABotMakesAndChangesShowInTheAppsNewList holds that after
// the move, what a bot's tools make and change is in the records the
// app lists personal tasks from (ADR-0475 decision 19).
func TestTasks_ABotMakesAndChangesShowInTheAppsNewList(t *testing.T) {
	s, _, store, _ := tasksOfMira(t)
	ctx := t.Context()
	_, err := store.MoveTasks(ctx)
	require.NoError(t, err)

	id, over := answered(t, s.Call(ctx, call(tasktool.GiveTask, `{"to":"me","title":"Ship"}`)))
	made, _, err := store.TaskRecords().List(ctx)
	require.NoError(t, err)
	require.Len(t, made, 1)
	assert.Equal(t, []string{id, "Ship", "mira"}, []string{made[0].ID, made[0].Title, made[0].Assignee})

	answered(t, s.Call(ctx, call(tasktool.FinishTask, on(id, over, ""))))
	changed, _, err := store.TaskRecords().List(ctx)
	require.NoError(t, err)
	require.Len(t, changed, 1)
	assert.NotEqual(t, made[0].Status, changed[0].Status)
}

// TestTasks_ABotAtWorkSinceBeforeTheMoveWritesNoPage holds that a bot
// that read a task before the move, and calls the tools after it,
// writes the task's record and never the page it was copied from
// (ADR-0475 decision 20).
func TestTasks_ABotAtWorkSinceBeforeTheMoveWritesNoPage(t *testing.T) {
	s, tasks, store, _ := tasksOfMira(t)
	ctx := t.Context()
	before := document.NewTaskService(store, anyone{}, chatsRead{}, time.Now)
	old, err := before.Give(ctx, participant.OwnerID, document.TaskDraft{Title: "Ship", Assignee: "mira"})
	require.NoError(t, err)
	page, err := store.Node(ctx, old.Page)
	require.NoError(t, err)
	history, err := before.History(ctx, old.Page)
	require.NoError(t, err)

	_, err = store.MoveTasks(ctx)
	require.NoError(t, err)
	moved, err := tasks.Get(ctx, old.Page)
	require.NoError(t, err)

	// The move the bot read on the page is the record's last.
	require.Equal(t, old.Last.ID, moved.LastMove().ID)
	_, over := answered(t, s.Call(ctx, call(tasktool.TakeTask, on(old.Page, old.Last.ID, ""))))
	answered(t, s.Call(ctx, call(tasktool.CommentOnTask, `{"id":"`+old.Page+`","body":"On it"}`)))
	answered(t, s.Call(ctx, call(tasktool.FinishTask, on(old.Page, over, ""))))

	after, err := store.Node(ctx, old.Page)
	require.NoError(t, err)
	assert.Equal(t, page, after, "the page is as it was")
	kept, err := before.History(ctx, old.Page)
	require.NoError(t, err)
	assert.Equal(t, history, kept, "and so is what happened to it")
	written, err := tasks.Get(ctx, old.Page)
	require.NoError(t, err)
	assert.Len(t, written.Comments, 1)
	assert.NotEqual(t, moved.Status, written.Status, "the control: the record was written")
	files, err := filepath.Glob(filepath.Join(store.Location(), "task.*"))
	require.NoError(t, err)
	assert.NotEmpty(t, files, "the control: the record is its own file")
}
