package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/task"
)

// directory knows the owner, one bot, and a group that resolves to it.
type directory struct{}

func (directory) Resolve(_ context.Context, id string) (participant.Participant, error) {
	switch id {
	case participant.OwnerID:
		return participant.Participant{ID: id, Kind: participant.KindPerson}, nil
	case "bot":
		return participant.Participant{ID: id, Kind: participant.KindBot}, nil
	case "team":
		return participant.Participant{ID: "bot", Kind: participant.KindBot}, nil
	}
	return participant.Participant{}, participant.ErrUnknown
}

func TestWorkTaskService_GivesATaskToNoOneUnknownAndToNoGroup(t *testing.T) {
	own := ownRecords(t)
	own.People = directory{}
	s := app.NewWorkTaskService(own, orgWork{}, movedTo{is: true})

	for _, to := range []string{"nobody", "team"} {
		_, err := s.Create(t.Context(), "", worktask.Draft{ID: "t-" + to, Title: "pick", Assignee: to})
		require.Error(t, err, to)
	}
	_, err := s.Create(t.Context(), "", worktask.Draft{ID: "t1", Title: "pick", Assignee: "bot"})
	require.NoError(t, err)
}

func TestWorkTaskService_ListsNoTaskTheOwnerIsNotIn(t *testing.T) {
	own := ownRecords(t)
	_, err := own.Store.Give(t.Context(), personaltask.Gift{ID: "theirs", By: "lead", To: "bot", Title: "x"})
	require.NoError(t, err)
	s := app.NewWorkTaskService(own, orgWork{}, movedTo{is: true})

	got, err := s.List(t.Context(), false)

	require.NoError(t, err)
	assert.Empty(t, got.Tasks)
}

// A question is the reader's while they are the one to answer it: not
// their own, and not one already answered.
func TestWorkTaskService_SaysYoursOfAQuestionTheOwnerCanAnswer(t *testing.T) {
	own := ownRecords(t)
	own.People = directory{}
	s := app.NewWorkTaskService(own, orgWork{}, movedTo{is: true})
	_, err := s.Create(t.Context(), "", worktask.Draft{
		ID: "asked", Title: "x", Assignee: "bot", Ask: &worktask.Ask{Text: "can you?"},
	})
	require.NoError(t, err)
	_, err = own.Store.Give(t.Context(), personaltask.Gift{
		ID: "asking", By: "bot", To: participant.OwnerID, Title: "y",
		Ask: &task.Question{Text: "which?"},
	})
	require.NoError(t, err)
	yours := func(id string) bool {
		got, err := s.Task(t.Context(), "", id)
		require.NoError(t, err)
		require.Len(t, got.Questions, 1)
		return got.Questions[0].Yours
	}

	assert.False(t, yours("asked"))
	assert.True(t, yours("asking"))
	got, err := s.Task(t.Context(), "", "asking")
	require.NoError(t, err)
	_, err = s.Answer(t.Context(), "", "asking", got.Questions[0].ID, worktask.AnswerDraft{Words: "this"})
	require.NoError(t, err)
	assert.False(t, yours("asking"))
}

func TestWorkTaskService_RefusesOtherWordsUnderAnIDAlreadyUsed(t *testing.T) {
	s := app.NewWorkTaskService(ownRecords(t), orgWork{}, movedTo{is: true})
	draft := worktask.Draft{ID: "t1", Title: "one"}
	_, err := s.Create(t.Context(), "", draft)
	require.NoError(t, err)
	_, err = s.Create(t.Context(), "", draft)
	require.NoError(t, err)
	require.NoError(t, s.Comment(t.Context(), "", "t1", "c1", "first"))
	require.NoError(t, s.Comment(t.Context(), "", "t1", "c1", "first"))

	draft.Title = "two"
	_, err = s.Create(t.Context(), "", draft)
	require.ErrorIs(t, err, personaltask.ErrIDUsed)
	require.ErrorIs(t, s.Comment(t.Context(), "", "t1", "c1", "second"), personaltask.ErrIDUsed)
}

// The list says how many tasks it lacks, each once, whether its record
// does not open or its page gave none.
func TestWorkTaskService_SaysWhatItCouldNotOpen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cowork")
	store, err := disk.Open(t.Context(), dir, &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	own := worktask.Personal{Store: store.TaskRecords(), People: ownerAndBots{}}
	for _, id := range []string{"a", "b"} {
		_, err := own.Store.Give(t.Context(), personaltask.Gift{ID: id, By: participant.OwnerID, Title: id})
		require.NoError(t, err)
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "task.a.blob.cw"), []byte("damaged"), 0o600))
	s := app.NewWorkTaskService(own, orgWork{}, movedTo{is: true, unmoved: []string{"a", "page"}})

	got, err := s.List(t.Context(), false)

	require.NoError(t, err)
	assert.Len(t, got.Tasks, 1)
	assert.Equal(t, 2, got.Unopened)
	assert.False(t, got.Locked)
}

func TestWorkTaskService_SaysTheKeychainKeepsThePersonalTasksShut(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{Shut: true}, time.Now)
	require.NoError(t, err)
	own := worktask.Personal{Store: store.TaskRecords(), People: ownerAndBots{}}
	orgs := orgWork{list: worktask.List{Tasks: []worktask.Task{{Space: "acme", ID: "w"}}}}

	for _, moved := range []bool{true, false} {
		got, err := app.NewWorkTaskService(own, orgs, movedTo{is: moved}).List(t.Context(), false)

		require.NoError(t, err)
		assert.True(t, got.Locked)
		assert.Len(t, got.Tasks, 1)
	}
}
