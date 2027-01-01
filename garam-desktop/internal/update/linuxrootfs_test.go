//go:build linux || darwin

package update

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path"
	"runtime"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// windowsList is a list of the system of snapshot for a Windows PC, whose
// tar unpacks to content.
func (w *linuxes) windowsList(number int64, snapshot, content string) map[string]any {
	w.t.Helper()
	z, err := zstd.NewWriter(nil)
	require.NoError(w.t, err)
	packed := z.EncodeAll([]byte(content), nil)
	at := path.Join(snapshot+"-"+w.release, runtime.GOARCH, "windows", "system.tar.zst")
	w.files["/"+at] = packed
	sum := sha256.Sum256(packed)
	l := w.list(number, snapshot)
	l["architectures"] = map[string]any{runtime.GOARCH: map[string]any{"files": []map[string]any{
		{"system": "windows", "name": "system.tar.zst", "path": at, "size": len(packed), "sha256": hex.EncodeToString(sum[:])},
	}}}
	return l
}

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
	newer := w.windowsList(2, january, "the next")
	newer["oldest"] = january
	w.publish(newer, w.key)
	_, err = w.s.Look(t.Context())
	require.NoError(t, err)
	_, err = w.s.Rootfs()
	require.Error(t, err)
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
