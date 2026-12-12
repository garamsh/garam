package main

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRun_BoundedReadReturnsAFileWithinItsLimit(t *testing.T) {
	path := filepath.Join(realDir(t), "MEMORY.md")
	require.NoError(t, os.WriteFile(path, []byte("ten bytes!"), 0o600))

	for _, limit := range []string{"10", "1048576"} {
		var out, errOut bytes.Buffer
		require.Equal(t, 0, run([]string{"read", path, limit}, nil, &out, &errOut), errOut.String())
		assert.Equal(t, "ten bytes!", out.String(), "limit %s", limit)
	}
}

func TestRun_BoundedReadPastItsLimitExitsTooLargeAndWritesNothing(t *testing.T) {
	path := filepath.Join(realDir(t), "MEMORY.md")
	require.NoError(t, os.WriteFile(path, []byte("ten bytes!"), 0o600))

	var out, errOut bytes.Buffer
	assert.Equal(t, exitTooLarge, run([]string{"read", path, "9"}, nil, &out, &errOut))
	assert.Empty(t, out.String())
}

func TestRun_BoundedReadFollowsNoLinkAtTheFileOrItsDirectory(t *testing.T) {
	dir := realDir(t)
	elsewhere := filepath.Join(dir, "elsewhere")
	require.NoError(t, os.Mkdir(elsewhere, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(elsewhere, "secret"), []byte("not the Bot's"), 0o600))
	require.NoError(t, os.Symlink(filepath.Join(elsewhere, "secret"), filepath.Join(dir, "MEMORY.md")))
	require.NoError(t, os.Symlink(elsewhere, filepath.Join(dir, "memory")))

	for _, path := range []string{filepath.Join(dir, "MEMORY.md"), filepath.Join(dir, "memory", "secret")} {
		var out, errOut bytes.Buffer
		assert.Equal(t, exitLink, run([]string{"read", path, "100"}, nil, &out, &errOut), path)
		assert.Empty(t, out.String(), path)
	}
	// Control: the unbounded read keeps its behaviour, and the target itself is read bounded.
	var out, errOut bytes.Buffer
	assert.Equal(t, 0, run([]string{"read", filepath.Join(elsewhere, "secret"), "100"}, nil, &out, &errOut), errOut.String())
}

func TestRun_BoundedReadOfNoRegularFileExitsFileNotFound(t *testing.T) {
	dir := realDir(t)
	fifo := filepath.Join(dir, "fifo")
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plain"), []byte("x"), 0o600))

	for _, path := range []string{filepath.Join(dir, "absent"), dir, fifo, filepath.Join(dir, "plain", "below")} {
		var out, errOut bytes.Buffer
		assert.Equal(t, exitFileNotFound, run([]string{"read", path, "100"}, nil, &out, &errOut), path)
	}
}

func TestRun_BoundedReadRefusesALimitBelowOne(t *testing.T) {
	path := filepath.Join(realDir(t), "f")
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
	for _, limit := range []string{"0", "-1", "many"} {
		var out, errOut bytes.Buffer
		assert.Equal(t, exitFailure, run([]string{"read", path, limit}, nil, &out, &errOut), limit)
	}
}
