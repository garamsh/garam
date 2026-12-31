package disk

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestNotEmpty_AFolderWindowsWouldNotRemove(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a"), nil, 0o600))

	err := os.Remove(dir)

	require.Error(t, err)
	assert.True(t, notEmpty(err))
	assert.False(t, notEmpty(os.Remove(filepath.Join(dir, "absent"))))
}

func TestIsDiskFull_ReadsWindowsNumbers(t *testing.T) {
	assert.True(t, isDiskFull(&os.PathError{Op: "write", Err: windows.ERROR_DISK_FULL}))
	assert.False(t, isDiskFull(&os.PathError{Op: "write", Err: windows.ERROR_ACCESS_DENIED}))
}
