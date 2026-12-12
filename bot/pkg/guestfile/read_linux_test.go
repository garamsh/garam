//go:build linux

package guestfile_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/guestfile"
)

func readOf(path string, limit int64) (string, error) {
	var out bytes.Buffer
	err := guestfile.Read(path, limit, &out)

	return out.String(), err
}

func TestRead_ReturnsAFileWithinItsBoundAndWritesNothingPastIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	require.NoError(t, os.WriteFile(path, []byte("ten bytes!"), 0o644))

	got, err := readOf(path, 10)
	require.NoError(t, err)
	assert.Equal(t, "ten bytes!", got, "a file of the bound's length is read")

	got, err = readOf(path, 9)
	assert.ErrorIs(t, err, guestfile.ErrTooLarge)
	assert.Empty(t, got, "a longer file writes nothing")
}

func TestRead_FollowsNoLinkAtTheFileOrItsDirectory(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	require.NoError(t, os.Mkdir(real, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(real, "f"), []byte("secret"), 0o644))
	require.NoError(t, os.Symlink(filepath.Join(real, "f"), filepath.Join(dir, "file-link")))
	require.NoError(t, os.Symlink(real, filepath.Join(dir, "dir-link")))

	got, err := readOf(filepath.Join(real, "f"), 100)
	require.NoError(t, err, "control: the target itself reads")
	require.Equal(t, "secret", got)

	for _, p := range []string{filepath.Join(dir, "file-link"), filepath.Join(dir, "dir-link", "f")} {
		got, err := readOf(p, 100)
		assert.ErrorIs(t, err, guestfile.ErrLink, p)
		assert.Empty(t, got, p)
	}
}

func TestRead_ASpecialFileOrAMissingOneIsNotFoundWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	require.NoError(t, syscall.Mkfifo(fifo, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file"), nil, 0o644))

	for name, p := range map[string]string{"a FIFO": fifo, "a directory": dir, "a missing file": filepath.Join(dir, "none"), "a file as a directory": filepath.Join(dir, "file", "x")} {
		_, err := readOf(p, 10)
		assert.True(t, errors.Is(err, fs.ErrNotExist), "%s: %v", name, err)
	}
}

func TestRead_StopsAtTheBoundOfAFileThatGrewAfterItsSizeWasRead(t *testing.T) {
	// A /proc file reports size 0 and holds more, as a file does that grows while it is read: only
	// the bound on the bytes read catches it (/proc/self is a link, so the pid names it).
	status := "/proc/" + strconv.Itoa(os.Getpid()) + "/status"
	got, err := readOf(status, 8)
	assert.ErrorIs(t, err, guestfile.ErrTooLarge)
	assert.Empty(t, got)

	got, err = readOf(status, 1<<20)
	require.NoError(t, err, "control: the same file within a large bound reads")
	assert.NotEmpty(t, got)
}
