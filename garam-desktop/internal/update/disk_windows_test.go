package update

import (
	"io"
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

func TestOnWindows_ASystemIsBroughtAndReadFromAFileThatIsHeld(t *testing.T) {
	// Of the oldest that may start, as a list of the tests names it.
	const snapshot = december
	w := newLinuxes(t)
	w.s.windows = true
	w.publish(w.windowsList(1, snapshot, "the file system"), w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	require.NoError(t, w.s.Bring(t.Context()))

	got, err := w.s.Rootfs()
	require.NoError(t, err)
	at := filepath.Join(w.s.folder, snapshot+"-"+w.release, "system.tar.zst")
	assert.Error(t, os.WriteFile(at, []byte("other"), 0o600))
	assert.Error(t, os.Remove(at))
	content, err := io.ReadAll(got)
	require.NoError(t, err)
	assert.Equal(t, "the file system", string(content))
	require.NoError(t, got.Close())
	require.NoError(t, os.Remove(at))
}
