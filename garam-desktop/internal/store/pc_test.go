package store_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestPC_IsDrawnOnceAndKeptAndIsAnothersOnAnotherPC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	first, err := store.PC(t.Context(), db)
	require.NoError(t, err)
	assert.Regexp(t, `^[A-Za-z0-9_-]{16,64}$`, first, "the form garam takes")
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	again, err := store.PC(t.Context(), db)
	require.NoError(t, err)
	assert.Equal(t, first, again, "a restart keeps it")

	other, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = other.Close() })
	elsewhere, err := store.PC(t.Context(), other)
	require.NoError(t, err)
	assert.NotEqual(t, first, elsewhere)
}
