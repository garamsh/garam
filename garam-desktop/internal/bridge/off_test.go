//go:build unix

package bridge_test

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

func TestOff_IsKnownOnceTheHolderSaysSo(t *testing.T) {
	f := bridge.Folder(folder(t))
	assert.False(t, f.Off(), "no Linux ran here yet, or the folder was emptied under one")
	assert.NoFileExists(t, filepath.Join(string(f), "linux.lock"), "a look makes none")

	release, err := f.Runs(t.Context())
	require.NoError(t, err)
	assert.False(t, f.Off())
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err = f.Runs(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded, "another holder")

	require.NoError(t, release())
	assert.True(t, f.Off())
	assert.True(t, f.Off(), "a look leaves it as it is")
	release, err = f.Runs(t.Context())
	require.NoError(t, err)
	assert.False(t, f.Off())

	require.NoError(t, os.Remove(filepath.Join(string(f), "linux.lock")))
	assert.False(t, f.Off(), "the Linux runs on")
	require.NoError(t, release())

	require.NoError(t, os.WriteFile(filepath.Join(string(f), "linux.lock"), nil, 0o600))
	require.True(t, f.Off(), "control")
	require.NoError(t, os.Chmod(string(f), 0o755)) //nolint:gosec // what is refused
	assert.False(t, f.Off(), "anyone may have put it there")
	_, err = f.Runs(t.Context())
	assert.Error(t, err)
}

// A holder that is killed says nothing any more.
func TestOff_IsKnownOfAHolderThatWasKilled(t *testing.T) {
	if dir := os.Getenv("GARAM_TEST_HOLDER"); dir != "" {
		_, err := bridge.Folder(dir).Runs(t.Context())
		require.NoError(t, err)
		_, _ = os.Stdout.WriteString("runs\n")
		select {}
	}
	f := bridge.Folder(folder(t))
	holder := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$") //nolint:gosec,noctx // this test
	holder.Env = append(os.Environ(), "GARAM_TEST_HOLDER="+string(f))
	out, err := holder.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, holder.Start())
	t.Cleanup(func() { _ = holder.Process.Kill() })
	line, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err, line)
	require.False(t, f.Off())
	require.NoError(t, holder.Process.Kill())
	_ = holder.Wait()
	assert.True(t, f.Off())
}
