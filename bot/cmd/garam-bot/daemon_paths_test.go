package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultDaemonPaths_AreThePersonsXDGFoldersInTheirSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	t.Setenv("XDG_STATE_HOME", "/home/ada/.state")
	assert.Equal(t, daemonPaths{state: "/home/ada/.state/garam-bot", runtime: "/run/user/1000/garam-bot"}, defaultDaemonPaths())

	t.Setenv("XDG_STATE_HOME", "")
	assert.Equal(t, filepath.Join(home, ".local", "state", "garam-bot"), defaultDaemonPaths().state,
		"XDG_STATE_HOME unset is $HOME/.local/state")

	t.Setenv("XDG_RUNTIME_DIR", "")
	assert.Equal(t, daemonPaths{state: systemStateDir, runtime: systemRuntimeDir}, defaultDaemonPaths(),
		"a system unit's environment names no XDG_RUNTIME_DIR")
}

func TestOwnStateDir_MakesTheStateTheDaemonsAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state", "garam-bot")
	require.NoError(t, ownStateDir(dir))
	info, err := os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())

	require.NoError(t, os.Chmod(dir, 0o755))
	require.NoError(t, ownStateDir(dir))
	info, err = os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm(), "a folder another account could read is closed again")
}

func TestDeveloperModeFromFile_IsOnWhereTheFileIs(t *testing.T) {
	file := filepath.Join(t.TempDir(), "developer-mode")
	on, err := developerModeFromFile(file)
	require.NoError(t, err)
	assert.False(t, on)
	require.NoError(t, os.WriteFile(file, nil, 0o644))
	on, err = developerModeFromFile(file)
	require.NoError(t, err)
	assert.True(t, on)
	on, err = developerModeFromFile("")
	require.NoError(t, err)
	assert.False(t, on, "no file named, no developer mode")
}
