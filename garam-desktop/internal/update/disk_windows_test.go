package update

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnWindows_TheFolderOfSystemsIsLockedAndMeasured(t *testing.T) {
	dir := t.TempDir()
	at := filepath.Join(dir, "lock")
	unlock, err := lock(at)
	require.NoError(t, err)
	_, err = lock(at)
	require.Error(t, err)
	assert.True(t, held(err), "%v", err)
	_, err = shared(at)
	assert.True(t, held(err), "%v", err)
	unlock()

	first, err := shared(at)
	require.NoError(t, err)
	second, err := shared(at)
	require.NoError(t, err)
	_, err = lock(at)
	assert.True(t, held(err), "%v", err)
	first()
	second()

	room, err := free(dir)
	require.NoError(t, err)
	assert.Positive(t, room)
	require.NoError(t, syncDir(dir))
}

func TestOnWindows_AFileBeingReadIsNotWrittenOrRemoved(t *testing.T) {
	at := filepath.Join(t.TempDir(), "system.tar.zst")
	require.NoError(t, os.WriteFile(at, []byte("checked"), 0o600))
	f, err := openUnchanging(at)
	require.NoError(t, err)
	assert.Error(t, os.WriteFile(at, []byte("other"), 0o600))
	assert.Error(t, os.Remove(at))
	require.NoError(t, f.Close())
	require.NoError(t, os.Remove(at))
}
