package store_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
	siteaddresssqlite "github.com/garamsh/garam/garam-desktop/internal/siteaddress/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// Which folder is the app's on each system is package folders'; this is
// the database's place in it.
func TestPath_IsHubDBInTheAppsDataFolder(t *testing.T) {
	env := map[string]string{"LocalAppData": t.TempDir()}
	getenv := func(name string) string { return env[name] }
	dir := t.TempDir()
	home := func() (string, error) { return dir, nil }
	data, err := folders.Data(folders.Env{Getenv: getenv, Home: home})
	require.NoError(t, err)

	got, err := store.Path(getenv, home)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(data, "hub.db"), got)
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
		// Windows keeps no mode that closes a file to others: what does
		// there is the account's own %LocalAppData%, where the app's
		// folders lie (package folders).
		if runtime.GOOS != "windows" {
			assert.Equal(t, mode, info.Mode().Perm(), p)
		}
	}
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	var rows, version int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM participants").Scan(&rows))
	assert.Equal(t, 1, rows)
	require.NoError(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	writes, oldestReader, err := store.Form()
	require.NoError(t, err)
	assert.Equal(t, version, writes, "a release says which form it leaves")
	assert.LessOrEqual(t, oldestReader, version)
	var recorded int
	require.NoError(t, db.QueryRow("SELECT form FROM oldest_reader").Scan(&recorded))
	assert.Equal(t, oldestReader, recorded, "a version before reads it in the database")
	require.NoError(t, db.Close())
}

func TestOpen_OpensADatabaseOfANewerVersionThatThisOneReads(t *testing.T) {
	writes, _, err := store.Form()
	require.NoError(t, err)
	for name, c := range map[string]struct {
		newer string
		opens bool
	}{
		"it reads it":          {fmt.Sprintf("UPDATE oldest_reader SET form = %d", writes), true},
		"it is too old for it": {fmt.Sprintf("UPDATE oldest_reader SET form = %d", writes+1), false},
		"nothing says so":      {"DELETE FROM oldest_reader", false},
		"nothing can say so":   {"DROP TABLE oldest_reader", false},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "hub.db")
			db, err := store.Open(t.Context(), path)
			require.NoError(t, err)
			_, err = db.Exec(fmt.Sprintf("%s; CREATE TABLE added_since (a INTEGER); PRAGMA user_version = %d", c.newer, writes+1))
			require.NoError(t, err)
			require.NoError(t, db.Close())

			db, err = store.Open(t.Context(), path)
			if !c.opens {
				require.ErrorIs(t, err, store.ErrNewerSchema)
				return
			}
			require.NoError(t, err)
			_, err = db.Exec("INSERT INTO participants (id, kind, name, role) VALUES ('owner', 'person', 'Ada', '')")
			require.NoError(t, err)
			var version, oldest int
			require.NoError(t, db.QueryRow("PRAGMA user_version").Scan(&version))
			require.NoError(t, db.QueryRow("SELECT form FROM oldest_reader").Scan(&oldest))
			assert.Equal(t, [2]int{writes + 1, writes}, [2]int{version, oldest}, "what the newer version says stays")
			require.NoError(t, db.Close())
		})
	}
}

// TestMigrations_SaysWhichVersionsReadIt holds a migration after the
// oldest form that still works on the database to what such a version
// does not notice.
func TestMigrations_SaysWhichVersionsReadIt(t *testing.T) {
	_, oldest, err := store.Form()
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	for _, file := range files[oldest:] {
		if _, said := mayBeRead[filepath.Base(file)]; said {
			continue
		}
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		for _, s := range unnoticedNot(string(statements)) {
			t.Errorf("%s: a version of form %d may not work on what this leaves: raise oldestReader in store.go to this migration's form, or say here why it may:\n%s", file, oldest, s)
		}
	}
	assert.Len(t, unnoticedNot(`CREATE TABLE a (b INTEGER);
CREATE UNIQUE INDEX c ON a (b); -- one; more
ALTER TABLE a ADD COLUMN d TEXT NOT NULL DEFAULT '';
ALTER TABLE a ADD COLUMN e TEXT NOT NULL;
ALTER TABLE a DROP COLUMN b;
UPDATE a SET b = 1;`), 3, "control")
}

// mayBeRead are the migrations that do more, each with why the oldest
// reader works on what it leaves.
var mayBeRead = map[string]string{
	"0077_organizations_followed.sql": "it writes a column and tables that version reads none of, " +
		"and drops seat choices, which that version reads as none made",
	"0088_chat_changes.sql":  "its triggers refuse no write, and add rows to a table that version reads none of",
	"0089_stop_switch.sql":   "it fills a column and a table that version reads none of",
	"0090_message_marks.sql": "it sets a column that version neither reads nor writes",
	"0103_task_stopped_for_memory.sql": "its trigger refuses no write, and adds rows to a table that version " +
		"reads none of",
	"0108_bot_askers.sql": "its trigger refuses no delete, and drops rows of tables that version reads none of",
	"0109_remote_no_browser.sql": "it drops tables and columns of remote use, which no released version " +
		"reads or writes: no version released by then had remote use",
	"0110_pressed_requests.sql": "its trigger refuses no delete, and drops rows of a table that version reads none of",
	"0111_wait_isolation.sql":   "it sets a column that version neither reads nor writes",
	"0112_turn_isolation.sql":   "it sets a column that version neither reads nor writes",
	"0114_connector_asks.sql": "no screen of the release that adds it sets the value, so no card of a call is made " +
		"for that version to read; the release that adds the screen raises oldestReader to this form (ADR-0395)",
	"0119_task_told.sql":       "it writes a row of a table that version reads none of",
	"0122_worker_items.sql":    "its trigger refuses no delete, and drops rows of a table that version reads none of",
	"0126_removed_secrets.sql": "its trigger refuses no delete, and adds rows to a table that version reads none of",
}

// unnoticedNot are the statements that do more than add a table, an
// index, or a column that a row may be written without.
func unnoticedNot(statements string) []string {
	statements = regexp.MustCompile(`--[^\n]*`).ReplaceAllString(statements, "")
	var more []string
	for s := range strings.SplitSeq(statements, ";") {
		s = strings.ToUpper(strings.Join(strings.Fields(s), " "))
		column := strings.HasPrefix(s, "ALTER TABLE") && strings.Contains(s, " ADD COLUMN ") &&
			(!strings.Contains(s, " NOT NULL") || strings.Contains(s, " DEFAULT "))
		if s != "" && !column && !regexp.MustCompile(`^CREATE (TABLE|(UNIQUE )?INDEX) `).MatchString(s) {
			more = append(more, s)
		}
	}
	return more
}

// TestMigrations_AreNumberedInTheOrderTheyMerged holds each new
// migration to the number after the last. A database counts the
// migrations it applied, so one that merges below a number an installed
// app applied takes that one's place in the count and is never run
// there, and the one it moved up is run twice.
func TestMigrations_AreNumberedInTheOrderTheyMerged(t *testing.T) {
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	numbers := make([]string, 0, len(files))
	for _, file := range files {
		number, _, _ := strings.Cut(filepath.Base(file), "_")
		numbers = append(numbers, number)
	}

	// Numbers no migration was released with, which none may take now.
	unused := []int{15, 22, 23, 44}
	var want []string
	for n := 1; len(want) < len(files); n++ {
		if !slices.Contains(unused, n) {
			want = append(want, fmt.Sprintf("%04d", n))
		}
	}
	assert.Equal(t, want, numbers,
		"rename a new migration to the number after dev's last; one that skips a number merges after the pull request that has it")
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
	_, err = db.Exec(`INSERT INTO grants (principal, action, resource) VALUES ('mira', 'secret.use', 'api-key')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO grant_requests VALUES ('r2', 'mira', 'secret.use', 'api-key', 'open', 2)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO grant_requests VALUES ('r3', 'mira', 'tool.call', 'linear', 'open', 3)`)
	require.Error(t, err, "one open request for a principal, an action and a resource")
	_, err = db.Exec(`INSERT INTO grants (principal, action, resource) VALUES ('mira', 'page.read', 'x')`)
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

func TestOpen_DropsTheProductsAndOrdersTheHubKeptBeforeTheStoreMovedToThePlatform(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0043_retire_hub_products.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role) VALUES ('owner', 'person', 'Ada', '')`)
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO products (id, name, manager) VALUES ('launch', 'Launch', 'owner')")
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	for _, table := range []string{"products", "processes", "process_next", "items", "moves", "orders"} {
		var kept int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name = ?", table).Scan(&kept), table)
		assert.Zero(t, kept, table)
	}
	var owners int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM participants").Scan(&owners))
	assert.Equal(t, 1, owners, "what is not the store's is kept")
	_, err = db.Exec("SELECT item FROM messages")
	require.Error(t, err, "a message no longer names an item")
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

func TestOpen_KeepsOnlyWhatABotMayStillSendABot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0051_bot_messages.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role) VALUES
		('owner', 'person', 'Ada', ''), ('pat', 'person', 'Pat', ''),
		('mira', 'bot', 'mira', ''), ('noor', 'bot', 'noor', '')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO grants (principal, action, resource) VALUES
		('mira', 'chat.send', 'noor'), ('mira', 'wake', 'noor'), ('mira', 'mail.send', 'noor'),
		('pat', 'chat.send', 'mira'), ('mira', 'tool.call', 'noor')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO messages (id, kind, sender, recipient, body, sent_at, state) VALUES
		('m1', 'chat', 'owner', 'mira', 'start', 1, 'sent'),
		('m2', 'chat', 'mira', 'noor', 'may I', 2, 'held'),
		('m3', 'mail', 'mira', 'noor', 'a mail', 3, 'held'),
		('m4', 'chat', 'mira', 'noor', 'do it', 4, 'sent'),
		('m5', 'chat', 'mira', 'noor', 'and this', 5, 'sent')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO tasks (message, bot, state) VALUES
		('m1', 'mira', 'given'), ('m4', 'noor', 'given'), ('m5', 'noor', 'pending')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	rows, err := db.Query("SELECT principal || ' ' || action || ' ' || resource FROM grants ORDER BY 1")
	require.NoError(t, err)
	var grants []string
	for rows.Next() {
		var g string
		require.NoError(t, rows.Scan(&g))
		grants = append(grants, g)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	assert.Equal(t, []string{"mira mail.send noor", "mira tool.call noor", "pat chat.send mira"}, grants,
		"a bot's chat and wake grants on a bot go")
	state := func(query, id string) string {
		var s string
		require.NoError(t, db.QueryRow(query, id).Scan(&s))
		return s
	}
	assert.Equal(t, "refused", state("SELECT state FROM messages WHERE id = ?", "m2"), "a held chat between bots")
	assert.Equal(t, "held", state("SELECT state FROM messages WHERE id = ?", "m3"), "a held mail waits")
	assert.Equal(t, "given", state("SELECT state FROM tasks WHERE message = ?", "m1"))
	assert.Equal(t, "given", state("SELECT state FROM tasks WHERE message = ?", "m4"), "a running task ends as before")
	assert.Equal(t, "failed", state("SELECT state FROM tasks WHERE message = ?", "m5"))
	assert.Empty(t, state("SELECT standing FROM messages WHERE id = ?", "m1"))
	_, err = db.Exec("SELECT bot_to_bot FROM settings")
	require.Error(t, err, "the switch is gone")
}

func TestOpen_HasTheBotsThatNamedMvmdFollowTheDefaultAndTheDefaultBeTheHostSandbox(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0056_no_mvmd_workspace_kind.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role, workspace_kind) VALUES
		('owner', 'person', 'Ada', '', ''), ('mira', 'bot', 'mira', 'Writer', 'mvmd'),
		('kai', 'bot', 'kai', 'Coder', 'host-sandbox')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO registered_bots (id, organization, slug, name, soul, soul_version, state, created_at, workspace_kind)
		VALUES ('r1', 'acme', 'painter', 'Painter', 'Paint.', 1, 'requested', 0, 'mvmd')`)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE workspace_default SET kind = 'mvmd'")
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	kinds := map[string]string{}
	rows, err := db.Query("SELECT id, workspace_kind FROM participants")
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	for rows.Next() {
		var id, kind string
		require.NoError(t, rows.Scan(&id, &kind))
		kinds[id] = kind
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, map[string]string{"owner": "", "mira": "", "kai": "host-sandbox"}, kinds,
		"a bot that named mvmd follows the default, and another kind stays")
	var registered, fallback string
	require.NoError(t, db.QueryRow("SELECT workspace_kind FROM registered_bots WHERE id = 'r1'").Scan(&registered))
	assert.Empty(t, registered, "a registered bot that named mvmd follows the default")
	require.NoError(t, db.QueryRow("SELECT kind FROM workspace_default").Scan(&fallback))
	assert.Equal(t, "host-sandbox", fallback)
}

func TestOpen_HasTheBotsThatNamedAContainerFollowTheDefaultAndTheDefaultBeTheHostSandbox(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0058_no_container_workspace_kind.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role, workspace_kind) VALUES
		('owner', 'person', 'Ada', '', ''), ('mira', 'bot', 'mira', 'Writer', 'container'),
		('kai', 'bot', 'kai', 'Coder', 'host-sandbox')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO registered_bots (id, organization, slug, name, soul, soul_version, state, created_at, workspace_kind)
		VALUES ('r1', 'acme', 'painter', 'Painter', 'Paint.', 1, 'requested', 0, 'container')`)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE workspace_default SET kind = 'container'")
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	kinds := map[string]string{}
	rows, err := db.Query("SELECT id, workspace_kind FROM participants")
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	for rows.Next() {
		var id, kind string
		require.NoError(t, rows.Scan(&id, &kind))
		kinds[id] = kind
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, map[string]string{"owner": "", "mira": "", "kai": "host-sandbox"}, kinds,
		"a bot that named a container follows the default, and another kind stays")
	var registered, fallback string
	require.NoError(t, db.QueryRow("SELECT workspace_kind FROM registered_bots WHERE id = 'r1'").Scan(&registered))
	assert.Empty(t, registered, "a registered bot that named a container follows the default")
	require.NoError(t, db.QueryRow("SELECT kind FROM workspace_default").Scan(&fallback))
	assert.Equal(t, "host-sandbox", fallback)
}

// The database is made by the migrations of the version before, so what
// 0060 meets is that version's own schema (garam#3292).
func TestOpen_CarriesTheApplicationsOverAndLeavesNoOwnerAsks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0060_register_applications.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role) VALUES
		('owner', 'person', 'Ada', ''), ('mira', 'bot', 'mira', 'Writer'), ('noor', 'bot', 'noor', 'Writer')`)
	require.NoError(t, err)
	offer := `{"organization":"acme","bot":"mira","name":"Painter","about":"","soul":"Paint it\u0027s asked."}`
	_, err = db.Exec(`INSERT INTO owner_asks (seq, id, bot, question, choices, state, choice, asked_at, answered_at, offer) VALUES
		(1, 'plain-open', 'noor', 'Go on?', 'leave,reply', 'open', '', 1, NULL, ''),
		(2, 'plain-answered', 'noor', 'Go on?', 'leave,reply', 'answered', 'leave', 2, 20, ''),
		(3, 'withdrawn', 'mira', 'Register Painter?', 'register,leave', 'withdrawn', '', 3, NULL, ?),
		(5, 'answered', 'mira', 'Register Painter?', 'register,leave', 'answered', 'register', 5, 50, ?),
		(9, 'open', 'mira', 'Register Painter?', 'register,leave', 'open', '', 9, NULL, ?)`, offer, offer, offer)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO messages (id, kind, sender, recipient, body, sent_at, state) VALUES
		('m1', 'chat', 'owner', 'mira', 'start', 1, 'sent')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO grant_requests VALUES
		('r1', 'mira', 'tool.call', 'linear', 'open', 1), ('r2', 'mira', 'secret.use', 'key', 'refused', 2)`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	type application struct {
		Seq                                    int
		ID, Bot, Question, Offer, State, Taken string
		Asked                                  int
		Answered                               sql.NullInt64
	}
	rows, err := db.Query(`SELECT seq, id, bot, question, offer, state, choice, asked_at, answered_at
		FROM register_applications ORDER BY seq`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var kept []application
	for rows.Next() {
		var a application
		require.NoError(t, rows.Scan(&a.Seq, &a.ID, &a.Bot, &a.Question, &a.Offer, &a.State, &a.Taken, &a.Asked, &a.Answered))
		kept = append(kept, a)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []application{
		{3, "withdrawn", "mira", "Register Painter?", offer, "withdrawn", "", 3, sql.NullInt64{}},
		{5, "answered", "mira", "Register Painter?", offer, "answered", "register", 5, sql.NullInt64{Int64: 50, Valid: true}},
		{9, "open", "mira", "Register Painter?", offer, "open", "", 9, sql.NullInt64{}},
	}, kept)

	var tables int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name LIKE 'owner_asks%'").Scan(&tables))
	assert.Zero(t, tables)
	var requests string
	require.NoError(t, db.QueryRow(`SELECT group_concat(id || ' ' || principal || ' ' || action || ' ' || resource || ' ' || state || ' ' || asked_at, ', ')
		FROM (SELECT * FROM grant_requests ORDER BY id)`).Scan(&requests))
	assert.Equal(t, "r1 mira tool.call linear open 1, r2 mira secret.use key refused 2", requests)
	var own int
	require.NoError(t, db.QueryRow("SELECT own FROM messages WHERE id = 'm1'").Scan(&own))
	assert.Zero(t, own, "a message of before is not marked as the owner's own")
}

func TestOpen_EmptiesTheLogAnAppLeftWithoutClosing(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "hub.db")
	left, err := store.Open(ctx, path)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, left.Close()) })
	_, err = left.ExecContext(ctx, "CREATE TABLE written (x)")
	require.NoError(t, err)
	log, err := os.Stat(path + "-wal")
	require.NoError(t, err)
	require.NotZero(t, log.Size())

	db, err := store.Open(ctx, path)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	log, err = os.Stat(path + "-wal")
	require.NoError(t, err)
	assert.Zero(t, log.Size())
}

// A secret of the version before keeps its sites, and the first look at
// them takes the addresses they answer (ADR-0449).
func TestOpen_BeginsTheSitesAddressesWithTheSecretsThereWere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0086_site_addresses.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO secrets (id, name, kind) VALUES ('nas', 'NAS', 'http')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO secret_sites (secret, site) VALUES ('nas', 'nas.example:8443')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repository := siteaddresssqlite.New(db)
	names, err := repository.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, names)
	begun, err := repository.Begun(t.Context())
	require.NoError(t, err)
	assert.Empty(t, begun)

	address := netip.MustParseAddr("10.1.0.5")
	addresses := siteaddress.NewService(repository, func(ctx context.Context) (map[siteaddress.Use][]string, error) {
		var site string
		err := db.QueryRowContext(ctx, "SELECT site FROM secret_sites WHERE secret = 'nas'").Scan(&site)
		return map[siteaddress.Use][]string{siteaddress.UseSites: {site}}, err
	}, siteaddress.WithNetwork(), siteaddress.WithResolver(func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{address}, nil
	}))
	require.NoError(t, addresses.Look(t.Context()))
	names, err = addresses.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []siteaddress.Name{{Host: "nas.example", Confirmed: []netip.Addr{address}, Taken: true}}, names)
}

// A hub that took its sites before has its model keys to take yet
// (ADR-0454).
func TestOpen_LeavesTheModelKeysAddressesToTake(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0087_model_addresses.sql"))
	require.Positive(t, before)
	for _, file := range files[:before] {
		statements, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.Exec(string(statements))
		require.NoError(t, err, file)
	}
	_, err = db.Exec(fmt.Sprintf("PRAGMA user_version = %d", before))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO site_addresses_begun (id) VALUES (1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO site_addresses (host, address, state) VALUES ('nas.example', '10.1.0.5', 'confirmed')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repository := siteaddresssqlite.New(db)
	begun, err := repository.Begun(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []siteaddress.Use{siteaddress.UseSites}, begun)
	kept, err := repository.Get(t.Context(), "nas.example")
	require.NoError(t, err)
	assert.Equal(t, []netip.Addr{netip.MustParseAddr("10.1.0.5")}, kept.Confirmed)
	require.NoError(t, repository.Begin(t.Context()))
	begun, err = repository.Begun(t.Context())
	require.NoError(t, err)
	assert.Len(t, begun, 2)
}

func TestOpen_NumbersWhatTheChatsHeldBeforeTheirChangesWereNumbered(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0088_chat_changes.sql"))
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
		INSERT OR IGNORE INTO participants (id, kind, name, role) VALUES ('owner', 'bot', 'owner', 'x'), ('mira', 'bot', 'mira', 'x');
		INSERT INTO messages (id, sender, recipient, body, sent_at) VALUES ('m1', 'owner', 'mira', 'a', 1), ('m2', 'mira', 'owner', 'b', 2);
		INSERT INTO messages (id, sender, recipient, body, sent_at, state) VALUES ('held', 'mira', 'owner', 'c', 3, 'held');
		INSERT INTO tasks (message, bot, state) VALUES ('m1', 'mira', 'pending');
		INSERT INTO chat_settings (participant, name) VALUES ('mira', 'Sums');
		INSERT INTO cards (id, bot, task, kind, message, choices, facts, effect, revision, state, asked_at)
		VALUES ('c1', 'mira', 'm1', 'choose', '', '[]', '[]', '', '', 'open', 1)`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)

	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	page, err := messagesqlite.New(db).Changes(t.Context(), 0, 100)
	require.NoError(t, err)
	var got []string
	for _, c := range page.Changes {
		got = append(got, string(c.Kind)+" "+c.ID)
	}
	assert.Equal(t, []string{"message m1", "message m2", "work m1", "chat mira", "card c1"}, got)
}

// An app of the form before the changes were numbered opens the database
// without running a migration, and writes on it.
func TestOpen_NumbersWhatAVersionBeforeTheNumbersWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0088_chat_changes.sql"))
	require.Positive(t, before)

	db, err = sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	var oldest int
	require.NoError(t, db.QueryRow("SELECT form FROM oldest_reader").Scan(&oldest))
	require.LessOrEqual(t, oldest, before, "that version opens it")
	_, err = db.Exec(`INSERT OR IGNORE INTO participants (id, kind, name, role) VALUES ('owner', 'bot', 'owner', 'x'), ('mira', 'bot', 'mira', 'x')`)
	require.NoError(t, err)
	repository := messagesqlite.New(db)
	require.NoError(t, repository.Add(t.Context(), message.Message{
		ID: "m1", Kind: message.KindChat, Sender: "owner", Recipient: "mira", Body: "a",
		SentAt: time.UnixMilli(1), State: message.StateSent,
	}, "mira"))
	require.NoError(t, repository.Given(t.Context(), "m1"))
	require.NoError(t, repository.DeleteMessages(t.Context(), []string{"m1"}))

	page, err := repository.Changes(t.Context(), 0, 100)
	require.NoError(t, err)
	var got []string
	for _, c := range page.Changes {
		require.True(t, c.Gone)
		got = append(got, string(c.Kind)+" "+c.ID)
	}
	assert.ElementsMatch(t, []string{"work m1", "message m1"}, got)
}

func TestOpen_MarksWhatWasKeptFromOutside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0090_message_marks.sql"))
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
		INSERT OR IGNORE INTO participants (id, kind, name, role) VALUES ('owner', 'bot', 'owner', 'x'), ('mira', 'bot', 'mira', 'x');
		INSERT INTO messages (id, sender, recipient, body, sent_at, chain, outside, standing) VALUES
			('fired', 'owner', 'mira', 'a', 1, 'fired', 'request', ''),
			('passed', 'mira', 'owner', 'b', 2, 'fired', '', ''),
			('carried', 'mira', 'owner', 'c', 3, 'carried', '', 'in_org'),
			('owners', 'owner', 'mira', 'd', 4, 'owners', '', '')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)

	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	for id, want := range map[string]int{"fired": 1, "passed": 1, "carried": 1, "owners": 0} {
		var marks int
		require.NoError(t, db.QueryRow("SELECT marks FROM messages WHERE id = ?", id).Scan(&marks))
		assert.Equal(t, want, marks, id)
	}
}

// An earlier version of the app knows neither table of askers, so it is
// the database that drops a deleted bot's from them.
func TestOpen_ADeletedBotLeavesNoAskers(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`INSERT INTO participants (id, kind, name, role) VALUES ('gone', 'bot', 'Gone', '');
INSERT INTO bot_askers (bot, asker) VALUES ('gone', 'kit'), ('kit', 'gone'), ('kit', 'mira');
INSERT INTO started_requests (bot, ref, asker) VALUES ('gone', 'a', 'kit'), ('kit', 'b', 'gone'), ('kit', 'c', 'mira');
INSERT INTO held_requests (bot, ref, sender) VALUES ('gone', 'a', 'kit'), ('kit', 'b', 'gone'), ('kit', 'c', 'mira');
INSERT INTO wake_events (bot, sender, ref, pressed) VALUES ('gone', 'kit', 'a', 1), ('kit', 'gone', 'b', 1), ('kit', 'mira', 'c', 1);
DELETE FROM participants WHERE id = 'gone'`)
	require.NoError(t, err)

	for _, table := range []string{"bot_askers", "started_requests", "held_requests", "wake_events"} {
		var left int
		require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&left))
		assert.Equal(t, 1, left, table)
	}
}

func TestOpen_ATurnGivenBeforeItsIsolationWasKeptStartedBefore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	require.NoError(t, err)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	before := slices.Index(files, filepath.Join("migrations", "0112_turn_isolation.sql"))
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
		INSERT OR IGNORE INTO participants (id, kind, name, role) VALUES ('owner', 'bot', 'owner', 'x'), ('mira', 'bot', 'mira', 'x');
		INSERT INTO messages (id, sender, recipient, body, sent_at, chain) VALUES
			('given', 'owner', 'mira', 'a', 1, 'given'), ('queued', 'owner', 'mira', 'b', 2, 'queued');
		INSERT INTO tasks (message, bot, state) VALUES ('given', 'mira', 'given'), ('queued', 'mira', 'pending')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = store.Open(t.Context(), path)

	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	for id, want := range map[string]string{"given": "before", "queued": ""} {
		var kept string
		require.NoError(t, db.QueryRow("SELECT COALESCE(isolation, '') FROM tasks WHERE message = ?", id).Scan(&kept))
		assert.Equal(t, want, kept, id)
	}
}
