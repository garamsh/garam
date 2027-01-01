//go:build cgo

package linuxsetup

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Only the program in the holder's bundle is told to end. A copy of this
// test at that place stands for it.
func TestOnAMac_IsHolderKnowsTheHolderByWhereItsProgramIs(t *testing.T) {
	assert.False(t, IsHolder(os.Getpid()))
	macOS := filepath.Join(t.TempDir(), "garam-linux-holder.app", "Contents", "MacOS")
	require.NoError(t, os.MkdirAll(macOS, 0o700))
	self, err := os.Open(os.Args[0])
	require.NoError(t, err)
	defer func() { assert.NoError(t, self.Close()) }()
	path := filepath.Join(macOS, "garam-linux-holder")
	made, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o700) //nolint:gosec // a program
	require.NoError(t, err)
	_, err = io.Copy(made, self)
	require.NoError(t, err)
	require.NoError(t, made.Close())

	dir, err := os.MkdirTemp("", "h")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	held := exec.CommandContext(t.Context(), path) //nolint:gosec // this test
	held.Env = append(os.Environ(), aHolder+"="+dir)
	out, err := held.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, held.Start())
	t.Cleanup(func() {
		_ = held.Process.Kill()
		_ = held.Wait()
	})
	said, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "held\n", said)
	assert.True(t, IsHolder(held.Process.Pid))
}
