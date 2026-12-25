package sqlite_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestChoice_ComesBackAsItWasKept(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := sqlite.New(db)
	kept := registeredbot.Kept{
		Choice:       registeredbot.Choice{Engine: "claude-code", Model: "sonnet", Account: "work", Personal: "mine"},
		Organization: "acme", Seat: "s1", Request: "q1", Version: 2, Key: "ABCDEFGH",
	}

	require.NoError(t, r.Choose(t.Context(), kept))
	got, ok, err := r.Choice(t.Context(), "acme", "s1")

	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, kept, got)
}
