//go:build unix

package app_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/skill"
)

func TestPreview_FollowsNoLinkAndWaitsOnNoPipe(t *testing.T) {
	dir := t.TempDir()
	var picked string
	s := skillService(t, app.SkillSources{PickFile: func() (string, error) { return picked, nil }})

	aim := filepath.Join(dir, "aim")
	require.NoError(t, os.WriteFile(aim, []byte("Text.\n"), 0o600))
	picked = filepath.Join(dir, "link.md")
	require.NoError(t, os.Symlink(aim, picked))
	_, err := s.Preview(t.Context(), app.Import{Kind: skill.KindFile})
	require.Error(t, err)
	assert.Equal(t, "skill.fileRead", codeOf(t, err))

	picked = filepath.Join(dir, "pipe.md")
	require.NoError(t, syscall.Mkfifo(picked, 0o600))
	answered := make(chan error, 1)
	go func() {
		_, err := s.Preview(t.Context(), app.Import{Kind: skill.KindFile})
		answered <- err
	}()
	select {
	case err = <-answered:
		require.Error(t, err)
		assert.Equal(t, "skill.fileRead", codeOf(t, err))
	case <-time.After(5 * time.Second):
		t.Error("the open of a pipe waits for a writer")
		// A writer, so that the call ends.
		w, err := os.OpenFile(picked, os.O_WRONLY, 0) //nolint:gosec // the test's own pipe
		require.NoError(t, err)
		require.NoError(t, w.Close())
		<-answered
	}
}
