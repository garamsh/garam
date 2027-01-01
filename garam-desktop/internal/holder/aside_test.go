//go:build unix

package holder

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// holding makes a disk of the logins that holds said.
func holding(t *testing.T, path, said string) {
	t.Helper()
	require.NoError(t, MakeLogins(path))
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.WriteString(said)
	require.NoError(t, err)
	require.NoError(t, f.Close())
}

// The way out of a disk of another key: the old one is kept, and the new
// one is held to the key that is read.
func TestSignInAnew_KeepsTheOldDiskAndStartsOnANewOne(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	p.holdsUntil(t, "new")
	p.Keys.(*keychain).key = bytes.Repeat([]byte{7}, keySize)
	ctx, done := context.WithTimeout(t.Context(), soon)
	defer done()
	require.ErrorIs(t, p.Run(ctx), ErrOtherKey)
	require.NoError(t, SignInAnew(ctx, p.Holder.Folder, p.Holder.Work, p.logins))
	kept, err := PutAside(p.logins)
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Empty(t, p.printed(t))
	p.s.answered = nil
	p.holdsUntil(t, "new")
	assert.NotEmpty(t, p.printed(t))
}

func TestSignInAnew_MakesADiskWhereThereIsNone(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	require.NoError(t, MakeWork(p.Holder.Work, WorkSize))
	require.NoError(t, SignInAnew(t.Context(), p.Holder.Folder, p.Holder.Work, p.logins))
	assert.FileExists(t, p.logins)
	kept, err := PutAside(p.logins)
	require.NoError(t, err)
	assert.Empty(t, kept)
}

func TestSignInAnew_LeavesTheDiskOfALinuxThatIsHeld(t *testing.T) {
	p := programOf(t, func(string, int, *linux) {})
	require.NoError(t, MakeWork(p.Holder.Work, WorkSize))
	holding(t, p.logins, "the logins in use")
	release, err := p.Holder.Folder.Alone(t.Context())
	require.NoError(t, err)
	defer func() { require.NoError(t, release()) }()
	require.ErrorIs(t, SignInAnew(t.Context(), p.Holder.Folder, p.Holder.Work, p.logins), bridge.ErrRuns)
	assert.Empty(t, aside(t, p))
}

func TestPutAside_ListsTheOldestFirstAndRemovesNothingElse(t *testing.T) {
	dir := t.TempDir()
	logins := filepath.Join(dir, "logins.img")
	holding(t, logins, "now")
	later, earlier := "logins-20270102T030405.000.img", "logins-20270101T030405.000.img"
	others := []string{"logins.img", "logins.img.key", "work.img", "logins-notes.img", "logins-20270101T030405.000.img.bak", "20270101T030405.000.img"}
	for _, name := range append([]string{later, earlier}, others[1:]...) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("kept"), 0o600))
	}
	found, err := PutAside(logins)
	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.Equal(t, []string{earlier, later}, []string{found[0].Name, found[1].Name})
	assert.Positive(t, found[0].Bytes)
	for _, name := range append(others, "../"+earlier, "") {
		require.Error(t, RemoveAside(logins, name), name)
	}
	for _, name := range others {
		assert.FileExists(t, filepath.Join(dir, name))
	}
	require.NoError(t, RemoveAside(logins, earlier))
	require.NoError(t, RemoveAside(logins, earlier))
	assert.NoFileExists(t, filepath.Join(dir, earlier))
	assert.FileExists(t, filepath.Join(dir, later))
}

// The room a disk takes is what was written to it, and not its size.
func TestPutAside_SaysTheRoomADiskTakes(t *testing.T) {
	logins := filepath.Join(t.TempDir(), "logins.img")
	holding(t, logins, "now")
	require.NoError(t, os.Rename(logins, filepath.Join(filepath.Dir(logins), "logins-20270101T030405.000.img")))
	found, err := PutAside(logins)
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Less(t, found[0].Bytes, int64(LoginsSize/2))
}
