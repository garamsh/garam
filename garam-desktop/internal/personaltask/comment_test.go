package personaltask_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/task"
)

func commented(t *testing.T) *folder {
	t.Helper()
	f := newFolder(t)
	_, err := f.Create(t.Context(), personaltask.Task{
		ID: "p1", Title: "one", Status: task.StatusPlanned, Assignee: "bot", RequestedBy: "owner",
		Readers: []string{"reader"},
	})
	require.NoError(t, err)
	return f
}

// What is kept on disk is read by every release after this one.
func TestStore_KeepsACommentUnderTheNamesItHad(t *testing.T) {
	f := commented(t)
	_, err := f.Comment(t.Context(), "p1", "bot", "c1", "done [@r](person:reader)")
	require.NoError(t, err)
	_, err = f.EditComment(t.Context(), "p1", "bot", "c1", "all done")
	require.NoError(t, err)

	data, err := f.vault.Blob("task.p1")
	require.NoError(t, err)
	assert.Contains(t, string(data), `"readers":["reader"],"comments":[{"id":"c1","by":"bot",`+
		`"body":"all done","at":"2026-12-28T09:00:00Z","editedAt":"2026-12-28T09:00:00Z"}]`)
}

func TestStore_AddsACommentSentAgainOnce(t *testing.T) {
	f := commented(t)
	first, err := f.Comment(t.Context(), "p1", "bot", "c1", "one")
	require.NoError(t, err)
	again, err := f.Comment(t.Context(), "p1", "bot", "c1", "one")
	require.NoError(t, err)

	assert.Len(t, again.Comments, 1)
	assert.Equal(t, first.Version, f.task(t, "p1").Version)
	// A comment refuses no write of the task's words.
	assert.Equal(t, 1, f.task(t, "p1").Written)
	_, err = f.Comment(t.Context(), "p1", "owner", "c1", "one")
	require.ErrorIs(t, err, task.ErrCommentAuthor)
}

func TestStore_HoldsACommentToTheRules(t *testing.T) {
	f := commented(t)
	add := func(id, body string) error {
		_, err := f.Comment(t.Context(), "p1", "bot", id, body)
		return err
	}
	require.ErrorIs(t, add("c1", "  "), task.ErrComment)
	require.ErrorIs(t, add("c1", strings.Repeat("a", task.MaxCommentBytes+1)), task.ErrComment)
	require.ErrorIs(t, add("c1", "[@s](person:stranger)"), task.ErrMention)
	require.ErrorIs(t, add("a/b", "one"), personaltask.ErrID)
	require.NoError(t, add("c1", "[@o](person:owner)"))

	_, err := f.EditComment(t.Context(), "p1", "owner", "c1", "mine")
	require.ErrorIs(t, err, task.ErrCommentAuthor)
	_, err = f.EditComment(t.Context(), "p1", "bot", "c1", "[@s](person:stranger)")
	require.ErrorIs(t, err, task.ErrMention)
	_, err = f.DeleteComment(t.Context(), "p1", "reader", "c1")
	require.ErrorIs(t, err, task.ErrCommentAuthor)
	_, err = f.DeleteComment(t.Context(), "p1", "owner", "c2")
	require.ErrorIs(t, err, personaltask.ErrUnknownComment)
	got, err := f.DeleteComment(t.Context(), "p1", "owner", "c1")
	require.NoError(t, err)
	assert.Empty(t, got.Comments)
}

func TestStore_RefusesACommentPastWhatATaskHolds(t *testing.T) {
	f := commented(t)
	_, err := f.Change(t.Context(), "p1", 0, func(got *personaltask.Task) error {
		got.Comments = make([]personaltask.Comment, task.MaxComments)
		return nil
	})
	require.NoError(t, err)
	_, err = f.Comment(t.Context(), "p1", "bot", "c1", "one")
	require.ErrorIs(t, err, task.ErrComments)
}

// A task with a comment or a reader since it was copied has changed, so
// a later write of its page does not take them away.
func TestCopy_KeepsTheCommentsOfATaskItsPageWasWrittenAgainOver(t *testing.T) {
	f := newFolder(t)
	p := taskPage("p1", "words")
	f.copy(t, p)
	_, err := f.Comment(t.Context(), "p1", "bot", "c1", "one")
	require.NoError(t, err)

	p.Body = "other words"
	assert.Equal(t, []string{"p1"}, f.copy(t, p).Diverged)
	assert.Len(t, f.task(t, "p1").Comments, 1)
}

func TestStore_RefusesAWriteOfReadersReadBeforeTheyWereWritten(t *testing.T) {
	f := commented(t)
	read := func(who string) error {
		_, err := f.Change(t.Context(), "p1", 1, func(got *personaltask.Task) error {
			got.Readers = []string{who}
			return nil
		})
		return err
	}
	require.NoError(t, read("first"))
	require.ErrorIs(t, read("second"), task.ErrChanged)
}
