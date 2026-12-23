package trash_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/trash"
)

func TestMove(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data home")
	t.Setenv("XDG_DATA_HOME", data)
	at := time.Date(2026, 12, 24, 9, 30, 0, 0, time.Local)
	folder := func() string {
		dir := filepath.Join(root, "work", "bot 도우미")
		require.NoError(t, os.MkdirAll(dir, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "made.txt"), []byte("kept"), 0o600))
		return dir
	}

	first := folder()
	require.NoError(t, trash.Move(first, at))
	assert.NoDirExists(t, first)
	kept, err := os.ReadFile(filepath.Join(data, "Trash/files/bot 도우미/made.txt"))
	require.NoError(t, err)
	assert.Equal(t, "kept", string(kept))
	info, err := os.ReadFile(filepath.Join(data, "Trash/info/bot 도우미.trashinfo"))
	require.NoError(t, err)
	assert.Equal(t, "[Trash Info]\nPath="+filepath.Join(root, "work")+"/bot%20%EB%8F%84%EC%9A%B0%EB%AF%B8\nDeletionDate=2026-12-24T09:30:00\n", string(info))

	// A second of the same name takes a name of its own.
	require.NoError(t, trash.Move(folder(), at))
	assert.FileExists(t, filepath.Join(data, "Trash/files/bot 도우미.2/made.txt"))
	assert.FileExists(t, filepath.Join(data, "Trash/info/bot 도우미.2.trashinfo"))
}

func TestAvailableWhereTheTrashCannotBeMade(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	require.NoError(t, os.MkdirAll(data, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(data, "Trash"), nil, 0o600))
	t.Setenv("XDG_DATA_HOME", data)

	assert.ErrorIs(t, trash.Available(filepath.Join(root, "folder")), trash.ErrUnavailable)
}

func TestMoveFollowsNoLink(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	outside := filepath.Join(root, "outside")
	require.NoError(t, os.MkdirAll(outside, 0o700))
	link := filepath.Join(root, "link")
	require.NoError(t, os.Symlink(outside, link))

	require.NoError(t, trash.Move(link, time.Now()))
	assert.DirExists(t, outside)
}
