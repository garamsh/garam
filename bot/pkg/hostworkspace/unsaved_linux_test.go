package hostworkspace

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

func TestUnsaved_ACloneIsProvedUntilItHoldsSomethingOfItsOwn(t *testing.T) {
	p, _, copied := cloned(t)
	_, err := p.Unsaved(t.Context(), "worker")
	require.ErrorIs(t, err, ErrRunning)
	_, err = p.Stop(t.Context(), "worker", time.Second)
	require.NoError(t, err)
	waitPhase(t, p, "worker", v1alpha1.PhaseStopped)

	got, err := p.Unsaved(t.Context(), "worker")

	require.NoError(t, err)
	assert.True(t, got.Proved, "%+v", got)
	require.NotEmpty(t, got.Repositories)
	assert.Equal(t, "copy", got.Repositories[0].Path)

	commitIn(t, copied, "new", "first")
	got, err = p.Unsaved(t.Context(), "worker")
	require.NoError(t, err)
	assert.False(t, got.Proved, "%+v", got)

	_, err = bring(t, p, workBranch)
	require.NoError(t, err)
	got, err = p.Unsaved(t.Context(), "worker")
	require.NoError(t, err)
	assert.True(t, got.Proved, "brought back: %+v", got)
}

func TestUnsaved_AFolderThatCannotBeCheckedIsNotProved(t *testing.T) {
	p, _, copied := cloned(t)
	_, err := p.Stop(t.Context(), "worker", time.Second)
	require.NoError(t, err)
	waitPhase(t, p, "worker", v1alpha1.PhaseStopped)
	// The command that checks does not run.
	p.bubblewrap.helperArgs = append(p.bubblewrap.helperArgs, "no-such-flag")

	got, err := p.Unsaved(t.Context(), "worker")

	require.NoError(t, err)
	assert.False(t, got.Proved)
	assert.True(t, got.Unreadable)
	assert.DirExists(t, filepath.Join(copied, ".git"))
}
