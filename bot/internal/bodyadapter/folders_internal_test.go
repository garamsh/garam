package bodyadapter

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

func testFolders(t *testing.T) (folders, *time.Time, *bool) {
	t.Helper()
	now, full := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC), false
	f := newFolders(t.TempDir())
	f.now = func() time.Time { return now }
	f.full = func(string) (bool, error) { return full, nil }

	return f, &now, &full
}

func TestFolders_SweepRemovesWorkOfThirtyDaysAgoAndNothingElse(t *testing.T) {
	f, now, _ := testFolders(t)
	chat, old, open, young, broken := conversationfolder.Of("chat"), conversationfolder.Of("old"),
		conversationfolder.Of("open"), conversationfolder.Of("young"), conversationfolder.Of("broken")
	for folder, kind := range map[string]kind{chat: kindChat, old: kindWork, open: kindWork, broken: kindWork} {
		_, err := f.make(folder, kind)
		require.NoError(t, err)
	}
	require.NoError(t, os.WriteFile(f.recordOf(broken), nil, 0o600))
	require.NoError(t, os.Mkdir(f.path(old)+newSuffix, 0o700))
	require.NoError(t, os.Mkdir(f.path(chat)+goneSuffix, 0o700))
	*now = now.Add(time.Hour)
	_, err := f.make(young, kindWork)
	require.NoError(t, err)
	*now = now.Add(workKept - time.Hour)

	require.NoError(t, f.sweep(open))

	left, err := os.ReadDir(filepath.Join(f.body, conversationfolder.Parent))
	require.NoError(t, err)
	var names []string
	for _, entry := range left {
		names = append(names, conversationfolder.Parent+"/"+entry.Name())
	}
	assert.ElementsMatch(t, []string{chat, open, young, broken}, names)
}

func TestFolders_MakesNoneWhereTheVolumeIsNineTenthsFull(t *testing.T) {
	f, _, full := testFolders(t)
	folder := conversationfolder.Of("chat")

	*full = true
	_, err := f.make(folder, kindChat)
	require.ErrorIs(t, err, errFull)
	assert.NoDirExists(t, f.path(folder))
	*full = false
	_, err = f.make(folder, kindChat)
	require.NoError(t, err)
	assert.DirExists(t, f.path(folder))
}

func TestFolders_TakesALinkForNoFolderOfAConversation(t *testing.T) {
	f, _, _ := testFolders(t)
	folder, elsewhere := conversationfolder.Of("chat"), conversationfolder.Of("other")
	_, err := f.make(elsewhere, kindChat)
	require.NoError(t, err)
	require.NoError(t, os.Symlink(f.path(elsewhere), f.path(folder)))

	_, err = f.read(folder)
	require.ErrorIs(t, err, errBroken)
	require.NoError(t, f.remove(folder))
	assert.FileExists(t, f.recordOf(elsewhere), "what the link led to stays")
}

func TestFolders_TheVolumeOfAnEarlierBodyIsRefused(t *testing.T) {
	for _, name := range []string{"adapter.json", "core", "core.db"} {
		body := t.TempDir()
		_, err := New(Config{Folder: body})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(body, name), []byte("of the earlier body"), 0o600))

		_, err = New(Config{Folder: body})

		require.ErrorContains(t, err, "the body of an earlier version", name)
	}
}
