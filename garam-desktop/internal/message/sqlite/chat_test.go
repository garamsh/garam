package sqlite_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

	require.NoError(t, messagesqlite.New(db).DeleteMessages(t.Context(), []string{"m1"}))

	for _, file := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.False(t, bytes.Contains(data, []byte(word)), filepath.Base(file))
	}
}
