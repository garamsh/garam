package hostworkspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKeep(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "xdg")
	t.Setenv("XDG_DATA_HOME", data)
	dir := filepath.Join(root, "workspace")
	outside := filepath.Join(root, "outside")
	write := func(at string) {
		require.NoError(t, os.MkdirAll(filepath.Dir(at), 0o700))
		require.NoError(t, os.WriteFile(at, []byte("x"), 0o600))
	}
	kept := []string{
		"data/memory/topic.md", "data/repo/made.go", "data/repo/.env.example", "data/repo/auth.json",
		"engine/projects/-data/memory/MEMORY.md", "engine/settings.json",
	}
	records := []string{"engine/projects/-data/one.jsonl", "engine/history.jsonl", "home/.codex/sessions/2026/r.jsonl"}
	secrets := []string{
		"engine/.credentials.json", "engine/auth.json", "data/.mcp.json", "data/repo/.env", "home/.ssh/id_ed25519",
		"home/.docker/config.json", "home/.local/share/opencode/auth.json", "data/closed/.netrc",
	}
	for _, at := range append(append(append([]string{}, kept...), records...), secrets...) {
		write(filepath.Join(dir, at))
	}
	write(filepath.Join(dir, "scratch/tmp/file"))
	write(filepath.Join(outside, ".env"))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "data/link")))
	require.NoError(t, os.Chmod(filepath.Join(dir, "data/closed"), 0o000))

	require.NoError(t, keep(dir, "helper", true))

	trashed := filepath.Join(data, "Trash/files/bot-helper")
	for _, at := range kept {
		assert.FileExists(t, filepath.Join(trashed, at), at)
	}
	for _, at := range append(secrets, records...) {
		assert.NoFileExists(t, filepath.Join(trashed, at), at)
		assert.NoFileExists(t, filepath.Join(dir, at), at)
	}
	assert.NoDirExists(t, filepath.Join(trashed, "scratch"))
	assert.FileExists(t, filepath.Join(outside, ".env"), "what a link points at stays")
}

func TestKeep_LeavesTheRecordsUnlessTheChatGoesToo(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "xdg")
	t.Setenv("XDG_DATA_HOME", data)
	dir := filepath.Join(root, "workspace")
	record := filepath.Join(dir, "engine/history.jsonl")
	require.NoError(t, os.MkdirAll(filepath.Dir(record), 0o700))
	require.NoError(t, os.WriteFile(record, nil, 0o600))

	require.NoError(t, keep(dir, "helper", false))

	assert.FileExists(t, filepath.Join(data, "Trash/files/bot-helper/engine/history.jsonl"))
}

func TestKeep_WithNoTrashChangesNothing(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "xdg")
	require.NoError(t, os.MkdirAll(data, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(data, "Trash"), nil, 0o600))
	t.Setenv("XDG_DATA_HOME", data)
	dir := filepath.Join(root, "workspace")
	secret := filepath.Join(dir, "data/.env")
	require.NoError(t, os.MkdirAll(filepath.Dir(secret), 0o700))
	require.NoError(t, os.WriteFile(secret, nil, 0o600))

	require.Error(t, keep(dir, "helper", true))

	assert.FileExists(t, secret)
}
