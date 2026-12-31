//go:build !windows

package tokenbroker_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/tokenbroker"
)

func TestServe_RefusesAFolderOthersCanReach(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o755))
	b := tokenbroker.New(tokenbroker.Config{Workspaces: workspaces{}, Garam: newGaram()})

	err := b.Serve(t.Context(), filepath.Join(dir, "token-broker"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not the owner's alone")
}
