package file_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/identity/file"
	"github.com/garamsh/garam/lib/errorx"
)

func TestLoad_RefusesAFileOtherAccountsRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "identity.json")
	require.NoError(t, os.WriteFile(path, []byte(`{}`), 0o600))
	require.NoError(t, os.Chmod(path, 0o640))
	store, err := file.Open(dir)
	require.NoError(t, err)

	_, err = store.Load(context.Background())

	assert.True(t, errorx.IsKind(err, errorx.KindFailedPrecondition), err)
}

func TestOpen_HoldsTheDirectoryAlone(t *testing.T) {
	dir := t.TempDir()
	first, err := file.Open(dir)
	require.NoError(t, err)

	_, err = file.Open(dir)
	require.Error(t, err)

	require.NoError(t, first.Close())
	second, err := file.Open(dir)
	require.NoError(t, err)
	assert.NoError(t, second.Close())
}
