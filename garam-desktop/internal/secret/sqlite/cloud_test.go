package sqlite_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/secret/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// A version that knows no cloud reads provider alone. It has the bots
// given an Anthropic key without a value wait, and runs those given one of
// a provider it does not know on the owner's login.
func TestAdd_KeepsACloudsKeyAsOneOfItsModelAPI(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r := sqlite.New(db)
	for id, provider := range map[string]secret.Provider{"cloud": secret.ProviderFoundry, "own": secret.ProviderAnthropic, "http": "", "vertex": secret.ProviderVertex} {
		kind := secret.KindModel
		if provider == "" {
			kind = secret.KindHTTP
		}
		added := secret.Secret{ID: id, Name: id, Kind: kind, Provider: provider, Sites: []string{"a.example"}, AllowedModels: []string{}}
		if provider == secret.ProviderVertex {
			added.Account = "our-project"
		}
		require.NoError(t, r.Add(t.Context(), added))
		require.NoError(t, r.Change(t.Context(), added))
	}

	rows, err := db.QueryContext(t.Context(), "SELECT id, provider, cloud FROM secrets")
	require.NoError(t, err)
	defer func() { assert.NoError(t, rows.Close()) }()
	stored := map[string][2]string{}
	for rows.Next() {
		var id, provider, cloud string
		require.NoError(t, rows.Scan(&id, &provider, &cloud))
		stored[id] = [2]string{provider, cloud}
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, map[string][2]string{"cloud": {"anthropic", "foundry"}, "own": {"anthropic", ""}, "http": {"", ""}, "vertex": {"anthropic", "vertex/our-project"}}, stored)

	listed, err := r.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 4)
	assert.Equal(t, secret.ProviderFoundry, listed[0].Provider)
	assert.Equal(t, secret.ProviderAnthropic, listed[2].Provider)
	got, err := r.Get(t.Context(), "cloud")
	require.NoError(t, err)
	assert.Equal(t, secret.ProviderFoundry, got.Provider)
	got, err = r.Get(t.Context(), "vertex")
	require.NoError(t, err)
	assert.Equal(t, secret.ProviderVertex, got.Provider)
	assert.Equal(t, "our-project", got.Account)
	assert.Equal(t, got.Account, listed[3].Account)
}
