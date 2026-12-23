package agenthome_test

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
)

func TestConversation_IsForgottenThoughAnotherWorktreeHasItsBranch(t *testing.T) {
	root := t.TempDir()
	c := agenthome.NewConversation(root, "0b6f3f0e-5c1c-4a53-9d2e-1f7f6a0c1a11")
	made, err := agenthome.PrepareConversation(root, agenthome.ConfigFolder{}, &v1alpha1.Home{}, "one", c)
	require.NoError(t, err)
	require.NoError(t, c.Keep("session-1"))
	branch := "conversation/" + filepath.Base(made.Dir)
	repo := filepath.Join(root, "repo")
	out, err := exec.Command("git", "-C", repo, "worktree", "add", "--force", filepath.Join(root, "other"), branch).CombinedOutput()
	require.NoError(t, err, string(out))

	require.NoError(t, c.Forget())

	assert.NoDirExists(t, made.Dir)
	assert.Empty(t, c.Session())
	assert.Error(t, exec.Command("git", "-C", repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).Run())
}
