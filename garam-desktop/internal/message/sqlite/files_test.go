package sqlite_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestRepository_KeepsFilesWithTheMessageAndReadsThemBack(t *testing.T) {
	ctx := t.Context()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(ctx, "INSERT INTO participants (id, kind, name, role, soul) VALUES ('owner', 'person', 'owner', '', ''), ('mira', 'bot', 'mira', '', '')")
	require.NoError(t, err)
	repo := sqlite.New(db)

	m := message.Message{
		ID: "m1", Kind: message.KindChat, Sender: "owner", Recipient: "mira", Body: "look",
		SentAt: time.UnixMilli(1000), State: message.StateSent, Thread: message.DefaultThread,
		Uploads: []message.Upload{
			{Name: "a.bin", Type: "application/x", Data: []byte{0, 1, 2}},
			{Name: "b.txt", Type: "text/plain", Data: []byte("hi")},
		},
	}
	require.NoError(t, repo.Add(ctx, m, ""))

	got, err := repo.File(ctx, "m1", 1)
	require.NoError(t, err)
	assert.Equal(t, message.Upload{Name: "b.txt", Type: "text/plain", Data: []byte("hi")}, got)
	_, err = repo.File(ctx, "m1", 2)
	assert.ErrorIs(t, err, message.ErrNoFile)
	_, err = repo.File(ctx, "nobody", 0)
	assert.ErrorIs(t, err, message.ErrNoFile)

	chat, err := repo.Conversation(ctx, "owner", "mira", message.DefaultThread)
	require.NoError(t, err)
	require.Len(t, chat, 1)
	assert.Equal(t, []message.FileInfo{
		{Name: "a.bin", Type: "application/x", Size: 3},
		{Name: "b.txt", Type: "text/plain", Size: 2},
	}, chat[0].Files)
}
