package store_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestPath(t *testing.T) {
	home := func() (string, error) { return "/home/ada", nil }
	tests := []struct{ name, data, want string }{
		{"set", "/data", "/data/garam/desktop/hub.db"},
		{"unset", "", "/home/ada/.local/share/garam/desktop/hub.db"},
		{"relative", "data", "/home/ada/.local/share/garam/desktop/hub.db"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.Path(func(string) string { return tt.data }, home)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestOpen_ClosesTheDatabaseToOthersAndMigratesOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop", "hub.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))

	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO participants (id, kind, name, role) VALUES ('owner', 'person', 'Ada', '')")
	require.NoError(t, err)
	for p, mode := range map[string]os.FileMode{filepath.Dir(path): 0o700, path: 0o600, path + "-wal": 0o600} {
		info, err := os.Stat(p)
		require.NoError(t, err)
		assert.Equal(t, mode, info.Mode().Perm(), p)
	}
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	var rows int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM participants").Scan(&rows))
	assert.Equal(t, 1, rows)

	_, err = db.Exec("PRAGMA user_version = 99")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	_, err = store.Open(t.Context(), path)
	assert.ErrorIs(t, err, store.ErrNewerSchema)
}

func TestOpen_BringsADatabaseAtVersion10UpToProducts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	for _, file := range files[:10] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec("PRAGMA user_version = 10")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO participants VALUES ('owner', 'person', 'Ada', '', '')")
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var version, owners int
	require.NoError(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	assert.Equal(t, len(files), version)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM participants").Scan(&owners))
	assert.Equal(t, 1, owners)
	for _, table := range []string{"products", "processes", "process_next", "items", "moves"} {
		var rows int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&rows), table)
		assert.Zero(t, rows, table)
	}
}

func TestOpen_RecordsAsToldTheChatsKeptBeforeVersion13(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	for _, file := range files[:12] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec("PRAGMA user_version = 12")
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants VALUES
		('owner', 'person', 'Ada', '', ''), ('mira', 'bot', 'mira', 'Writer', '')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO messages (id, sender, recipient, body, sent_at, result, item) VALUES
		('chat', 'mira', 'owner', 'a word', 1, 0, ''),
		('reply', 'mira', 'owner', 'done', 2, 1, ''),
		('handoff', 'mira', 'owner', 'yours now', 3, 0, 'draft')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	told := map[string]bool{}
	rows, err := db.Query("SELECT id, notified FROM messages")
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	for rows.Next() {
		var id string
		var notified bool
		require.NoError(t, rows.Scan(&id, &notified))
		told[id] = notified
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, map[string]bool{"chat": true, "reply": false, "handoff": false}, told,
		"a chat kept before is in the conversation already; a reply or a hand-off still waits to be told")
}

func TestOpen_RunsTheBotsKeptBeforeEnginesOnClaudeCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0016_bot_engines.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role, soul) VALUES
		('owner', 'person', 'Ada', '', ''), ('mira', 'bot', 'mira', 'Writer', '')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	engines := map[string]string{}
	rows, err := db.Query("SELECT id, harness FROM participants")
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	for rows.Next() {
		var id, harness string
		require.NoError(t, rows.Scan(&id, &harness))
		engines[id] = harness
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, map[string]string{"owner": "", "mira": "claude-code"}, engines,
		"a bot kept before ran on the one engine there was, and the owner runs on none")
}

func TestOpen_KeepsTheGrantsAndRequestsKeptBeforeSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0017_secrets.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role, soul) VALUES
		('owner', 'person', 'Ada', '', ''), ('mira', 'bot', 'mira', 'Writer', '')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO grants VALUES ('mira', 'wake', 'owner'), ('mira', 'tool.call', 'github')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO grant_requests VALUES ('r1', 'mira', 'tool.call', 'linear', 'open', 1)`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var grants, requests int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM grants").Scan(&grants))
	require.NoError(t, db.QueryRow("SELECT count(*) FROM grant_requests WHERE state = 'open'").Scan(&requests))
	assert.Equal(t, 2, grants)
	assert.Equal(t, 1, requests)
	_, err = db.Exec(`INSERT INTO grants VALUES ('mira', 'secret.use', 'api-key')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO grant_requests VALUES ('r2', 'mira', 'secret.use', 'api-key', 'open', 2)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO grant_requests VALUES ('r3', 'mira', 'tool.call', 'linear', 'open', 3)`)
	require.Error(t, err, "one open request for a principal, an action and a resource")
	_, err = db.Exec(`INSERT INTO grants VALUES ('mira', 'page.read', 'x')`)
	require.Error(t, err, "an action that is none of the five")
}

func TestOpen_KeepsWhatReferToADocumentWhenItsFormatCheckGainsCanvas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0020_canvas_documents.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role, soul) VALUES ('owner', 'person', 'Ada', '', '')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO documents (id, title, description, format, content, author, editor, created_at, changed_at)
		VALUES ('d1', 'Plan', '', 'md', '# Plan', 'owner', 'owner', 1, 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO document_versions (document, number, kind, author, at, title, description, format, content)
		VALUES ('d1', 1, 'create', 'owner', 1, 'Plan', '', 'md', '# Plan')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var content string
	var versions int
	require.NoError(t, db.QueryRow("SELECT content FROM documents WHERE id = 'd1'").Scan(&content))
	require.NoError(t, db.QueryRow("SELECT count(*) FROM document_versions WHERE document = 'd1'").Scan(&versions))
	assert.Equal(t, "# Plan", content)
	assert.Equal(t, 1, versions, "the rebuilt table deleted no version through the cascade")
	_, err = db.Exec(`INSERT INTO documents (id, title, description, format, content, author, editor, created_at, changed_at)
		VALUES ('d2', 'Board', '', 'canvas', '', 'owner', 'owner', 1, 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO documents (id, title, description, format, content, author, editor, created_at, changed_at)
		VALUES ('d3', 'Other', '', 'pdf', '', 'owner', 'owner', 1, 1)`)
	require.Error(t, err, "a format the check does not name is still refused")
}

func TestOpen_FoldsTheTopicThreadsKeptBeforeMigration0039IntoTheOneChat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	// The hub as it was kept before 0039, with topic threads.
	before := slices.IndexFunc(files, func(file string) bool {
		return strings.Contains(file, "0039_")
	})
	require.NotEqual(t, -1, before, "migration 0039 is among the files")
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role) VALUES
		('owner', 'person', 'Ada', ''), ('mira', 'bot', 'mira', 'Writer')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO threads (id, bot, title, created_at) VALUES ('t1', 'mira', 'Topic', 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO messages (id, sender, recipient, body, sent_at, thread) VALUES
		('old', 'owner', 'mira', 'before topics', 1, 'default'),
		('topic', 'owner', 'mira', 'in a topic', 2, 't1')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var bodies []string
	rows, err := db.Query("SELECT body FROM messages ORDER BY seq")
	require.NoError(t, err)
	for rows.Next() {
		var body string
		require.NoError(t, rows.Scan(&body))
		bodies = append(bodies, body)
	}
	require.NoError(t, rows.Close())
	assert.Equal(t, []string{"before topics", "in a topic"}, bodies)
	_, err = db.Exec("SELECT 1 FROM threads")
	assert.Error(t, err, "the threads are gone")
}

func TestOpen_LeavesAnOrganizationOnlyTheBotsARegistrationBacks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	// The hub as it was kept before 0040, which still showed the owner's
	// own bots to an organization.
	before := slices.IndexFunc(files, func(file string) bool {
		return strings.Contains(file, "0040_")
	})
	require.NotEqual(t, -1, before, "migration 0040 is among the files")
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role) VALUES
		('owner', 'person', 'Ada', ''), ('mira', 'bot', 'mira', 'Writer'),
		('painter', 'bot', 'painter', 'Registered'), ('scribe', 'bot', 'scribe', 'Registered')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO organizations (id, name, joined_at, representative) VALUES
		('acme', 'Acme', 1, 'mira'), ('initech', 'Initech', 1, NULL)`)
	require.NoError(t, err)
	// mira is the owner's own bot shown to both; painter is registered
	// with acme and active; scribe's registration with acme ended.
	_, err = db.Exec(`INSERT INTO organization_bots (organization, bot) VALUES
		('acme', 'mira'), ('initech', 'mira'), ('acme', 'painter'), ('acme', 'scribe')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO registered_bots
		(id, organization, slug, name, soul, soul_version, state, started_by, bot, created_at) VALUES
		('r1', 'acme', 'painter', 'Painter', 'Paint.', 1, 'active', 'owner', 'painter', 1),
		('r2', 'acme', 'scribe', 'Scribe', 'Write.', 1, 'ended', 'owner', 'scribe', 1)`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var shown []string
	rows, err := db.Query("SELECT organization || '/' || bot FROM organization_bots ORDER BY 1")
	require.NoError(t, err)
	for rows.Next() {
		var one string
		require.NoError(t, rows.Scan(&one))
		shown = append(shown, one)
	}
	require.NoError(t, rows.Close())
	assert.Equal(t, []string{"acme/painter"}, shown, "only the active registered bot is still shown")
	var kept int
	require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM participants WHERE id = 'mira'").Scan(&kept))
	assert.Equal(t, 1, kept, "the owner's bot is not touched")
	var representative sql.NullString
	require.NoError(t, db.QueryRow("SELECT representative FROM organizations WHERE id = 'acme'").Scan(&representative))
	assert.False(t, representative.Valid, "the stored representative is cleared")
}

func TestOpen_GivesTheProductsKeptBeforeOrganizationsTheCurrentOneOrTheFirstJoined(t *testing.T) {
	for name, c := range map[string]struct {
		current string
		want    string
	}{
		"the current organization": {current: "beta", want: "beta"},
		"the first joined":         {current: "", want: "acme"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "hub.db")
			db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
			require.NoError(t, err)
			files, err := filepath.Glob("migrations/*.sql")
			require.NoError(t, err)
			before := slices.Index(files, filepath.Join("migrations", "0025_product_organizations.sql"))
			require.Positive(t, before)
			for _, file := range files[:before] {
				statements, err := os.ReadFile(file)
				require.NoError(t, err)
				_, err = db.Exec(string(statements))
				require.NoError(t, err, file)
			}
			_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
			require.NoError(t, err)
			_, err = db.Exec(`INSERT INTO participants (id, kind, name, role, soul) VALUES
				('owner', 'person', 'Ada', '', '')`)
			require.NoError(t, err)
			_, err = db.Exec(`INSERT INTO organizations (id, name, joined_at) VALUES ('acme', 'Acme', 1), ('beta', 'Beta', 2)`)
			require.NoError(t, err)
			if c.current != "" {
				_, err = db.Exec("UPDATE current_organization SET organization = ?", c.current)
				require.NoError(t, err)
			}
			_, err = db.Exec("INSERT INTO products (id, name, manager) VALUES ('launch', 'Launch', 'owner')")
			require.NoError(t, err)
			require.NoError(t, db.Close())

			db, err = store.Open(t.Context(), path)
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })

			var organization, title string
			var published bool
			require.NoError(t, db.QueryRow(
				"SELECT organization, promotion_title, published FROM products WHERE id = 'launch'",
			).Scan(&organization, &title, &published))
			assert.Equal(t, c.want, organization)
			assert.Empty(t, title)
			assert.False(t, published)
		})
	}
}

func TestOpen_KeepsOrdersAcrossARestartAndRefusesAnOrdererThatIsNobody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role) VALUES ('owner', 'person', 'Ada', '')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO orders (id, product, organization, orderer, title, request, item, placed_at)
		VALUES ('o1', 'launch', 'acme', 'owner', 'Kit', 'Three pages.', 'i1', 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO orders (id, product, organization, orderer, title, request, item, placed_at)
		VALUES ('o2', 'launch', 'acme', 'nobody', 'Kit', 'x', 'i2', 1)`)
	require.Error(t, err, "an orderer is a participant")
	_, err = db.Exec(`INSERT INTO orders (id, product, organization, orderer, title, request, item, placed_at)
		VALUES ('o3', 'launch', 'acme', 'owner', 'Kit', 'x', 'i1', 1)`)
	require.Error(t, err, "an item runs one order")
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var request string
	var result sql.NullString
	require.NoError(t, db.QueryRow("SELECT request, result FROM orders WHERE id = 'o1'").Scan(&request, &result))
	assert.Equal(t, "Three pages.", request)
	assert.False(t, result.Valid, "an order has no result until it is delivered")
}

func TestOpen_DiscardsTheGiveTimeOfATaskAndKeepsItWithNoStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0031_task_started_at.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role, soul) VALUES
		('owner', 'person', 'Ada', '', ''), ('mira', 'bot', 'mira', 'Writer', '')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO messages (id, sender, recipient, body, sent_at) VALUES ('m1', 'owner', 'mira', 'hi', 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO tasks (message, bot, state) VALUES ('m1', 'mira', 'given')`)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE tasks SET given_at = 1700000000000 WHERE message = 'm1'`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var state string
	var startedAt sql.NullInt64
	require.NoError(t, db.QueryRow("SELECT state, started_at FROM tasks WHERE message = 'm1'").Scan(&state, &startedAt))
	assert.Equal(t, "given", state)
	assert.False(t, startedAt.Valid, "the give time is discarded, not taken for a start")
	_, err = db.Exec("SELECT given_at FROM tasks")
	assert.Error(t, err, "the column is dropped")
}

func TestOpen_KeepsTheParticipantsKeptBeforeTheSoulColumnWasDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0032_participants_drop_soul.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role, soul, harness, look) VALUES
		('owner', 'person', 'Ada', '', '', '', ''), ('mira', 'bot', 'mira', 'Writer', 'You lead.', 'codex', '{"hue":1}')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO messages (id, sender, recipient, body, sent_at) VALUES ('m1', 'owner', 'mira', 'hi', 1)`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var name, role, harness, look string
	require.NoError(t, db.QueryRow("SELECT name, role, harness, look FROM participants WHERE id = 'mira'").
		Scan(&name, &role, &harness, &look))
	assert.Equal(t, []string{"mira", "Writer", "codex", `{"hue":1}`}, []string{name, role, harness, look})
	_, err = db.Exec("SELECT soul FROM participants")
	require.Error(t, err, "the hub keeps no SOUL")
	var messages int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM messages").Scan(&messages))
	assert.Equal(t, 1, messages, "what refers to a participant stays")
}
