package holder

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMakeLogins_IsLeftOutOfBackups(t *testing.T) {
	// macOS leaves its folder of temporary files out whole.
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	dir, err := os.MkdirTemp(home, ".garam-test-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	work, logins := filepath.Join(dir, "work.img"), filepath.Join(dir, "logins.img")
	require.NoError(t, MakeWork(work, 1<<30))
	require.NoError(t, MakeLogins(logins))
	for path, want := range map[string]string{work: "[Included]", logins: "[Excluded]"} {
		out, err := exec.CommandContext(t.Context(), "/usr/bin/tmutil", "isexcluded", path).CombinedOutput() //nolint:gosec // the test's own
		require.NoError(t, err, string(out))
		assert.Contains(t, string(out), want)
	}
}
