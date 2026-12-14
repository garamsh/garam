package naruworkspace_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/naruworkspace"
)

func TestStartProcess_StartsOnceByIDAndAnswersTheSessionAfter(t *testing.T) {
	f := newFleet(t)
	p := run(t, f.config(&memoryStore{}, nil))
	_, _, err := p.Create(t.Context(), "proc", workspaceSpec())
	require.NoError(t, err)
	waitPhase(t, p, "proc", v1alpha1.PhaseRunning)

	first, err := p.StartProcess(t.Context(), "proc", "run-1", []string{"true"}, time.Minute)
	require.NoError(t, err)
	again, err := p.StartProcess(t.Context(), "proc", "run-1", []string{"true"}, time.Minute)
	require.NoError(t, err)

	assert.Equal(t, first.Running, again.Running, "a repeat of the request answers the same session")
	_, err = p.StartProcess(t.Context(), "proc", "run-1", []string{"false"}, time.Minute)
	assert.ErrorIs(t, err, v1alpha1.ErrConflict, "another command under the id is refused")
}

func TestStartProcess_RefusesWhatTheMachineAPICannotTake(t *testing.T) {
	f := newFleet(t)
	p := run(t, f.config(&memoryStore{}, nil))

	_, err := p.StartProcess(t.Context(), "Bad Name", "run-1", []string{"true"}, 0)
	assert.ErrorIs(t, err, v1alpha1.ErrInvalid)
	_, err = p.StartProcess(t.Context(), "proc", "run-1", []string{"true"}, naruworkspace.MaxProcessRun+time.Second)
	assert.ErrorIs(t, err, v1alpha1.ErrInvalid, "a session runs at most the Machine API's bound")
	_, err = p.StartProcess(t.Context(), "absent", "run-1", []string{"true"}, 0)
	assert.ErrorIs(t, err, v1alpha1.ErrNotFound)
}
