package sqlite_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// [safety] What was kept of a bot's chat for the devices is kept of its
// first chat: the IDs they know, what they were told and read, and the
// words that wait.
func TestOpen_KeepsWhatTheDevicesHadOfEachBotsFirstChat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("../../store/migrations/*.sql")
	require.NoError(t, err)
	before := slices.IndexFunc(files, func(file string) bool { return filepath.Base(file) == "0128_remote_chat_ids.sql" })
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO remote_devices (folder, state, account, device) VALUES ('f', 'listed', 'a', x'01');
		INSERT INTO remote_peers (folder, device) VALUES ('f', x'02');
		INSERT INTO remote_names (id, kind, bot) VALUES ('b-id', 'bot', 'mira'), ('c-id', 'chat', 'mira');
		INSERT INTO remote_chats (folder, device, bot, through, change, place) VALUES ('f', x'02', 'mira', 77, 12, 9);
		INSERT INTO remote_items (folder, device, bot, message, change, place) VALUES ('f', x'02', 'mira', 'M', 12, 9);
		INSERT INTO remote_said (message, device, name, number, word, bot, body, replies_to, state)
			VALUES ('S', x'02', 'My phone', 1, x'03', 'mira', 'hello', '', 'waiting')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	for query, want := range map[string]string{
		"SELECT group_concat(id || ' ' || kind || ' ' || bot || ' ' || chat, ', ' ORDER BY id) FROM remote_names": "b-id bot mira , c-id chat mira mira",
		"SELECT chat || ' ' || through || ' ' || change || ' ' || place FROM remote_chats":                        "mira 77 12 9",
		"SELECT chat || ' ' || message || ' ' || change || ' ' || place FROM remote_items":                        "mira M 12 9",
		"SELECT bot || ' ' || chat || ' ' || body || ' ' || state FROM remote_said":                               "mira mira hello waiting",
	} {
		var got string
		require.NoError(t, db.QueryRow(query).Scan(&got), query)
		assert.Equal(t, want, got, query)
	}
}
