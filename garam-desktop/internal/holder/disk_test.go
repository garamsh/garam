//go:build unix

package holder

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// last is the last block of the disk at path.
func last(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // the test's own
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	_, err = f.Seek(-4096, io.SeekEnd)
	require.NoError(t, err)
	said, err := io.ReadAll(f)
	require.NoError(t, err)
	return string(said)
}

func TestMakeDisk_MakesOneOnceAndTouchesNoneThatIsThere(t *testing.T) {
	dir := t.TempDir()
	work, logins := filepath.Join(dir, "work.img"), filepath.Join(dir, "logins.img")
	require.NoError(t, MakeWork(work, 64<<30))
	require.NoError(t, MakeLogins(logins))
	for path, size := range map[string]int64{work: 64 << 30, logins: LoginsSize} {
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, size, info.Size())
		assert.Equal(t, "garam-data: making"+strings.Repeat("\x00", 4096-18), last(t, path))
	}

	require.NoError(t, os.WriteFile(work, []byte("a bot's work"), 0o600))
	require.NoError(t, MakeWork(work, 64<<30))
	held, err := os.ReadFile(work) //nolint:gosec // the test's own
	require.NoError(t, err)
	assert.Equal(t, "a bot's work", string(held))

	nowhere := filepath.Join(dir, "nowhere.img")
	require.NoError(t, os.Symlink(filepath.Join(dir, "gone"), nowhere))
	require.NoError(t, MakeWork(nowhere, 4096))
	assert.NoFileExists(t, filepath.Join(dir, "gone"), "a disk whose place was taken by a link is not made elsewhere")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 3, "nothing is left beside them")
}

func TestMakeDisk_LeavesNoneThatIsNotWhole(t *testing.T) {
	dir := t.TempDir()
	no := errors.New("no")
	require.ErrorIs(t, makeDisk(filepath.Join(dir, "a.img"), 4096, func(string) error { return no }), no)
	require.Error(t, MakeWork(filepath.Join(dir, "none", "a.img"), 4096))
	require.Error(t, MakeWork(filepath.Join(dir, "a.img"), 8191))
	require.Error(t, MakeWork(filepath.Join(dir, "a.img"), 0))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}
