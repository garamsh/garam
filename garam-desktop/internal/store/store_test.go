package store_test

import (
	"database/sql"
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

func TestOpen_BringsADatabaseAtVersion10UpToProducts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	for _, file := range files[:10] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec("PRAGMA user_version = 10")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO participants VALUES ('owner', 'person', 'Ada', '', '')")
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var version, owners int
	require.NoError(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	assert.Equal(t, len(files), version)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM participants").Scan(&owners))
	assert.Equal(t, 1, owners)
	for _, table := range []string{"products", "processes", "process_next", "items", "moves"} {
		var rows int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&rows), table)
		assert.Zero(t, rows, table)
	}
}
