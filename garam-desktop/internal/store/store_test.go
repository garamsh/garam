package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestPath(t *testing.T) {
	home := func() (string, error) { return "/home/ada", nil }
	tests := []struct{ name, data, want string }{
		{"set", "/data", "/data/garam/desktop/hub.db"},
		{"unset", "", "/home/ada/.local/share/garam/desktop/hub.db"},
		{"relative", "data", "/home/ada/.local/share/garam/desktop/hub.db"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.Path(func(string) string { return tt.data }, home)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestOpen_ClosesTheDatabaseToOthersAndMigratesOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop", "hub.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))

	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO participants VALUES ('owner', 'person', 'Ada', '', '')")
	require.NoError(t, err)
	for p, mode := range map[string]os.FileMode{filepath.Dir(path): 0o700, path: 0o600, path + "-wal": 0o600} {
		info, err := os.Stat(p)
		require.NoError(t, err)
		assert.Equal(t, mode, info.Mode().Perm(), p)
	}
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	var rows int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM participants").Scan(&rows))
	assert.Equal(t, 1, rows)

	_, err = db.Exec("PRAGMA user_version = 99")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	_, err = store.Open(t.Context(), path)
	assert.ErrorIs(t, err, store.ErrNewerSchema)
}
