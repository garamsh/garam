package engineprograms_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/engineprograms"
)

// put writes a command of name into dir with mode.
func put(t *testing.T, dir, name string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 1\n"), mode))
}

func TestMissingNamesEachProgramThePathDoesNotHold(t *testing.T) {
	dir := t.TempDir()
	assert.Equal(t, []string{"codex", "codex-acp"}, engineprograms.Missing("codex", dir, ""))

	put(t, dir, "codex", 0o700)
	assert.Equal(t, []string{"codex-acp"}, engineprograms.Missing("codex", dir, ""))

	// A file nobody can run is no program.
	put(t, dir, "codex-acp", 0o600)
	assert.Equal(t, []string{"codex-acp"}, engineprograms.Missing("codex", dir, ""))

	put(t, t.TempDir(), "codex-acp", 0o700)
	require.NoError(t, os.Chmod(filepath.Join(dir, "codex-acp"), 0o700))
	assert.Empty(t, engineprograms.Missing("codex", dir, ""))
	assert.Equal(t, []string{"opencode"}, engineprograms.Missing("opencode", dir, ""))
	assert.Equal(t, []string{"claude"}, engineprograms.Missing("claude-code", dir, ""))
}

func TestElsewhereSeesThePersonsOwnFolders(t *testing.T) {
	for _, below := range []string{".local/bin", ".npm-global/bin", ".nvm/versions/node/v26.0.0/bin"} {
		home := t.TempDir()
		assert.False(t, engineprograms.Elsewhere([]string{"codex"}, home, ""), below)
		put(t, filepath.Join(home, below), "codex", 0o700)
		assert.True(t, engineprograms.Elsewhere([]string{"codex"}, home, ""), below)
		assert.False(t, engineprograms.Elsewhere([]string{"codex-acp"}, home, ""), below)
	}
	own := t.TempDir()
	put(t, own, "codex", 0o700)
	assert.True(t, engineprograms.Elsewhere([]string{"codex"}, t.TempDir(), own))
	// A system folder of the PATH is not the person's own.
	assert.False(t, engineprograms.Elsewhere([]string{"sh"}, t.TempDir(), "/usr/bin:/bin"))
}

// Claude Code's installer links the command below the home, which no
// PATH need hold.
func TestClaudeIsTheSystemsElseTheOneItsInstallerLinks(t *testing.T) {
	home, system := t.TempDir(), t.TempDir()
	own := filepath.Join(home, engineprograms.ClaudeInstalled)
	assert.Empty(t, engineprograms.Claude(system, own))

	versions := filepath.Join(home, ".local/share/claude/versions")
	put(t, versions, "2.0.0", 0o700)
	require.NoError(t, os.MkdirAll(filepath.Dir(own), 0o700))
	require.NoError(t, os.Symlink(filepath.Join(versions, "2.0.0"), own))
	assert.Equal(t, own, engineprograms.Claude(system, own))
	assert.Empty(t, engineprograms.Missing("claude-code", system, home))
	assert.Equal(t, []string{"claude"}, engineprograms.Missing("claude-code", system, ""))

	put(t, system, "claude", 0o700)
	assert.Equal(t, filepath.Join(system, "claude"), engineprograms.Claude(system, own))

	// Another folder of the person's holds none a Bot runs.
	other := t.TempDir()
	put(t, filepath.Join(other, ".npm-global/bin"), "claude", 0o700)
	assert.Equal(t, []string{"claude"}, engineprograms.Missing("claude-code", t.TempDir(), other))

	// A link to nothing is no claude.
	require.NoError(t, os.Remove(filepath.Join(versions, "2.0.0")))
	assert.Equal(t, []string{"claude"}, engineprograms.Missing("claude-code", t.TempDir(), home))
}
