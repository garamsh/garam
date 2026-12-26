package store_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// An organization the owner had taken off this PC comes back with the
// account's list, and its bot is not to connect by itself.
func TestMigration_HoldsTheBotsOfOrganizationsTakenOffThisPC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	before, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	followed := slices.IndexFunc(files, func(f string) bool {
		return filepath.Base(f) == "0077_organizations_followed.sql"
	})
	require.Positive(t, followed)
	for _, file := range files[:followed] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = before.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = before.Exec(fmt.Sprintf("PRAGMA user_version = %d", followed))
	require.NoError(t, err)
	_, err = before.Exec(`
INSERT INTO organizations (id, name, joined_at) VALUES ('kept', 'Kept', 1);
UPDATE current_organization SET organization = 'kept';
INSERT INTO registered_bots (id, organization, slug, name, soul, soul_version, state, bot, created_at) VALUES
  ('left', 'gone', 'a', 'A', '', 1, 'ended', NULL, 1),
  ('stayed', 'kept', 'b', 'B', '', 1, 'ended', NULL, 1),
  ('waiting', 'gone', 'c', 'C', '', 1, 'ended', NULL, 1);
INSERT INTO participants (id, kind, name, role) VALUES ('mira', 'bot', 'Mira', 'r'), ('noa', 'bot', 'Noa', 'r');
UPDATE registered_bots SET bot = 'mira' WHERE id = 'left';
UPDATE registered_bots SET bot = 'noa' WHERE id = 'stayed';
INSERT INTO seat_choices (organization, seat, request, version, engine, model, account, workspace_kind, personal, bot_key) VALUES
  ('gone', 's1', 'q', 1, '', '', '', '', '', ''),
  ('kept', 's2', 'q', 1, '', '', '', '', '', '');`)
	require.NoError(t, err)
	require.NoError(t, before.Close())

	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	strings := func(query string) []string {
		rows, err := db.Query(query)
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		var all []string
		for rows.Next() {
			var s string
			require.NoError(t, rows.Scan(&s))
			all = append(all, s)
		}
		require.NoError(t, rows.Err())
		return all
	}
	assert.Equal(t, []string{"left"}, strings("SELECT id FROM registered_bots WHERE held = 1"))
	assert.Equal(t, []string{"kept"}, strings("SELECT organization FROM seat_choices"))
	assert.Equal(t, []string{"kept"}, strings("SELECT organization FROM organization_used"))
}
