package sqlite_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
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

func TestRegistration_KeepsThatItsBotIsGoneAndWhatOfItsMemoryMoved(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := sqlite.New(db)
	reg := registeredbot.Registration{ID: "r1", Organization: "acme", Slug: "s", Name: "Scout", State: registeredbot.StateActive}
	require.NoError(t, r.Add(t.Context(), reg))
	got, err := r.Get(t.Context(), "r1")
	require.NoError(t, err)
	require.False(t, got.Gone)
	require.False(t, got.Aside)

	got.Gone, got.Aside = true, true
	require.NoError(t, r.Save(t.Context(), got))
	for _, version := range []int{1, 3} {
		require.NoError(t, r.KeepMoved(t.Context(), "r1", registeredbot.MovedPage{ID: "p", Version: version}))
	}

	got, err = r.Get(t.Context(), "r1")
	require.NoError(t, err)
	assert.True(t, got.Gone)
	assert.True(t, got.Aside)
	moved, err := r.MovedMemory(t.Context(), "r1")
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"p": 3}, moved)
	other, err := r.MovedMemory(t.Context(), "r2")
	require.NoError(t, err)
	assert.Empty(t, other)
}

func TestRegistration_KeepsTheLookItsOrganizationWasTold(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := sqlite.New(db)
	reg := registeredbot.Registration{ID: "r1", Organization: "acme", Slug: "s", Name: "Scout", State: registeredbot.StateActive}
	require.NoError(t, r.Add(t.Context(), reg))
	got, err := r.Get(t.Context(), "r1")
	require.NoError(t, err)
	require.Zero(t, got.Look)

	got.Look = participant.Drawn{Color: "amber", Face: "glasses"}
	require.NoError(t, r.Save(t.Context(), got))

	got, err = r.Get(t.Context(), "r1")
	require.NoError(t, err)
	assert.Equal(t, participant.Drawn{Color: "amber", Face: "glasses"}, got.Look)
}

// A Sync saves what it read, which may be from before the owner started
// the bot.
func TestRegistration_IsHeldUntilReleasedAndSaveDoesNotWriteIt(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := sqlite.New(db)
	require.NoError(t, r.Add(t.Context(), registeredbot.Registration{
		ID: "r1", Organization: "acme", Slug: "s", Name: "Scout", State: registeredbot.StateEnded,
	}))
	_, err = db.Exec("UPDATE registered_bots SET held = 1")
	require.NoError(t, err)
	stale, err := r.Get(t.Context(), "r1")
	require.NoError(t, err)
	require.True(t, stale.Held)

	require.NoError(t, r.Unhold(t.Context(), "r1"))
	require.NoError(t, r.Save(t.Context(), stale))

	got, err := r.Get(t.Context(), "r1")
	require.NoError(t, err)
	assert.False(t, got.Held)
}

func TestDrop_RemovesARegistrationWithAllKeptUnderItAndEveryChoice(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := sqlite.New(db)
	for _, id := range []string{"r1", "r2"} {
		require.NoError(t, r.Add(t.Context(), registeredbot.Registration{
			ID: id, Organization: "acme", Slug: id, Name: "Scout", State: registeredbot.StateActive,
		}))
		require.NoError(t, r.KeepMoved(t.Context(), id, registeredbot.MovedPage{ID: "p", Version: 1}))
	}
	// The organization's mail is a message of the hub, which is kept.
	_, err = db.ExecContext(t.Context(), "INSERT INTO participants (id, kind, name, role) VALUES ('owner', 'person', 'Owner', ''), ('b1', 'bot', 'b1', '')")
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), "INSERT INTO messages (id, sender, recipient, body, sent_at) VALUES ('m1', 'owner', 'b1', 'hi', 1)")
	require.NoError(t, err)
	require.NoError(t, r.AddMail(t.Context(), "r1", "m1", "remote-1", true))
	require.NoError(t, r.Choose(t.Context(), registeredbot.Kept{Organization: "acme", Seat: "s1", Version: 1}))

	require.NoError(t, r.Drop(t.Context(), "r1"))
	require.NoError(t, r.DropChoices(t.Context()))

	all, err := r.List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "r2", all[0].ID)
	moved, err := r.MovedMemory(t.Context(), "r1")
	require.NoError(t, err)
	assert.Empty(t, moved)
	moved, err = r.MovedMemory(t.Context(), "r2")
	require.NoError(t, err)
	assert.Len(t, moved, 1)
	_, chosen, err := r.Choice(t.Context(), "acme", "s1")
	require.NoError(t, err)
	assert.False(t, chosen)
	var messages int
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT count(*) FROM messages").Scan(&messages))
	assert.Equal(t, 1, messages, "the chat stays")
}
