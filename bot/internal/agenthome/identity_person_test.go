package agenthome_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/agenthome"
)

func TestPersonGit_TheCommitIsTheBotsAndUnsignedWhateverThePersonsConfigurationSays(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("there is no git")
	}
	home, repo := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(
		"[user]\n\tname = A Person\n\temail = person@example.com\n[commit]\n\tgpgsign = true\n[tag]\n\tgpgsign = true\n[gpg]\n\tprogram = false\n[alias]\n\tsaid = log -1 --format=%an/%ae/%cn/%ce\n"), 0o600))
	run := func(args ...string) string {
		cmd := exec.Command(git, args...)
		cmd.Dir = repo
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GIT_CONFIG_NOSYSTEM=1"}, agenthome.PersonGit("dodam")...)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return string(out)
	}

	run("init", "-q")
	run("commit", "-q", "--allow-empty", "-m", "one")
	run("tag", "-a", "-m", "one", "v1")

	assert.Equal(t, "dodam/dodam@users.noreply.garam.sh/dodam/dodam@users.noreply.garam.sh\n", run("said"),
		"the person's aliases hold")
}
