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

// TestMigration_ExistingPagesBecomeOrganisationNotesOwnedByTheirCreator
// applies 000008 to pages that existed before it, in a schema shaped as
// 000001 leaves them: every existing page becomes an organisation note
// owned by its creator, and the constraints the migration adds refuse
// what does not fit. The pages carry no owner, so the backfill and the
// NOT NULL it sets are what the test reads.
func TestMigration_ExistingPagesBecomeOrganisationNotesOwnedByTheirCreator(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	script, err := os.ReadFile(filepath.Join(migrationsDir(t), "000008_documents.up.sql"))
	require.NoError(t, err)
	conn, err := pgx.ConnectConfig(ctx, p.Config().ConnConfig.Copy())
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := conn.Exec(ctx, "SET search_path TO public; DROP SCHEMA IF EXISTS documents_migration CASCADE")
		assert.NoError(t, err)
		assert.NoError(t, conn.Close(ctx))
	})
	exec := func(sql string) {
		t.Helper()
		_, err := conn.Exec(ctx, sql)
		require.NoError(t, err)
	}
	exec("DROP SCHEMA IF EXISTS documents_migration CASCADE; CREATE SCHEMA documents_migration")
	exec("SET search_path TO documents_migration")
	// The pages table as 000001 leaves it, one page under another so the
	// migration's flat backfill is read on a tree too.
	exec(`
		CREATE TABLE pages (
			org        text        NOT NULL,
			id         text        NOT NULL,
			parent_id  text,
			title      text        NOT NULL DEFAULT '',
			position   integer     NOT NULL,
			created_by text        NOT NULL,
			created_at timestamptz NOT NULL,
			updated_at timestamptz NOT NULL,
			PRIMARY KEY (org, id),
			FOREIGN KEY (org, parent_id) REFERENCES pages (org, id) ON DELETE CASCADE,
			CONSTRAINT pages_not_own_parent CHECK (parent_id IS DISTINCT FROM id),
			CONSTRAINT pages_position CHECK (position >= 0),
			CONSTRAINT pages_title_length CHECK (octet_length(title) <= 500)
		)`)
	exec(`INSERT INTO pages (org, id, title, position, created_by, created_at, updated_at)
		VALUES ('acme', 'top', 'Home', 0, 'grn:root/iam/user/ada', now(), now())`)
	exec(`INSERT INTO pages (org, id, parent_id, title, position, created_by, created_at, updated_at)
		VALUES ('acme', 'child', 'top', 'Notes', 0, 'grn:acme/iam/bot/a', now(), now())`)

	exec(string(script))

	rows, err := conn.Query(ctx,
		`SELECT id, owner, kind, scope, team, status, assignee, due::text FROM pages ORDER BY id`)
	require.NoError(t, err)
	type pageRow struct {
		ID, Owner, Kind, Scope, Team string
		Status, Assignee, Due        *string
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pageRow])
	require.NoError(t, err)
	assert.Equal(t, []pageRow{
		{"child", "grn:acme/iam/bot/a", "note", "organisation", "", nil, nil, nil},
		{"top", "grn:root/iam/user/ada", "note", "organisation", "", nil, nil, nil},
	}, got)

	// The owner the migration makes required, and the task's fields on a
	// task alone: each insert is refused by one constraint.
	refused := func(sql, constraint string) {
		t.Helper()
		_, err := conn.Exec(ctx, sql)
		require.Error(t, err)
		assert.Contains(t, err.Error(), constraint)
	}
	refused(`INSERT INTO pages (org, id, position, created_by, created_at, updated_at)
		VALUES ('acme', 'third', 0, 'grn:root/iam/user/ada', now(), now())`, "owner")
	refused(`INSERT INTO pages (org, id, position, created_by, owner, kind, status, created_at, updated_at)
		VALUES ('acme', 'task', 0, 'grn:root/iam/user/ada', 'grn:root/iam/user/ada', 'task', 'blocked', now(), now())`,
		"pages_task_status")
	refused(`INSERT INTO pages (org, id, position, created_by, owner, kind, status, created_at, updated_at)
		VALUES ('acme', 'note', 0, 'grn:root/iam/user/ada', 'grn:root/iam/user/ada', 'note', 'todo', now(), now())`,
		"pages_task_fields")
}
