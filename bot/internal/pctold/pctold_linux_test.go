package pctold_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/pctold"
	"github.com/garamsh/garam/bot/internal/pctold/pctoldtest"
)

// Whoever may write the file or put another in its place says what is refused.
func TestRead_RefusesAFileThatOthersMayWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "told")
	pctoldtest.Tell(t, path, `"x":1`, 20*time.Second)
	t.Setenv("PCTOLD_TEST", path)
	for _, tt := range []struct {
		file, folder uint32
		read         bool
	}{
		{0o600, 0o700, true}, {0o644, 0o755, true},
		{0o620, 0o700, false}, {0o602, 0o700, false}, {0o600, 0o720, false}, {0o600, 0o702, false}, {0o600, 0o1777, false},
	} {
		require.NoError(t, syscall.Chmod(path, tt.file))
		require.NoError(t, syscall.Chmod(filepath.Dir(path), tt.folder))
		var v struct{}
		err := pctold.Named("PCTOLD_TEST").Read(&v)
		if tt.read {
			assert.NoError(t, err, "file %o, folder %o", tt.file, tt.folder)
			continue
		}
		require.ErrorIs(t, err, pctold.Err)
		assert.ErrorContains(t, err, "others than its owner may write", "file %o, folder %o", tt.file, tt.folder)
	}
	t.Setenv("PCTOLD_TEST", filepath.Join(t.TempDir(), "none", "told"))
	assert.ErrorIs(t, pctold.Named("PCTOLD_TEST").Read(&struct{}{}), os.ErrNotExist)
}
