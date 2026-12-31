package disk_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
)

func (s *tasks) records(t *testing.T) *personaltask.Store {
	t.Helper()
	vault, err := page.Open(t.Context(), s.dir, s.ring)
	require.NoError(t, err)
	return personaltask.New(vault, time.Now)
}

func (s *tasks) move(t *testing.T) personaltask.Copied {
	t.Helper()
	done, err := s.store.MoveTasks(t.Context())
	require.NoError(t, err)
	return done
}

func (s *tasks) give(t *testing.T, title string) string {
	t.Helper()
	given, err := s.Give(t.Context(), "owner", document.TaskDraft{Title: title, Body: "task words", Assignee: "bot"})
	require.NoError(t, err)
	return given.Page
}

func (s *tasks) rewrite(t *testing.T, id, title string) {
	t.Helper()
	held, err := s.store.Page(t.Context(), id)
	require.NoError(t, err)
	_, err = s.store.ChangePage(t.Context(), "owner", id, document.CoworkPageEdit{Title: &title, Version: held.Version})
	require.NoError(t, err)
}

func TestMoveTasks_ReadsNoFolderPutInTheTrashAsAWriteOfItsPages(t *testing.T) {
	s := newTasks(t)
	folder, err := s.store.CreateFolder(t.Context(), "owner", "", "")
	require.NoError(t, err)
	id := s.give(t, "task")
	_, err = s.store.MovePage(t.Context(), "owner", id, folder.ID, "")
	require.NoError(t, err)
	require.Equal(t, []string{id}, s.move(t).Made)
	s.rewrite(t, id, "notes")

	require.NoError(t, s.store.TrashPage(t.Context(), "owner", folder.ID))
	s.open(t, time.Now)
	trashed := s.move(t)
	require.NoError(t, s.store.RestorePage(t.Context(), "owner", folder.ID))
	s.open(t, time.Now)
	restored := s.move(t)

	assert.Empty(t, trashed.Diverged)
	assert.Empty(t, restored.Again)
	assert.Empty(t, restored.Diverged)
	got, err := s.records(t).Get(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, "task", got.Title)
}

func TestMoveTasks_MakesNoTaskOfAPageInATrashedFolder(t *testing.T) {
	s := newTasks(t)
	folder, err := s.store.CreateFolder(t.Context(), "owner", "", "")
	require.NoError(t, err)
	id := s.give(t, "task")
	_, err = s.store.MovePage(t.Context(), "owner", id, folder.ID, "")
	require.NoError(t, err)
	require.NoError(t, s.store.TrashPage(t.Context(), "owner", folder.ID))

	assert.Empty(t, s.move(t).Made)
}

func TestMoveTasks_KeepsWhatAnEarlierVersionWroteBehindALaterWrite(t *testing.T) {
	s := newTasks(t)
	id := s.give(t, "task")
	s.move(t)
	s.store.AsEarlierVersion()
	s.rewrite(t, id, "written by the earlier version")
	s.open(t, time.Now)

	s.rewrite(t, id, "written by this one")
	done := s.move(t)

	assert.Equal(t, []string{id}, done.Again)
}

func TestMoveTasks_SaysNothingOfAPageWhoseWriteFailed(t *testing.T) {
	s := newTasks(t)
	id := s.give(t, "task")
	s.move(t)
	_, err := s.records(t).Change(t.Context(), id, 0, func(got *personaltask.Task) error {
		got.Title = "changed in its file"
		return nil
	})
	require.NoError(t, err)
	held, err := s.store.Page(t.Context(), id)
	require.NoError(t, err)

	s.store.StopPage(id)
	title := "never written"
	_, err = s.store.ChangePage(t.Context(), "owner", id, document.CoworkPageEdit{Title: &title, Version: held.Version})
	require.Error(t, err)
	s.open(t, time.Now)

	assert.Empty(t, s.move(t).Diverged)
}

func TestMoveTasks_ListsAPageThatLeavesTheBotsMemoryWithItsAssignee(t *testing.T) {
	s := newTasks(t)
	id := s.give(t, "task")
	s.store.Reparent(t, id, s.store.ReservedIDs()[0])
	s.move(t)

	s.store.Reparent(t, id, "")

	assert.Empty(t, s.move(t).Made)
}

func TestMoveTasks_MakesAListThatDoesNotOpenAgain(t *testing.T) {
	s := newTasks(t)
	kept, gone := s.give(t, "kept"), s.give(t, "gone")
	s.move(t)
	require.NoError(t, s.records(t).Delete(t.Context(), gone))
	list := filepath.Join(s.dir, "tasks-moved.blob.cw")
	require.NoError(t, os.WriteFile(list, []byte("damaged"), 0o600))
	s.open(t, time.Now)

	// A write of a task's page is not held up by it.
	s.rewrite(t, kept, "still writable")
	done := s.move(t)

	assert.Empty(t, done.Made)
	_, err := s.records(t).Get(t.Context(), gone)
	require.ErrorIs(t, err, personaltask.ErrUnknown)
	require.ErrorContains(t, s.store.Damaged(), "1 of them have no task")
	aside, err := filepath.Glob(list + ".*.damaged")
	require.NoError(t, err)
	assert.Len(t, aside, 1)
}

func TestMoveTasks_LeavesTheListWhereNothingElseOpens(t *testing.T) {
	s := newTasks(t)
	s.give(t, "task")
	s.move(t)
	names, err := filepath.Glob(filepath.Join(s.dir, "*.cw"))
	require.NoError(t, err)
	reserved := s.store.ReservedIDs()
	for _, name := range names {
		if slices.Contains(reserved, strings.TrimSuffix(filepath.Base(name), ".cw")) {
			continue
		}
		require.NoError(t, os.WriteFile(name, []byte("sealed under another key"), 0o600))
	}
	s.open(t, time.Now)

	_, err = s.store.MoveTasks(t.Context())

	require.ErrorIs(t, err, personaltask.ErrList)
	aside, err := filepath.Glob(filepath.Join(s.dir, "*.damaged"))
	require.NoError(t, err)
	assert.Empty(t, aside)
}

func TestMoveTasks_LetsTheStoreGoBetweenBatches(t *testing.T) {
	s := newTasks(t)
	ids := map[string]bool{}
	for i := range disk.MoveBatch + 1 {
		ids[s.give(t, fmt.Sprint("task ", i))] = true
	}
	batches := 0
	s.store.Between(func() {
		batches++
		if batches > 1 {
			return
		}
		// The store is free here, and a page not copied yet is written.
		for id := range ids {
			if _, err := s.records(t).Get(t.Context(), id); err != nil {
				s.rewrite(t, id, "written between")
			}
		}
	})

	done := s.move(t)

	assert.Equal(t, 2, batches)
	assert.Len(t, done.Made, len(ids))
	all, _, err := s.records(t).List(t.Context())
	require.NoError(t, err)
	assert.Condition(t, func() bool {
		for _, got := range all {
			if got.Title == "written between" {
				return true
			}
		}
		return false
	})
}

func TestMoveTasks_FinishesAfterAStopBetweenBatches(t *testing.T) {
	s := newTasks(t)
	var all []string
	for i := range disk.MoveBatch + 1 {
		all = append(all, s.give(t, fmt.Sprint("task ", i)))
	}
	ctx, stop := context.WithCancel(t.Context())
	s.store.Between(stop)
	done, err := s.store.MoveTasks(ctx)
	require.Error(t, err)
	require.Len(t, done.Made, disk.MoveBatch)
	assert.Len(t, done.Failed, 1)

	s.open(t, time.Now)

	assert.Len(t, s.move(t).Made, len(all)-disk.MoveBatch)
}

func TestMoveTasks_SetsNoListOfALaterReleaseAside(t *testing.T) {
	s := newTasks(t)
	s.give(t, "task")
	s.move(t)
	vault, err := page.Open(t.Context(), s.dir, s.ring)
	require.NoError(t, err)
	require.NoError(t, vault.PutBlob("tasks-moved", []byte(`{"format":2}`)))
	s.open(t, time.Now)

	_, err = s.store.MoveTasks(t.Context())

	require.ErrorIs(t, err, personaltask.ErrNewer)
	aside, err := filepath.Glob(filepath.Join(s.dir, "*.damaged"))
	require.NoError(t, err)
	assert.Empty(t, aside)
}
