package integration_test

import (
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMigration000105_RemovesTheCoworkAppAndItsInstallations applies
// 000105 over an organization holding the installations 000097 gave
// it: cowork's app and installation go, with the system permit the
// installation fed the policy service, and codehub's stay. The way
// down writes the app and one installation per organization back.
func TestMigration000105_RemovesTheCoworkAppAndItsInstallations(t *testing.T) {
	ctx := t.Context()
	databaseURL := isolatedSchema(t, pool(t), "migrate_000105_cowork")
	m, err := migrate.New("file://"+migrationsDir(t), databaseURL)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = m.Close() })
	require.NoError(t, m.Migrate(96))
	p, err := pgxpool.New(ctx, databaseURL)
	require.NoError(t, err)
	t.Cleanup(p.Close)

	root := orgRootGRN("aged").String()
	execSQL(t, p, "INSERT INTO orgs (grn, name, created_at, updated_at) VALUES ($1, 'aged', now(), now())", root)
	require.NoError(t, m.Migrate(104))
	const held = "SELECT count(*) FROM installations WHERE org_grn = $1 AND grn = $2"
	const appRows = "SELECT count(*) FROM apps WHERE grn = 'grn:root/iam/app/cowork'"
	require.Equal(t, 1, countRows(t, p, appRows))
	require.Equal(t, 1, countRows(t, p, held, root, "grn:aged/iam/installation/cowork"))

	require.NoError(t, m.Migrate(105))
	assert.Zero(t, countRows(t, p, appRows))
	assert.Zero(t, countRows(t, p, held, root, "grn:aged/iam/installation/cowork"))
	assert.Equal(t, 1, countRows(t, p, held, root, "grn:aged/iam/installation/codehub"), "codehub's installation stands")
	assert.Equal(t, 1, countRows(t, p, "SELECT count(*) FROM apps WHERE slug = 'codehub'"))

	require.NoError(t, m.Migrate(104), "000105 rolls back")
	assert.Equal(t, 1, countRows(t, p, appRows))
	assert.Equal(t, 1, countRows(t, p, held, root, "grn:aged/iam/installation/cowork"))
	sends := `SELECT count(*) FROM policy_entity_state('Iam::Installation', $1), unnest(operations) AS o
		WHERE o = 'iam:message.send'`
	assert.Equal(t, 1, countRows(t, p, sends, "grn:aged/iam/installation/cowork"))
}
