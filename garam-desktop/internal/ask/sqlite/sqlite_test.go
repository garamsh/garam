package sqlite_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/ask/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/card"
)

// A deletion takes the cards the chat held when it was asked for.
func TestRepository_DeleteChatKeepsTheCardsAskedSince(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role) VALUES ('mira', 'bot', 'mira', 'x')`)
	require.NoError(t, err)
	r := sqlite.New(db)
	asked := time.UnixMilli(1000)
	for id, at := range map[string]time.Time{"before": asked, "since": asked.Add(time.Millisecond)} {
		require.NoError(t, r.Add(t.Context(), ask.Row{
			Card:   ask.Card{Card: card.Card{ID: id, Kind: card.KindSend, State: card.StateOpen, AskedAt: at}, Bot: "mira"},
			Effect: []byte("{}"),
		}, false))
	}

	require.NoError(t, r.DeleteChat(t.Context(), "mira", asked))

	left, err := r.Of(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, left, 1)
	assert.Equal(t, "since", left[0].ID)
}
