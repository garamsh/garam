package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

// leftRuns is WorkerRuns over one dismissed worker's folder.
type leftRuns struct {
	WorkerRuns
	unsaved worker.Unsaved
	read    error
	refused error
	did     []string
}

func (r *leftRuns) Left(context.Context, string) (worker.Unsaved, error) { return r.unsaved, r.read }

func (r *leftRuns) DeleteFiles(_ context.Context, _, checked string) error {
	r.did = append(r.did, "checked "+checked)
	return r.refused
}

func (r *leftRuns) DeleteUnread(context.Context, string) error {
	r.did = append(r.did, "unread")
	return r.refused
}

func TestWorkerActs_LeftSaysWhatCouldNotBeLookedAt(t *testing.T) {
	tests := []struct {
		name    string
		unsaved worker.Unsaved
		read    error
		unknown bool
		checked string
	}{
		{name: "all was looked at", unsaved: worker.Unsaved{Checked: "seen"}, checked: "seen"},
		{name: "some was not", unsaved: worker.Unsaved{Unreadable: true, Checked: "seen"}, unknown: true, checked: "seen"},
		{name: "a repository was not", unknown: true, checked: "seen", unsaved: worker.Unsaved{
			Clones: []worker.UnsavedClone{{Path: "app", Unreadable: true}}, Checked: "seen"}},
		{name: "the check failed", read: errors.New("the daemon is off"), unknown: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			acts := NewWorkerActs(&leftRuns{unsaved: test.unsaved, read: test.read}, nil, nil, func() {}, nil)
			left, err := acts.Left(t.Context(), "w1")
			require.NoError(t, err)
			assert.Equal(t, test.unknown, left.Unknown)
			assert.Equal(t, test.checked, left.Checked)
		})
	}
}

func TestWorkerActs_LeftOfAWorkerWithNoFilesIsRefused(t *testing.T) {
	acts := NewWorkerActs(&leftRuns{read: worker.ErrState}, nil, nil, func() {}, nil)
	_, err := acts.Left(t.Context(), "w1")
	assert.ErrorIs(t, err, worker.ErrState)
}

func TestWorkerActs_DeleteFilesGoesByWhatWasSeen(t *testing.T) {
	runs := &leftRuns{}
	acts := NewWorkerActs(runs, nil, nil, func() {}, nil)
	require.NoError(t, acts.DeleteFiles(t.Context(), "w1", "seen"))
	require.NoError(t, acts.DeleteFiles(t.Context(), "w1", ""))
	assert.Equal(t, []string{"checked seen", "unread"}, runs.did)

	for _, refused := range []error{place.ErrFolderChanged, worker.ErrState} {
		runs.refused = refused
		assert.ErrorIs(t, acts.DeleteFiles(t.Context(), "w1", "seen"), ErrFilesChanged)
	}
}

// stepsOf is the steps of a side Bot's messages, by message.
type stepsOf map[string][]message.Step

func (s stepsOf) Steps(_ context.Context, _, id string, _ int64) (message.StepChanges, error) {
	steps, ok := s[id]
	if !ok {
		return message.StepChanges{}, message.ErrGone
	}
	return message.StepChanges{Steps: steps}, nil
}

type readRuns struct {
	WorkerRuns
	detail worker.Detail
}

func (r readRuns) Read(context.Context, string) (worker.Detail, error) { return r.detail, nil }

func TestWorkerActs_StepsAreThoseOfTheTurnsThatRan(t *testing.T) {
	began := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	runs := readRuns{detail: worker.Detail{Turns: []worker.Turn{
		{ID: "t1", Began: began}, {ID: "t2", Began: began}, {ID: "t3"},
	}}}
	steps := stepsOf{
		"t1": {{ID: "a"}}, "t2": {{ID: "a"}, {ID: "b", Parent: "a"}}, "t3": {{ID: "never"}},
	}
	acts := NewWorkerActs(runs, &MessageService{}, steps, func() {}, nil)

	got, err := acts.Steps(t.Context(), "w1")
	require.NoError(t, err)
	assert.Equal(t, []message.Step{{ID: "t1/a"}, {ID: "t2/a"}, {ID: "t2/b", Parent: "t2/a"}}, got)

	delete(steps, "t1")
	got, err = acts.Steps(t.Context(), "w1")
	require.NoError(t, err)
	assert.Empty(t, got, "a bot that is gone holds none")
}

func TestWorkerActs_StepsOfAChatThatWasNotOpenedAreRefused(t *testing.T) {
	runs := readRuns{detail: worker.Detail{Worker: worker.Worker{Bot: "scout"}}}
	watched := &MessageService{opens: Opens{Access: struct{ botaccess.Service }{}}}
	acts := NewWorkerActs(runs, watched, stepsOf{}, func() {}, nil)

	_, err := acts.Steps(t.Context(), "w1")
	assert.ErrorIs(t, err, ErrChatNotOpened)

	watched.chatsOpened.Store("scout", true)
	_, err = acts.Steps(t.Context(), "w1")
	assert.NoError(t, err)
}

func TestWorkerActs_OpenFolderOpensOnlyAKeptOne(t *testing.T) {
	var opened []string
	open := func(_ context.Context, bot string) error {
		opened = append(opened, bot)
		return nil
	}
	gone := readRuns{detail: worker.Detail{Worker: worker.Worker{SideBot: "w-1"}}}
	err := NewWorkerActs(gone, nil, nil, func() {}, open).OpenFolder(t.Context(), "w1")
	assert.ErrorIs(t, err, worker.ErrState)
	assert.Empty(t, opened)

	kept := readRuns{detail: worker.Detail{Worker: worker.Worker{SideBot: "w-1", Kept: new(int64)}}}
	require.NoError(t, NewWorkerActs(kept, nil, nil, func() {}, open).OpenFolder(t.Context(), "w1"))
	assert.Equal(t, []string{"w-1"}, opened)
}
