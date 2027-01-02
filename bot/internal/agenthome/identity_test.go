package agenthome_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/agenthome"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func TestGitIdentityIsTheLowestAndNamesTheBot(t *testing.T) {
	env, err := agenthome.GitIdentity(t.TempDir(), "dodam")
	require.NoError(t, err)
	repo := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repo
		cmd.Env = append([]string{"HOME=" + t.TempDir()}, env...)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, out)

		return strings.TrimSpace(string(out))
	}
	git("init")

	git("commit", "--allow-empty", "-m", "first")
	assert.Equal(t, "dodam <dodam@users.noreply.garam.sh>",
		git("log", "-1", "--format=%an <%ae>"))

	git("config", "user.name", "Own Name")
	assert.Equal(t, "Own Name", git("config", "user.name"),
		"the repository's own name wins")
}

func TestGitIdentityIsNoneWhereNoBotIsNamed(t *testing.T) {
	env, err := agenthome.GitIdentity(t.TempDir(), "")

	require.NoError(t, err)
	assert.Empty(t, env)
}

func TestGitNameVariableIsTheOneAPlaceSets(t *testing.T) {
	assert.Equal(t, hostworkspace.GitNameVariable, agenthome.GitNameVariable)
}

func TestWorkerVariableIsTheOneAPlaceSets(t *testing.T) {
	assert.Equal(t, hostworkspace.WorkerVariable, agenthome.WorkerVariable)
}
