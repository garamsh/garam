package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// oldState is a system service's state folder with a file, a folder and a link.
func oldState(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "objects", "Bot"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "objects", "Bot", "ada.json"), []byte(`{"name":"ada"}`), 0o600))
	require.NoError(t, os.Symlink("objects/Bot/ada.json", filepath.Join(dir, "latest")))
	return dir
}

// newState is an empty state folder of this account, mode 0700.
func newState(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "garam-bot")
	require.NoError(t, os.Mkdir(dir, 0o700))
	return dir
}

func TestMoveSystemState_CopiesTheOldStateAndThenTurnsTheServiceOff(t *testing.T) {
	from, to := oldState(t), newState(t)
	copied := false
	require.NoError(t, moveSystemState(context.Background(), from, to, os.Getuid(), func(context.Context) error {
		_, err := os.Stat(filepath.Join(to, "objects", "Bot", "ada.json"))
		copied = err == nil
		return nil
	}))
	assert.True(t, copied, "the service is turned off once its state is copied")
	data, err := os.ReadFile(filepath.Join(to, "objects", "Bot", "ada.json"))
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"ada"}`, string(data))
	info, err := os.Stat(filepath.Join(to, "objects", "Bot", "ada.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "a copy keeps its mode")
	link, err := os.Readlink(filepath.Join(to, "latest"))
	require.NoError(t, err)
	assert.Equal(t, "objects/Bot/ada.json", link)
	assert.FileExists(t, filepath.Join(from, "objects", "Bot", "ada.json"), "the old state is left in place")
}

func TestMoveSystemState_RefusesAFolderThatIsNotTheCallersEmptyOne(t *testing.T) {
	turnOff := func(context.Context) error { t.Fatal("nothing is turned off after a refusal"); return nil }
	from := oldState(t)

	full := newState(t)
	require.NoError(t, os.WriteFile(filepath.Join(full, "kept"), nil, 0o600))
	assert.ErrorContains(t, moveSystemState(context.Background(), from, full, os.Getuid(), turnOff), "holds files already")

	open := newState(t)
	require.NoError(t, os.Chmod(open, 0o755))
	assert.ErrorContains(t, moveSystemState(context.Background(), from, open, os.Getuid(), turnOff), "mode 0700")

	assert.ErrorContains(t, moveSystemState(context.Background(), from, newState(t), os.Getuid()+1, turnOff), "mode 0700",
		"another account's folder is not written")
	entries, err := os.ReadDir(open)
	require.NoError(t, err)
	assert.Empty(t, entries, "a refused folder is left empty")
}

func TestCallerUID_IsPkexecsCallerThenSudos(t *testing.T) {
	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	uid, err := callerUID(env(map[string]string{"PKEXEC_UID": "1000", "SUDO_UID": "1001"}))
	require.NoError(t, err)
	assert.Equal(t, 1000, uid)
	uid, err = callerUID(env(map[string]string{"SUDO_UID": "1001"}))
	require.NoError(t, err)
	assert.Equal(t, 1001, uid)
	_, err = callerUID(env(map[string]string{"PKEXEC_UID": "root"}))
	assert.Error(t, err)
	_, err = callerUID(env(nil))
	assert.ErrorContains(t, err, "pkexec")
}
