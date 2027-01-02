package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
			acts := NewWorkerActs(&leftRuns{unsaved: test.unsaved, read: test.read}, nil, func() {})
			left, err := acts.Left(t.Context(), "w1")
			require.NoError(t, err)
			assert.Equal(t, test.unknown, left.Unknown)
			assert.Equal(t, test.checked, left.Checked)
		})
	}
}

func TestWorkerActs_LeftOfAWorkerWithNoFilesIsRefused(t *testing.T) {
	acts := NewWorkerActs(&leftRuns{read: worker.ErrState}, nil, func() {})
	_, err := acts.Left(t.Context(), "w1")
	assert.ErrorIs(t, err, worker.ErrState)
}

func TestWorkerActs_DeleteFilesGoesByWhatWasSeen(t *testing.T) {
	runs := &leftRuns{}
	acts := NewWorkerActs(runs, nil, func() {})
	require.NoError(t, acts.DeleteFiles(t.Context(), "w1", "seen"))
	require.NoError(t, acts.DeleteFiles(t.Context(), "w1", ""))
	assert.Equal(t, []string{"checked seen", "unread"}, runs.did)

	for _, refused := range []error{place.ErrFolderChanged, worker.ErrState} {
		runs.refused = refused
		assert.ErrorIs(t, acts.DeleteFiles(t.Context(), "w1", "seen"), ErrFilesChanged)
	}
}
