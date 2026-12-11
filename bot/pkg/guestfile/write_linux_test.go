package guestfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// realDir is a temporary directory by its resolved path, so that no link lies on it.
func realDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	return dir
}

func TestWrite_OnAKernelWithoutOpenat2IsUnsupportedAndWritesNothing(t *testing.T) {
	path := filepath.Join(realDir(t), "token")
	t.Cleanup(func() { openat2 = unix.Openat2 })
	openat2 = func(int, string, *unix.OpenHow) (int, error) { return -1, unix.ENOSYS }

	err := Write(path, strings.NewReader("token"))
	require.ErrorIs(t, err, ErrUnsupported)
	assert.Contains(t, err.Error(), "Linux 5.6", "the refusal says what the system lacks")
	_, err = os.Lstat(path)
	assert.ErrorIs(t, err, os.ErrNotExist, "nothing is written by another way")

	// Control: with openat2 offered, the same write is taken.
	openat2 = unix.Openat2
	require.NoError(t, Write(path, strings.NewReader("token")))
}

func TestWrite_ThroughALinkIsErrLink(t *testing.T) {
	dir := realDir(t)
	elsewhere, linked := filepath.Join(dir, "elsewhere"), filepath.Join(dir, "agent")
	require.NoError(t, os.Mkdir(elsewhere, 0o700))
	require.NoError(t, os.Symlink(elsewhere, linked))

	require.ErrorIs(t, Write(filepath.Join(linked, "token"), strings.NewReader("token")), ErrLink)
	entries, err := os.ReadDir(elsewhere)
	require.NoError(t, err)
	assert.Empty(t, entries, "nothing is written through the link")
}
