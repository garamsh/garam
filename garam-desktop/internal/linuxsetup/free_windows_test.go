package linuxsetup

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnWindows_TheFreeRoomIsRead(t *testing.T) {
	free, err := FreeAt(t.TempDir())
	require.NoError(t, err)
	assert.Positive(t, free)
	_, err = FreeAt(filepath.Join(t.TempDir(), "none"))
	assert.Error(t, err)
}
