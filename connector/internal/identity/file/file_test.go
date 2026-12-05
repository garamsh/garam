package file_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/connector/internal/identity/file"
	"github.com/garamsh/garam/lib/errorx"
)

// private answers a directory its owner alone may enter.
func private(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	require.NoError(t, os.Mkdir(dir, 0o700))
	return dir
}

func TestLoad_RefusesAFileOtherAccountsRead(t *testing.T) {
	dir := private(t)
	path := filepath.Join(dir, "identity.json")
	require.NoError(t, os.WriteFile(path, []byte(`{}`), 0o600))
	require.NoError(t, os.Chmod(path, 0o640))
	store, err := file.Open(dir, slog.Default())
	require.NoError(t, err)

	_, err = store.Load(context.Background())

	assert.True(t, errorx.IsKind(err, errorx.KindFailedPrecondition), err)
}

func TestOpen_HoldsTheDirectoryAlone(t *testing.T) {
	dir := private(t)
	first, err := file.Open(dir, slog.Default())
	require.NoError(t, err)

	_, err = file.Open(dir, slog.Default())
	require.Error(t, err)

	require.NoError(t, first.Close())
	second, err := file.Open(dir, slog.Default())
	require.NoError(t, err)
	assert.NoError(t, second.Close())
}

func TestOpen_RefusesAnOpenDirectoryAndLeavesItsMode(t *testing.T) {
	dir := private(t)
	require.NoError(t, os.Chmod(dir, 0o750))

	_, err := file.Open(dir, slog.Default())

	require.ErrorContains(t, err, dir)
	require.ErrorContains(t, err, "0750")
	info, err := os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o750), info.Mode().Perm())
}

// A directory that cannot be read cannot be synced, and the rename has
// already replaced the file.
func TestSave_SucceedsWhenOnlyTheDirectorySyncFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens any directory")
	}
	dir := private(t)
	store, err := file.Open(dir, slog.Default())
	require.NoError(t, err)
	require.NoError(t, os.Chmod(dir, 0o300))
	t.Cleanup(func() { assert.NoError(t, os.Chmod(dir, 0o700)) })

	err = store.Save(context.Background(), identity.State{Presented: "digest"})

	require.NoError(t, err)
	state, err := store.Load(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "digest", state.Presented)
}
