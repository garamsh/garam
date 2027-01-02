package sqlite_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestRepository_DeletedWordsStayInNeitherTheDatabaseNorItsLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	const word = "a-word-nobody-else-writes"
	for _, id := range []string{"owner", "mira"} {
		_, err = db.Exec(`INSERT OR IGNORE INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, 'x')`, id, id)
		require.NoError(t, err)
	}
	_, err = db.Exec(`INSERT INTO messages (id, sender, recipient, body, sent_at) VALUES ('m1', 'owner', 'mira', ?, 1)`, word)
	require.NoError(t, err)

	// A further chat's name is drawn from its words.
	const named = "a-name-nobody-else-writes"
	_, err = db.Exec(`INSERT INTO chats (id, bot, first, name, named_by, created_at) VALUES ('second', 'mira', 0, ?, 'message', 1)`, named)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE messages SET chat = 'second' WHERE id = 'm1'`)
	require.NoError(t, err)

	require.NoError(t, deleteSaid(t.Context(), messagesqlite.New(db), "second", "m1"))

	for _, file := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.False(t, bytes.Contains(data, []byte(word)), filepath.Base(file))
		assert.False(t, bytes.Contains(data, []byte(named)), filepath.Base(file))
	}
}

func TestRepository_DeletesWhileAnotherReadsAndEmptiesTheLogLater(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	reader, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	defer func() { require.NoError(t, reader.Close()) }()
	const word = "a-word-nobody-else-writes"
	for _, id := range []string{"owner", "mira"} {
		_, err = db.Exec(`INSERT OR IGNORE INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, 'x')`, id, id)
		require.NoError(t, err)
	}
	_, err = db.Exec(`INSERT INTO messages (id, sender, recipient, body, sent_at) VALUES ('m1', 'owner', 'mira', ?, 1)`, word)
	require.NoError(t, err)
	reading, err := reader.Query(`SELECT id FROM participants`)
	require.NoError(t, err)
	require.True(t, reading.Next())
	repository := messagesqlite.New(db)

	require.NoError(t, deleteSaid(t.Context(), repository, "nobody", "m1"))
	require.NoError(t, reading.Close())
	_, err = repository.Heads(t.Context())

	require.NoError(t, err)
	for _, file := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.False(t, bytes.Contains(data, []byte(word)), filepath.Base(file))
	}
}

// deleteSaid deletes the messages ids as a deletion of the chat does.
func deleteSaid(ctx context.Context, r *messagesqlite.Repository, chat string, ids ...string) error {
	cut, err := r.BeginDeletion(ctx, chat, time.Now())
	if err != nil {
		return err
	}
	return r.DeleteCut(ctx, cut, ids)
}

// A deletion takes what was there when it was asked for: by its place, for
// what the clock calls older, and by the clock, for what took the place of
// a deleted message.
func TestRepository_CutMessagesHoldsBothBoundsOfTheDeletion(t *testing.T) {
	db, r := openHub(t)
	ctx := t.Context()
	require.NoError(t, r.Add(ctx, chat("m1", "owner", "mira"), ""))
	_, err := db.ExecContext(ctx, "UPDATE messages SET sent_at = 1000")
	require.NoError(t, err)
	before, err := r.BeginDeletion(ctx, "mira", time.UnixMilli(999))
	require.NoError(t, err)
	after, err := r.BeginDeletion(ctx, "noa", time.UnixMilli(5000))
	require.NoError(t, err)
	after.Chat = "mira"
	require.NoError(t, r.Add(ctx, chat("m2", "owner", "mira"), ""))
	_, err = db.ExecContext(ctx, "UPDATE messages SET sent_at = 1000")
	require.NoError(t, err)

	early, err := r.CutMessages(ctx, before)
	require.NoError(t, err)
	late, err := r.CutMessages(ctx, after)
	require.NoError(t, err)

	assert.Empty(t, early, "sent after the asking")
	assert.Equal(t, []message.ChatMessage{{ID: "m1"}}, late, "added after the asking")
}

// The name drawn from the deleted words goes also where the chat stays.
func TestRepository_DeleteCutRemovesTheNameTheOwnerDidNotGive(t *testing.T) {
	for namedBy, kept := range map[string]string{"message": "", "bot": "", "owner": "Plans"} {
		db, r := openHub(t)
		ctx := t.Context()
		require.NoError(t, r.Add(ctx, chat("m1", "owner", "mira"), ""))
		require.NoError(t, r.Add(ctx, chat("m2", "owner", "mira"), ""))
		_, err := db.ExecContext(ctx, "UPDATE chats SET name = 'Plans', named_by = ?", namedBy)
		require.NoError(t, err)

		require.NoError(t, deleteSaid(ctx, r, "mira", "m1"))

		left, err := r.Chat(ctx, "mira")
		require.NoError(t, err)
		assert.Equal(t, kept, left.Name, namedBy)
	}
}
