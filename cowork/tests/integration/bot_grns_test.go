package integration_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMigration_RewritesAgentGRNsAsBotGRNs applies the rewrite twice
// to rows holding agent GRNs in every GRN column. The rows are written
// in a schema of their own, shaped as the migrated tables are, so no
// other test's rows are in reach.
func TestMigration_RewritesAgentGRNsAsBotGRNs(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	script, err := os.ReadFile(filepath.Join(migrationsDir(t), "000007_bot_grns.up.sql"))
	require.NoError(t, err)
	conn, err := pgx.ConnectConfig(ctx, p.Config().ConnConfig.Copy())
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := conn.Exec(ctx, "ROLLBACK; DROP SCHEMA IF EXISTS bot_grns CASCADE")
		assert.NoError(t, err)
		assert.NoError(t, conn.Close(ctx))
	})
	exec := func(sql string) {
		t.Helper()
		_, err := conn.Exec(ctx, sql)
		require.NoError(t, err)
	}
	exec("DROP SCHEMA IF EXISTS bot_grns CASCADE; CREATE SCHEMA bot_grns")
	for _, table := range []string{"pages", "channels", "channel_members", "messages", "tasks", "task_comments", "artifacts", "artifact_versions"} {
		exec("CREATE TABLE bot_grns." + table + " (LIKE public." + table + " INCLUDING ALL)")
	}
	exec("SET search_path TO bot_grns")
	exec(`
		INSERT INTO pages (org, id, position, created_by, owner, created_at, updated_at)
			VALUES ('acme', 'p', 0, 'grn:acme/iam/agent/a', 'grn:acme/iam/agent/a', now(), now());
		INSERT INTO channels (org, id, kind, name, created_by, created_at)
			VALUES ('acme', 'c', 'private', 'n', 'grn:acme/iam/agent/a', now());
		INSERT INTO channel_members (org, channel_id, member, added_at) VALUES
			('acme', 'c', 'grn:acme/iam/agent/a', now()),
			('acme', 'c', 'grn:acme/iam/bot/a', now()),
			('acme', 'c', 'grn:acme/iam/agent/b', now()),
			('acme', 'c', 'grn:acme/iam/user/agent', now());
		INSERT INTO messages (org, id, channel_id, author, body, mentions, created_at) VALUES
			('acme', 'm', 'c', 'grn:acme/iam/agent/a', 'grn:acme/iam/agent/a',
			 '{grn:acme/iam/agent/b,grn:acme/iam/user/ada,grn:acme/iam/agent/a,grn:acme/iam/bot/b}', now());
		INSERT INTO tasks (org, id, title, status, assignee, created_by, created_at, updated_at)
			VALUES ('acme', 't', 'x', 'todo', 'grn:acme/iam/agent/a', 'grn:acme/iam/agent/a', now(), now()),
			       ('acme', 'u', 'x', 'todo', NULL, 'grn:acme/iam/user/ada', now(), now());
		INSERT INTO task_comments (org, id, task_id, author, body, created_at)
			VALUES ('acme', 'k', 't', 'grn:acme/iam/agent/a', 'x', now());
		INSERT INTO artifacts (org, id, kind, title, latest, created_by, created_at, updated_at)
			VALUES ('acme', 'r', 'html', 'x', 1, 'grn:acme/iam/agent/a', now(), now());
		INSERT INTO artifact_versions (org, artifact_id, number, blob_key, content_type, size, sha256, created_by, created_at)
			VALUES ('acme', 'r', 1, 'k', 'text/html', 1, 's', 'grn:acme/iam/agent/a', now())`)

	column := func(query string) []string {
		t.Helper()
		rows, err := conn.Query(ctx, query)
		require.NoError(t, err)
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err)
		return got
	}
	const bot = "grn:acme/iam/bot/a"
	for run := range 2 {
		exec(string(script))

		for _, q := range []string{
			"SELECT created_by FROM pages", "SELECT created_by FROM channels",
			"SELECT author FROM messages", "SELECT assignee FROM tasks WHERE id = 't'",
			"SELECT created_by FROM tasks WHERE id = 't'", "SELECT author FROM task_comments",
			"SELECT created_by FROM artifacts", "SELECT created_by FROM artifact_versions",
		} {
			assert.Equal(t, []string{bot}, column(q), "run %d: %s", run, q)
		}
		assert.Equal(t, []string{bot, "grn:acme/iam/bot/b", "grn:acme/iam/user/agent"},
			column(`SELECT member FROM channel_members ORDER BY member COLLATE "C"`), "run %d", run)
		assert.Equal(t, []string{"grn:acme/iam/bot/b", "grn:acme/iam/user/ada", bot},
			column("SELECT m FROM messages, unnest(mentions) WITH ORDINALITY AS u (m, n) ORDER BY n"), "run %d", run)
		assert.Equal(t, []string{"grn:acme/iam/agent/a"}, column("SELECT body FROM messages"), "a body is as written")
		assert.Equal(t, []string{"grn:acme/iam/user/ada"}, column("SELECT created_by FROM tasks WHERE id = 'u'"))
	}
}
