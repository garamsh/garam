package holder

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlaceOf_FollowsAProgramThatIsMovedAndDeleted(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	before, after := filepath.Join(dir, "garam.app"), filepath.Join(dir, ".Trash", "garam.app")
	require.NoError(t, os.MkdirAll(before, 0o700))
	require.NoError(t, os.Mkdir(filepath.Dir(after), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(before, "program"), nil, 0o600))
	f, err := os.Open(filepath.Join(before, "program"))
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	at, err := placeOf(f)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(before, "program"), at)
	require.NoError(t, os.Rename(before, after))
	at, err = placeOf(f)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(after, "program"), at)
	assert.True(t, inTrash(at))
	require.NoError(t, os.RemoveAll(after))
	_, err = placeOf(f)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}
