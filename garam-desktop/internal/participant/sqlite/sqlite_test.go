package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// TestLock_IsHeldUntilReleased: a second Lock waits while the first is
// held, gives up with its context's error when that is done first, and
// is granted once the first is released.
func TestLock_IsHeldUntilReleased(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repository := sqlite.New(db)

	unlock, err := repository.Lock(t.Context())
	require.NoError(t, err)

	waited, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	_, err = repository.Lock(waited)
	assert.ErrorIs(t, err, context.DeadlineExceeded)

	require.NoError(t, unlock())
	again, err := repository.Lock(t.Context())
	require.NoError(t, err)
	require.NoError(t, again())
}
