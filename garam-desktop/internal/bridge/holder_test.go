//go:build unix

package bridge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFolder_SaysWhichProcessHoldsIt(t *testing.T) {
	dir, err := os.MkdirTemp("", "b")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	f := Folder(dir)
	_, there := f.Holder()
	assert.False(t, there)
	release, err := f.Alone(t.Context())
	require.NoError(t, err)
	pid, there := f.Holder()
	assert.True(t, there)
	assert.Equal(t, os.Getpid(), pid)
	// What the file says of a holder that is gone is of no process.
	require.NoError(t, release())
	assert.FileExists(t, filepath.Join(dir, holderName))
	pid, there = f.Holder()
	assert.False(t, there)
	assert.Zero(t, pid)
}
