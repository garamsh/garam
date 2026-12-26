package hostworkspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMounted_RefusesWhatIsMountedBelowTheFolderAlone(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	bot := filepath.Join(dir, "bot")
	require.NoError(t, os.Mkdir(bot, 0o700))
	read := mountPoints
	t.Cleanup(func() { mountPoints = read })

	mountPoints = func() ([]string, error) { return []string{"/", dir, bot, bot + "-other/disk"}, nil }
	assert.NoError(t, Mounted(bot))
	assert.NoError(t, Mounted(filepath.Join(dir, "none")))

	mountPoints = func() ([]string, error) { return []string{filepath.Join(bot, "data", "disk")}, nil }
	assert.ErrorIs(t, Mounted(bot), ErrMounted)
}
