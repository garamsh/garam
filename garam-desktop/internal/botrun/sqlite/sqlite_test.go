package sqlite_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/botrun/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestRepository_KeepsOneRunOfATurnOverARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	open := func() (*sqlite.Repository, func()) {
		db, err := store.Open(t.Context(), path)
		require.NoError(t, err)
		return sqlite.New(db), func() { _ = db.Close() }
	}
	r, closeDB := open()
	first := botrun.Run{
		Turn: "t2", Bot: "mira", Organization: "acme", Slug: "keeper", Request: "q1", ByPerson: true,
	}
	second := first
	second.Turn, second.Request, second.ByPerson = "t1", "q2", false
	second.Rows = []string{"row-1", "row-2"}
	require.NoError(t, r.Keep(t.Context(), first))
	require.NoError(t, r.Keep(t.Context(), second))
	first.Request, first.After, first.ID, first.Outside, first.Stopping = "q3", "r0", "r1", true, true
	first.Renewed = time.UnixMilli(1_767_225_600_123).UTC()
	require.NoError(t, r.Keep(t.Context(), first))
	closeDB()

	r, closeDB = open()
	t.Cleanup(closeDB)
	all, err := r.Open(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []botrun.Run{first, second}, all, "the one begun first comes first")
	got, found, err := r.Of(t.Context(), "mira", "t2")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, first, got)
	_, found, err = r.Of(t.Context(), "noor", "t2")
	require.NoError(t, err)
	assert.False(t, found, "another bot's turn")

	require.NoError(t, r.Drop(t.Context(), "t2"))
	all, err = r.Open(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []botrun.Run{second}, all)
}
