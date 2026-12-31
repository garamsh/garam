package isolation

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	ada  = identity
	noor = "1c8c6b1f-0e1a-4e6b-9a54-3b2a1d0f8e22"
)

// unmade are entries whose folders nothing has made yet, as on a PC that turned no isolation off.
func unmade(t *testing.T) Entries {
	t.Helper()
	e, _ := entries(t)
	e.dir = filepath.Join(e.top, "garam", "isolation")

	return e
}

func TestTurnOff_WritesWhatOffTakes(t *testing.T) {
	e := unmade(t)

	require.NoError(t, e.TurnOff([]string{ada, noor}))

	assert.True(t, e.Off(ada))
	assert.True(t, e.Off(noor))
	info, err := os.Stat(filepath.Join(e.dir, "1000", ada))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
	left, err := os.ReadDir(filepath.Join(e.dir, "1000"))
	require.NoError(t, err)
	assert.Len(t, left, 2, "no part of a write is left")
}

func TestTurnOff_RefusesWhatIsNoIdentityAndWritesNothing(t *testing.T) {
	for _, identity := range []string{"", "..", "../1001/" + ada, "{" + ada + "}", "ada"} {
		e := unmade(t)

		require.Error(t, e.TurnOff([]string{ada, identity}), identity)

		assert.False(t, e.Off(ada), identity)
	}
}

func TestTurnOff_RefusesAFolderOthersWrite(t *testing.T) {
	e := unmade(t)
	require.NoError(t, e.TurnOff([]string{ada}))
	require.NoError(t, os.Chmod(e.dir, 0o777))

	require.Error(t, e.TurnOff([]string{noor}))

	_, err := os.Lstat(filepath.Join(e.dir, "1000", noor))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestTurnOff_LeavesNoneOfACallThatFailed(t *testing.T) {
	e := unmade(t)
	require.NoError(t, e.TurnOff([]string{ada}))
	// No file is renamed over a folder.
	blocked := "2d9d7c20-1f2b-4f7c-ab65-4c3b2e109f33"
	require.NoError(t, os.Mkdir(filepath.Join(e.dir, "1000", blocked), 0o755))

	require.Error(t, e.TurnOff([]string{ada, noor, blocked}))

	assert.True(t, e.Off(ada), "what was there before the call stays")
	assert.False(t, e.Off(noor))
}

func TestTurnOn_RemovesTheNamedEntriesAlone(t *testing.T) {
	e := unmade(t)
	require.NoError(t, e.TurnOff([]string{ada, noor}))

	require.NoError(t, e.TurnOn([]string{ada}))
	require.NoError(t, e.TurnOn([]string{ada}), "one with none is as asked")
	// Another account's entry is not reached by a path in the place of an identity.
	other := e
	other.user = 1001
	require.NoError(t, other.TurnOff([]string{noor}))
	require.Error(t, e.TurnOn([]string{"../1001/" + noor}))
	assert.True(t, other.Off(noor))

	assert.False(t, e.Off(ada))
	assert.True(t, e.Off(noor))
}

func TestTurnOff_OpensItsOwnFolderTheDaemonCannotRead(t *testing.T) {
	e := unmade(t)
	require.NoError(t, e.TurnOff([]string{ada}))
	require.NoError(t, os.Chmod(filepath.Join(e.dir, "1000"), 0o700))

	require.NoError(t, e.TurnOff([]string{noor}))

	info, err := os.Stat(filepath.Join(e.dir, "1000"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())
}

func TestTurnOff_RefusesAFolderAboveItsOwnTheDaemonCannotRead(t *testing.T) {
	e := unmade(t)
	require.NoError(t, os.Chmod(e.top, 0o700))

	require.Error(t, e.TurnOff([]string{ada}))

	info, err := os.Stat(e.top)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}
