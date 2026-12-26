package trash

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMoveOnAnotherFilesystem(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	// A folder that says it is on a filesystem of its own.
	other := filepath.Join(root, "other")
	deviceOf = func(path string) (uint64, error) {
		on, err := statDevice(path)
		if err == nil && (path == other || strings.HasPrefix(path, other+"/")) {
			on++
		}

		return on, err
	}
	t.Cleanup(func() { deviceOf = statDevice })
	folder := filepath.Join(other, "work", "bot-helper")
	require.NoError(t, os.MkdirAll(folder, 0o700))

	require.NoError(t, Move(folder, time.Now()))

	bin := filepath.Join(other, ".Trash-"+strconv.Itoa(os.Getuid()))
	assert.DirExists(t, filepath.Join(bin, "files/bot-helper"))
	info, err := os.ReadFile(filepath.Join(bin, "info/bot-helper.trashinfo"))
	require.NoError(t, err)
	assert.Contains(t, string(info), "\nPath=work/bot-helper\n")
}
