package sqlite_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/organization/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestUsageTold_KeepsTheLastStopToldForEachOrganization(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	told := sqlite.NewUsageTold(db)

	_, known, err := told.Told(t.Context(), "acme")
	require.NoError(t, err)
	assert.False(t, known)

	at := time.Date(2026, 12, 20, 9, 0, 0, 123, time.UTC)
	require.NoError(t, told.SetTold(t.Context(), "acme", at))
	require.NoError(t, told.SetTold(t.Context(), "beta", at.Add(time.Hour)))
	require.NoError(t, told.SetTold(t.Context(), "acme", at.Add(time.Minute)))

	got, known, err := told.Told(t.Context(), "acme")
	require.NoError(t, err)
	assert.True(t, known)
	assert.Equal(t, at.Add(time.Minute), got)
}
