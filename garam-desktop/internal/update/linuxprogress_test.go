//go:build linux || darwin

package update

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/versions"
)

func TestSystem_SaysHowMuchOfItIsHere(t *testing.T) {
	w := newLinuxes(t)
	_, _, err := w.s.Progress()
	require.Error(t, err)
	w.publish(w.list(1, december), w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	got, total, err := w.s.Progress()
	require.NoError(t, err)
	assert.Zero(t, got)
	assert.Positive(t, total)

	// A try that was ended left a part of one file, and more than another
	// has.
	making := filepath.Join(w.s.folder, versions.Coming+december+"-"+w.release)
	require.NoError(t, os.MkdirAll(making, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(making, "system.img"), []byte("sys"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(making, "vmlinuz"), make([]byte, 1000), 0o600))
	got, _, err = w.s.Progress()
	require.NoError(t, err)
	assert.EqualValues(t, 3+len("vmlinuz of "+december+"\n"), got)

	require.NoError(t, w.s.Bring(t.Context()))
	got, after, err := w.s.Progress()
	require.NoError(t, err)
	assert.Equal(t, total, got)
	assert.Equal(t, total, after)
}
