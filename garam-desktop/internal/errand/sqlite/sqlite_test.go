package sqlite_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/garam-desktop/internal/errand/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestRepository_KeepsEachWorkspaceWithItsPassages(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := sqlite.New(db)
	first := errand.Workspace{
		Name: "errand-a", Org: "acme", Page: "p", Bot: "grn:user-kim/iam/bot/scout", BotName: "scout", Conversation: 3,
		Errand: "e1", Run: 1, Message: "m1", LastRun: time.Unix(5, 7).UTC(),
	}
	second := first
	second.Name, second.Conversation = "errand-b", 4
	require.NoError(t, r.Keep(t.Context(), second))
	require.NoError(t, r.Keep(t.Context(), first))
	first.BotName, first.Errand, first.Run, first.Message, first.LastRun = "scouter", "e2", 4, "", time.Unix(9, 0).UTC()
	first.Why, first.Stopped, first.DayLimits = errand.ReasonKeyLimit, time.Unix(10, 0).UTC(), "k1=1000"
	first.Clean = true
	require.NoError(t, r.Keep(t.Context(), first))

	all, err := r.Workspaces(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []errand.Workspace{first, second}, all)
	got, found, err := r.Workspace(t.Context(), "errand-a")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, first, got)
	_, found, err = r.Workspace(t.Context(), "scout")
	require.NoError(t, err)
	assert.False(t, found)

	add := func(name string, p errand.Passage) int64 {
		id, err := r.AddPassage(t.Context(), name, p)
		require.NoError(t, err)
		return id
	}
	one := add("errand-a", errand.Passage{Skill: "report", Text: "one"})
	two := add("errand-a", errand.Passage{Text: "two"})
	add("errand-b", errand.Passage{Text: "three"})
	require.NoError(t, r.AskPassage(t.Context(), one, "q1"))
	kept, err := r.Passages(t.Context(), "errand-a")
	require.NoError(t, err)
	require.Len(t, kept, 2)
	require.NoError(t, r.LetPassage(t.Context(), two))
	kept, err = r.Passages(t.Context(), "errand-a")
	require.NoError(t, err)
	assert.Equal(t, []errand.Passage{{ID: one, Skill: "report", Text: "one", Question: "q1"}, {ID: two, Text: "two", Let: true}}, kept)

	require.NoError(t, r.Forget(t.Context(), "errand-a"))
	kept, err = r.Passages(t.Context(), "errand-a")
	require.NoError(t, err)
	assert.Empty(t, kept, "what the bot was not let write goes with its workspace")
	kept, err = r.Passages(t.Context(), "errand-b")
	require.NoError(t, err)
	assert.Len(t, kept, 1)
}
