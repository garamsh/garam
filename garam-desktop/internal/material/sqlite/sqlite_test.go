package sqlite_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/material"
	"github.com/garamsh/garam/garam-desktop/internal/material/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestRepository_KeepsEachItemOnceAndAnswersTheOrganizationsSorted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop", "hub.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := sqlite.New(db)
	at := time.Unix(5, 0)
	for _, rec := range []material.Record{
		{Bot: "ada", Kind: material.KindMail, Item: "m1", Organization: "b", At: at},
		{Bot: "ada", Kind: material.KindMail, Item: "m1", Organization: "b", At: at},
		{Bot: "ada", Kind: material.KindDocument, Item: "d1", Organization: "a", At: at},
		{Bot: "bo", Kind: material.KindChat, Item: "c1", Organization: "c", At: at},
	} {
		require.NoError(t, r.Add(t.Context(), rec))
	}
	got, err := r.Organizations(t.Context(), "ada")
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, got)
	none, err := r.Organizations(t.Context(), "cy")
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestRepository_TaggedAnswersEachItemOfAKindOncePerOrganization(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop", "hub.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := sqlite.New(db)
	at := time.Unix(5, 0)
	for _, rec := range []material.Record{
		{Bot: "ada", Kind: material.KindDocument, Item: "d2", Organization: "b", At: at},
		{Bot: "bo", Kind: material.KindDocument, Item: "d2", Organization: "b", At: at},
		{Bot: "bo", Kind: material.KindDocument, Item: "d2", Organization: "a", At: at},
		{Bot: "ada", Kind: material.KindDocument, Item: "d1", Organization: "a", At: at},
		{Bot: "ada", Kind: material.KindMail, Item: "m1", Organization: "a", At: at},
	} {
		require.NoError(t, r.Add(t.Context(), rec))
	}
	got, err := r.Tagged(t.Context(), material.KindDocument)
	require.NoError(t, err)
	assert.Equal(t, []material.Tag{
		{Item: "d1", Organization: "a"},
		{Item: "d2", Organization: "a"},
		{Item: "d2", Organization: "b"},
	}, got, "two bots handling one document under one organization tag it once")
	none, err := r.Tagged(t.Context(), material.KindChat)
	require.NoError(t, err)
	assert.Empty(t, none)
}
