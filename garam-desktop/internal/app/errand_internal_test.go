package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	errandsqlite "github.com/garamsh/garam/garam-desktop/internal/errand/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/outside"
	outsidesqlite "github.com/garamsh/garam/garam-desktop/internal/outside/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestErrandBots_GivesABotsKeyToTheConfinedBotOfARequest(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	requests := outsidesqlite.New(db)
	require.NoError(t, requests.Add(t.Context(), outside.Record{Message: "M", Name: "errand-1", Bot: "mira", GivenAt: time.Time{}}))

	got, err := errandBots(errandsqlite.New(db), requests)(t.Context())

	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"mira": {"errand-1"}}, got)
}
