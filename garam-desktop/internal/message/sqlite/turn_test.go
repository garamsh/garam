package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A turn given again, as after the daemon's restart, keeps what it
// first started under.
func TestRepositoryKeepTurnUnder_KeepsWhatTheTurnFirstStartedUnder(t *testing.T) {
	db, r := openHub(t)
	ctx := t.Context()
	require.NoError(t, r.Add(ctx, chat("asked", "owner", "mira"), "mira"))
	require.NoError(t, r.KeepTurnUnder(ctx, "asked", "isolated"))

	require.NoError(t, r.KeepTurnUnder(ctx, "asked", "switched"))

	var kept string
	require.NoError(t, db.QueryRow("SELECT isolation FROM tasks WHERE message = 'asked'").Scan(&kept))
	assert.Equal(t, "isolated", kept)
}
