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

// program writes a command that is a program by itself, as opencode's
// installer leaves it.
func program(t *testing.T, file string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
	require.NoError(t, os.WriteFile(file, []byte("\x7fELF made up"), 0o700))
	require.NoError(t, os.Chmod(file, mode))
}

func TestOpencodeIsTheSystemsElseTheOneItsInstallerPuts(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	system := t.TempDir()
	own := filepath.Join(home, engineprograms.OpencodeInstalled)
	assert.Equal(t, []string{"opencode"}, engineprograms.Missing("opencode", system, home))

	program(t, own, 0o755)
	assert.Equal(t, own, engineprograms.Opencode(system, home))
	assert.Empty(t, engineprograms.Missing("opencode", system, home))

	// A link of a system folder to the installer's file is that file.
	link := filepath.Join(system, "opencode")
	require.NoError(t, os.Symlink(own, link))
	assert.Equal(t, own, engineprograms.Opencode(system, home))

	// One to any other file of the home is none a workspace is given.
	other := filepath.Join(home, "tools", "opencode")
	program(t, other, 0o755)
	require.NoError(t, os.Remove(own))
	require.NoError(t, os.Remove(link))
	require.NoError(t, os.Symlink(other, link))
	assert.Equal(t, []string{"opencode"}, engineprograms.Missing("opencode", system, home))

	require.NoError(t, os.Remove(link))
	program(t, link, 0o755)
	assert.Equal(t, link, engineprograms.Opencode(system, home))
}

// Which folders beside the system's a workspace is shown is the place's
// to say, so a link out of the home is the person's opencode.
func TestOpencodeCountsALinkOfTheSystemsThatLeadsOutOfTheHome(t *testing.T) {
	home, system := t.TempDir(), t.TempDir()
	shown := filepath.Join(t.TempDir(), "opencode")
	program(t, shown, 0o755)
	link := filepath.Join(system, "opencode")
	require.NoError(t, os.Symlink(shown, link))

	assert.Equal(t, link, engineprograms.Opencode(system, home))
	assert.Empty(t, engineprograms.Missing("opencode", system, home))
}

func TestOwnOpencodeFollowsALinkedFolderOfItsPlace(t *testing.T) {
	home := t.TempDir()
	kept, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	program(t, filepath.Join(kept, "bin", "opencode"), 0o755)
	require.NoError(t, os.Symlink(kept, filepath.Join(home, ".opencode")))
	own := filepath.Join(home, engineprograms.OpencodeInstalled)

	file, ok := engineprograms.OwnOpencode(own)
	assert.True(t, ok)
	assert.Equal(t, filepath.Join(kept, "bin", "opencode"), file)

	// The folder the link leads to is held to the same.
	require.NoError(t, os.Chmod(kept, 0o777))
	_, ok = engineprograms.OwnOpencode(own)
	assert.False(t, ok)
}

func TestOpencodeRefusedIsSomethingAtTheInstallersPlaceThatIsNotTaken(t *testing.T) {
	home := t.TempDir()
	own := filepath.Join(home, engineprograms.OpencodeInstalled)
	assert.False(t, engineprograms.OpencodeRefused(home), "nothing there")
	put(t, filepath.Dir(own), "opencode", 0o700)
	assert.True(t, engineprograms.OpencodeRefused(home), "a script")
	program(t, own, 0o755)
	assert.False(t, engineprograms.OpencodeRefused(home), "a program")
}

func TestOwnOpencodeTakesOneProgramOnlyThePersonWrites(t *testing.T) {
	for name, lay := range map[string]func(t *testing.T, own string){
		"a link": func(t *testing.T, own string) {
			file := filepath.Join(t.TempDir(), "opencode")
			program(t, file, 0o755)
			require.NoError(t, os.MkdirAll(filepath.Dir(own), 0o700))
			require.NoError(t, os.Symlink(file, own))
		},
		"a script":            func(t *testing.T, own string) { put(t, filepath.Dir(own), "opencode", 0o700) },
		"a file others write": func(t *testing.T, own string) { program(t, own, 0o775) },
		"a file nobody runs":  func(t *testing.T, own string) { program(t, own, 0o644) },
		"a folder":            func(t *testing.T, own string) { require.NoError(t, os.MkdirAll(own, 0o700)) },
		"a bin folder others write": func(t *testing.T, own string) {
			program(t, own, 0o755)
			require.NoError(t, os.Chmod(filepath.Dir(own), 0o757))
		},
		"an .opencode others write": func(t *testing.T, own string) {
			program(t, own, 0o755)
			require.NoError(t, os.Chmod(filepath.Dir(filepath.Dir(own)), 0o757))
		},
	} {
		t.Run(name, func(t *testing.T) {
			own := filepath.Join(t.TempDir(), engineprograms.OpencodeInstalled)
			lay(t, own)
			_, ok := engineprograms.OwnOpencode(own)
			assert.False(t, ok)
		})
	}
}
