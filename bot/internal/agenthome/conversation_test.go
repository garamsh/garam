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

func TestConversation_ForgettingOneWhoseBranchNamesAnothersLeavesTheOthers(t *testing.T) {
	root := t.TempDir()
	branchOf := func(name string) (agenthome.Conversation, string) {
		c := agenthome.NewConversation(root, name)
		made, err := agenthome.PrepareConversation(root, agenthome.ConfigFolder{}, &v1alpha1.Home{}, "one", c)
		require.NoError(t, err)
		return c, "refs/heads/conversation/" + filepath.Base(made.Dir)
	}
	c, branch := branchOf("0b6f3f0e-5c1c-4a53-9d2e-1f7f6a0c1a11")
	_, others := branchOf("7d1b7f52-2a0e-4c0b-8a77-62d1f0b9e222")
	repo := filepath.Join(root, "repo")
	out, err := exec.Command("git", "-C", repo, "symbolic-ref", branch, others).CombinedOutput()
	require.NoError(t, err, string(out))

	require.NoError(t, c.Forget())

	assert.NoError(t, exec.Command("git", "-C", repo, "rev-parse", "--verify", "--quiet", others).Run(), "the other's branch")
	assert.Error(t, exec.Command("git", "-C", repo, "symbolic-ref", "--quiet", branch).Run())
}
