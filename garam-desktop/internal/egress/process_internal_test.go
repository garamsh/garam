package egress

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindBeside_TakesThePackagesProgramBeforeOneBesideTheApp(t *testing.T) {
	root := t.TempDir()
	self := filepath.Join(root, "usr", "bin", "garam-desktop")
	installed := filepath.Join(root, "usr", "lib", "garam", Binary)
	beside := filepath.Join(root, "usr", "bin", Binary)
	_, ok := findBeside(self)
	assert.False(t, ok, "no program is there")

	require.NoError(t, os.MkdirAll(filepath.Dir(beside), 0o755))
	require.NoError(t, os.WriteFile(beside, nil, 0o755))
	found, ok := findBeside(self)
	require.True(t, ok)
	assert.Equal(t, beside, found)

	require.NoError(t, os.MkdirAll(filepath.Dir(installed), 0o755))
	require.NoError(t, os.WriteFile(installed, nil, 0o755))
	found, ok = findBeside(self)
	require.True(t, ok)
	assert.Equal(t, installed, found)
}
