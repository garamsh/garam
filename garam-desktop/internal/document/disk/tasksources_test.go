package disk_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
)

// cowork is the files of the folder but for those the personal tasks
// keep.
func coworkFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "*.cw"))
	require.NoError(t, err)
	out := map[string]string{}
	for _, name := range names {
		if base := filepath.Base(name); base == "tasks-moved.blob.cw" || strings.HasPrefix(base, "task.") {
			continue
		}
		data, err := os.ReadFile(name)
		require.NoError(t, err)
		out[filepath.Base(name)] = string(data)
	}
	return out
}

func TestTaskSources_AreCopiedAndThePagesStayAsTheyWere(t *testing.T) {
	s := newTasks(t)
	given, err := s.Give(t.Context(), "owner", document.TaskDraft{
		Title: "report", Body: "the words", Assignee: "bot", Due: "2026-12-30", Origin: "chat/m1", Ask: buttons("yes"),
	})
	require.NoError(t, err)
	trashed, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "thrown away", Assignee: "bot"})
	require.NoError(t, err)
	s.store.AsEarlierVersion()
	require.NoError(t, s.store.TrashPage(t.Context(), "owner", trashed.Page))
	_, err = s.store.AddComment(t.Context(), "owner", given.Page, document.CommentDraft{Body: "a remark"})
	require.NoError(t, err)
	_, err = s.store.MakeTaskPage(t.Context(), "owner", "", "", "no task", "", func(*document.TaskPage) error { return nil })
	require.NoError(t, err)

	vault, err := page.Open(t.Context(), s.dir, s.ring)
	require.NoError(t, err)
	tasks := personaltask.New(vault, time.Now)
	before := coworkFiles(t, s.dir)

	sources, err := s.store.TaskSources(t.Context())
	require.NoError(t, err)
	done, err := tasks.Copy(t.Context(), sources)
	require.NoError(t, err)

	assert.Equal(t, []string{given.Page}, done.Made)
	assert.Equal(t, before, coworkFiles(t, s.dir), "no page, version or comment is written")
	got, err := tasks.Get(t.Context(), given.Page)
	require.NoError(t, err)
	assert.Equal(t, "report", got.Title)
	assert.Equal(t, "the words", got.Text)
	assert.Equal(t, "bot", got.Assignee)
	assert.Equal(t, "owner", got.RequestedBy)
	assert.Equal(t, "2026-12-30", got.Due.Start)
	assert.Equal(t, "chat/m1", got.Origin)
	require.Len(t, got.Moves, 1)
	require.Len(t, got.Questions, 1)
	assert.Equal(t, "yes", got.Questions[0].Question.Buttons[0].Label)
	assert.Equal(t, got.Questions[0].ID, got.Moves[0].Question)

	// The store still opens with the tasks beside it, and a page deleted
	// for good takes no task with it.
	s.open(t, time.Now)
	require.NoError(t, s.store.TrashPage(t.Context(), "owner", given.Page))
	require.NoError(t, s.store.PurgePage(t.Context(), given.Page))
	_, err = tasks.Get(t.Context(), given.Page)
	require.NoError(t, err)

	// A task whose page is put in the trash stays, and is said once.
	require.NoError(t, s.store.RestorePage(t.Context(), "owner", trashed.Page))
	sources, err = s.store.TaskSources(t.Context())
	require.NoError(t, err)
	done, err = tasks.Copy(t.Context(), sources)
	require.NoError(t, err)
	assert.Equal(t, []string{trashed.Page}, done.Made)
	s.store.AsEarlierVersion()
	require.NoError(t, s.store.TrashPage(t.Context(), "owner", trashed.Page))
	sources, err = s.store.TaskSources(t.Context())
	require.NoError(t, err)
	done, err = tasks.Copy(t.Context(), sources)
	require.NoError(t, err)
	assert.Equal(t, []string{trashed.Page}, done.Diverged)
	_, err = tasks.Get(t.Context(), trashed.Page)
	require.NoError(t, err)
}

func TestMoveTasks_ReadsAsWrittenOnlyWhatAnEarlierVersionWrote(t *testing.T) {
	s := newTasks(t)
	give := func(title, assignee string) string {
		t.Helper()
		given, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: title, Body: "words", Assignee: assignee})
		require.NoError(t, err)
		return given.Page
	}
	moved := give("moved", "bot")
	vault, err := page.Open(t.Context(), s.dir, s.ring)
	require.NoError(t, err)
	tasks := personaltask.New(vault, time.Now)
	done, err := s.store.MoveTasks(t.Context())
	require.NoError(t, err)
	require.Equal(t, []string{moved}, done.Made)

	// This version trashes a page it moved, and gives another an
	// assignee.
	require.NoError(t, s.store.TrashPage(t.Context(), "owner", moved))
	made := give("made since", "bot")
	done, err = s.store.MoveTasks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, done.Made)
	assert.Empty(t, done.Again)
	assert.Empty(t, done.Diverged)
	_, err = tasks.Get(t.Context(), made)
	require.ErrorIs(t, err, personaltask.ErrUnknown)

	s.open(t, time.Now)
	s.store.AsEarlierVersion()
	require.NoError(t, s.store.RestorePage(t.Context(), "owner", moved))
	s.open(t, time.Now)
	done, err = s.store.MoveTasks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{moved}, done.Again)
}

// A later start lists what it writes before it moves anything again.
func TestMoveTasks_ListsFromTheStartOfALaterRun(t *testing.T) {
	s := newTasks(t)
	_, err := s.store.MoveTasks(t.Context())
	require.NoError(t, err)
	s.open(t, time.Now)

	given, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "made since", Assignee: "bot"})
	require.NoError(t, err)

	done, err := s.store.MoveTasks(t.Context())
	require.NoError(t, err)
	assert.NotContains(t, done.Made, given.Page)
}

func TestMoveTasks_WritesNoTaskPageItCannotList(t *testing.T) {
	s := newTasks(t)
	_, err := s.store.MoveTasks(t.Context())
	require.NoError(t, err)
	before := coworkFiles(t, s.dir)

	s.store.StopList()
	_, err = s.Give(t.Context(), "owner", document.TaskDraft{Title: "unlisted", Assignee: "bot"})

	require.Error(t, err)
	assert.Equal(t, before, coworkFiles(t, s.dir))
}

// One record that never opens leaves the other tasks moved: records are
// what is written, and it alone is left (ADR-0475 decision 20).
func TestMoveTasks_OneRecordThatDoesNotOpenLeavesTheRestMoved(t *testing.T) {
	s := newTasks(t)
	ids := []string{}
	for _, title := range []string{"one", "two"} {
		given, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: title, Assignee: "bot"})
		require.NoError(t, err)
		ids = append(ids, given.Page)
	}
	_, err := s.store.MoveTasks(t.Context())
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(s.dir, "task."+ids[0]+".blob.cw"), []byte("damaged"), 0o600))
	s.open(t, time.Now)
	s.store.AsEarlierVersion()
	// Only a page written since its task was copied is read against it.
	require.NoError(t, s.store.TrashPage(t.Context(), "owner", ids[0]))
	s.open(t, time.Now)

	done, err := s.store.MoveTasks(t.Context())

	require.ErrorIs(t, err, personaltask.ErrLeft)
	assert.Contains(t, done.Failed, ids[0])
	assert.True(t, s.store.TasksMoved())
}

// A move that could not keep its list has moved nothing.
func TestMoveTasks_IsNotMovedWithoutItsList(t *testing.T) {
	s := newTasks(t)
	_, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: "one", Assignee: "bot"})
	require.NoError(t, err)
	s.store.StopList()

	_, err = s.store.MoveTasks(t.Context())

	require.Error(t, err)
	assert.False(t, s.store.TasksMoved())
}
