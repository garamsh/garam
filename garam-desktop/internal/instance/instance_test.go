package instance_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/instance"
)

// folder is a short path: a socket's holds 104 bytes on macOS.
func folder(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "i")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(dir)) })
	return filepath.Join(dir, "run")
}

func TestClaim_ALaterLaunchHandsItsCommandLineToTheFirst(t *testing.T) {
	dir := folder(t)
	taken := make(chan []string, 1)
	handed, release, err := instance.Claim(dir, []string{"garam-desktop"}, time.Second, func(args []string) { taken <- args })
	require.NoError(t, err)
	require.False(t, handed)
	defer release()

	handed, second, err := instance.Claim(dir, []string{"garam-desktop", "garam://a"}, time.Second, func([]string) {})

	require.NoError(t, err)
	assert.True(t, handed)
	assert.Nil(t, second)
	// Taken before the later launch was told it may end.
	require.Len(t, taken, 1)
	assert.Equal(t, []string{"garam-desktop", "garam://a"}, <-taken)
}

func TestClaim_TheNextLaunchAfterTheFirstEndedIsTheApp(t *testing.T) {
	dir := folder(t)
	_, release, err := instance.Claim(dir, nil, time.Second, func([]string) {})
	require.NoError(t, err)
	release()
	// What an app that ended without releasing leaves behind.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "instance.sock"), nil, 0o600))

	handed, release, err := instance.Claim(dir, nil, time.Second, func([]string) {})

	require.NoError(t, err)
	assert.False(t, handed)
	release()
}

func TestClaim_AnAppThatHoldsTheLockAndDoesNotAnswerIsAnError(t *testing.T) {
	dir := folder(t)
	_, release, err := instance.Claim(dir, nil, time.Second, func([]string) { time.Sleep(time.Second) })
	require.NoError(t, err)
	defer release()

	handed, _, err := instance.Claim(dir, nil, 200*time.Millisecond, func([]string) {})

	assert.ErrorContains(t, err, "did not answer")
	assert.False(t, handed)
}
