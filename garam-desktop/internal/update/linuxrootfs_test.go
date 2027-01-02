//go:build linux || darwin

package update

import (
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRootfs_IsTheTarOfTheListThatWasBrought(t *testing.T) {
	w := newLinuxes(t)
	w.s.windows = true
	_, err := w.s.Rootfs()
	require.ErrorIs(t, err, ErrNoSystem)
	w.publish(w.windowsList(1, december, "the file system"), w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	_, err = w.s.Rootfs()
	require.ErrorIs(t, err, ErrNoSystem, "listed and not brought")
	require.NoError(t, w.s.Bring(t.Context()))

	got, err := w.s.Rootfs()
	require.NoError(t, err)
	content, err := io.ReadAll(got)
	require.NoError(t, err)
	require.NoError(t, got.Close())
	assert.Equal(t, "the file system", string(content))
	assert.Equal(t, december, got.Snapshot)

	at := w.at(december, "system.tar.zst")
	packed, err := os.ReadFile(at)
	require.NoError(t, err)
	packed[len(packed)-1] ^= 1
	require.NoError(t, os.WriteFile(at, packed, 0o600))
	_, err = w.s.Rootfs()
	require.ErrorIs(t, err, ErrChanged)
}

func TestRootfs_IsNoneThatIsTooOld(t *testing.T) {
	w := newLinuxes(t)
	w.s.windows = true
	w.publish(w.windowsList(1, december, "the file system"), w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	require.NoError(t, w.s.Bring(t.Context()))
	raised := w.windowsList(2, december, "the file system")
	raised["oldest"] = january
	w.publish(raised, w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	_, err = w.s.Rootfs()
	require.ErrorIs(t, err, ErrTooOld)
}

func TestRootfs_IsNoneForAnAppThatIsTooOld(t *testing.T) {
	w := newLinuxes(t)
	w.s.windows = true
	w.publish(w.windowsList(1, december, "the file system"), w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	require.NoError(t, w.s.Bring(t.Context()))
	w.s.app = "0.1.5"
	_, err = w.s.Rootfs()
	require.ErrorIs(t, err, ErrAppTooOld)
}

func TestRootfs_UnpacksToNoMoreThanItMay(t *testing.T) {
	w := newLinuxes(t)
	w.s.windows = true
	w.s.unpacked = 10
	w.publish(w.windowsList(1, december, "the file system"), w.key)
	_, err := w.s.Look(t.Context())
	require.NoError(t, err)
	require.NoError(t, w.s.Bring(t.Context()))
	got, err := w.s.Rootfs()
	require.NoError(t, err)
	_, err = io.ReadAll(got)
	require.ErrorIs(t, err, ErrChanged)
	require.NoError(t, got.Close())
}

func TestBring_TakesTheNextWindowsSystemAndKeepsOneBefore(t *testing.T) {
	w := newLinuxes(t)
	w.s.windows = true
	for i, snapshot := range []string{december, january, "20270210T000000Z"} {
		w.publish(w.windowsList(int64(i+1), snapshot, snapshot), w.key)
		_, err := w.s.Look(t.Context())
		require.NoError(t, err)
		require.NoError(t, w.s.Bring(t.Context()))
	}
	assert.NoDirExists(t, w.dir(w.release, december))
	assert.DirExists(t, w.dir(w.release, january))
}

func TestBounded_FailsPastItsMost(t *testing.T) {
	_, err := io.ReadAll(&bounded{r: io.LimitReader(zeros{}, 11), left: 10})
	require.ErrorIs(t, err, ErrChanged)
	got, err := io.ReadAll(&bounded{r: io.LimitReader(zeros{}, 10), left: 10})
	require.NoError(t, err)
	assert.Len(t, got, 10)
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }
