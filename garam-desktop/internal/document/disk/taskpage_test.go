package disk_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Every way the app makes a task, as the draft each sends: written with
// /task or from selected words or a comment inside a page, from a chat
// message, and with no page at all.
func TestTaskService_EveryWayOfMakingATaskMakesOne(t *testing.T) {
	s := newTasks(t)
	ctx := t.Context()
	page, err := s.store.CreatePage(ctx, participant.OwnerID, "", "")
	require.NoError(t, err)
	said, err := s.store.AddComment(ctx, participant.OwnerID, page.ID, document.CommentDraft{Body: "check a/b"})
	require.NoError(t, err)

	for way, draft := range map[string]document.TaskDraft{
		"/task, not yet titled":    {Parent: page.ID, Body: "do it"},
		"selected words":           {Parent: page.ID, Title: "read and/or write"},
		"a comment":                {Parent: page.ID, Title: ".env is missing", Origin: "comment/" + page.ID + "/" + said.ID},
		"a chat message":           {Title: "answer 24/7", Origin: "chat/m1"},
		"with no page of its own":  {Title: "plain"},
		"inside another task page": {Parent: page.ID, Title: "outer"},
	} {
		t.Run(way, func(t *testing.T) {
			task, err := s.Give(ctx, participant.OwnerID, draft)
			require.NoError(t, err)
			made, err := s.store.Page(ctx, task.Page)
			require.NoError(t, err)
			assert.Equal(t, draft.Parent, made.Parent)
			assert.Equal(t, draft.Title, made.Title)

			inner, err := s.Give(ctx, participant.OwnerID, document.TaskDraft{Parent: task.Page, Title: "inner"})
			require.NoError(t, err, "a task's page holds tasks too")
			assert.NotEmpty(t, inner.Page)
		})
	}
}

func TestTaskService_TwoTasksOfOneTitleInAPageAreToldApart(t *testing.T) {
	s := newTasks(t)
	ctx := t.Context()
	page, err := s.store.CreatePage(ctx, participant.OwnerID, "", "")
	require.NoError(t, err)
	titles := []string{}
	for range 2 {
		task, err := s.Give(ctx, participant.OwnerID, document.TaskDraft{Parent: page.ID, Title: "ship"})
		require.NoError(t, err)
		made, err := s.store.Page(ctx, task.Page)
		require.NoError(t, err)
		titles = append(titles, made.Title)
	}
	assert.Equal(t, []string{"ship", "ship (2)"}, titles)
}
