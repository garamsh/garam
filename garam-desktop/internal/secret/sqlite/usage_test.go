package sqlite_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/secret/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// A version before ADR-0444 that takes over again reads the limit its
// owner set there.
func TestChange_KeepsTheRequestsAMinuteOfAVersionBefore(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(t.Context(), "INSERT INTO secrets (id, name, kind, provider, requests_per_minute, tokens_per_day) "+
		"VALUES ('claude', 'Claude', 'model', 'anthropic', 30, 1000)")
	require.NoError(t, err)
	r := sqlite.New(db)
	kept, err := r.Get(t.Context(), "claude")
	require.NoError(t, err)
	require.Equal(t, secret.Limits{TokensPerDay: 1000}, kept.Limits)

	kept.Limits.TokensPerDay = 2000
	require.NoError(t, r.Change(t.Context(), kept))

	var requests, tokens int
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT requests_per_minute, tokens_per_day FROM secrets").Scan(&requests, &tokens))
	assert.Equal(t, 30, requests)
	assert.Equal(t, 2000, tokens)
}

func TestCountUsed_KeepsTheTokensOfTheLastDaysAlone(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := sqlite.New(db)
	on := func(day string) map[string]int64 {
		used, err := r.UsedOn(t.Context(), day)
		require.NoError(t, err)
		return used
	}
	require.NoError(t, r.CountUsed(t.Context(), "e", 1, []secret.DayTokens{{Binding: "a", Day: "2026-12-30", Tokens: 5}, {Binding: "b", Day: "2026-12-30", Tokens: 1}}))
	require.NoError(t, r.CountUsed(t.Context(), "e", 2, []secret.DayTokens{{Binding: "a", Day: "2026-12-30", Tokens: 7}}))
	require.NoError(t, r.CountUsed(t.Context(), "e", 3, nil))
	assert.Equal(t, map[string]int64{"a": 12, "b": 1}, on("2026-12-30"))
	require.NoError(t, r.CountUsed(t.Context(), "e", 4, []secret.DayTokens{{Binding: "a", Day: "2027-01-01", Tokens: 3}}))
	assert.Equal(t, map[string]int64{"a": 3}, on("2027-01-01"))
	require.NoError(t, r.CountUsed(t.Context(), "e", 5, []secret.DayTokens{{Binding: "a", Day: "2026-12-30", Tokens: 1}}))
	assert.Equal(t, map[string]int64{"a": 13, "b": 1}, on("2026-12-30"), "the clock went ahead and came back")
	for i := range 6 {
		require.NoError(t, r.CountUsed(t.Context(), "e", int64(6+i), []secret.DayTokens{{Binding: "a", Day: fmt.Sprintf("2027-01-%02d", 2+i), Tokens: 1}}))
	}
	assert.Empty(t, on("2026-12-30"))
	assert.Equal(t, map[string]int64{"a": 3}, on("2027-01-01"))

	counted, err := r.Counted(t.Context(), "e")
	require.NoError(t, err)
	assert.Equal(t, int64(11), counted)
	require.NoError(t, r.Forgotten(t.Context(), "e"))
	counted, err = r.Counted(t.Context(), "e")
	require.NoError(t, err)
	assert.Zero(t, counted)
}
