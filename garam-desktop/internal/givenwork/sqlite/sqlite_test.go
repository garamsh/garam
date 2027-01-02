package sqlite_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/garam-desktop/internal/givenwork/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func TestRepository_KeepsTheLastSettingOfEachBotOverARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	open := func() (*sqlite.Repository, func()) {
		db, err := store.Open(t.Context(), path)
		require.NoError(t, err)
		return sqlite.New(db), func() { _ = db.Close() }
	}
	r, closeDB := open()
	before, err := r.Of(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, givenwork.Kept{}, before, "off until the owner turns it on")
	everybody := givenwork.Kept{Setting: givenwork.Setting{On: true, Everybody: true}, Basis: "codex key"}
	chosen := givenwork.Kept{Setting: givenwork.Setting{On: true, Chosen: []givenwork.Chosen{
		{ID: "grn:garam/iam/user/kim", Name: "Kim", Kind: givenwork.KindPerson},
		{ID: "grn:acme/iam/group/sales", Name: "Sales", Kind: givenwork.KindTeam},
	}}, Basis: "claude sign-in", Told: true}
	require.NoError(t, r.Save(t.Context(), "mira", everybody))
	require.NoError(t, r.Save(t.Context(), "noor", everybody))
	require.NoError(t, r.Save(t.Context(), "mira", chosen))
	closeDB()

	r, closeDB = open()
	t.Cleanup(closeDB)
	got, err := r.Of(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, chosen, got)
	got, err = r.Of(t.Context(), "noor")
	require.NoError(t, err)
	assert.Equal(t, everybody, got)
}
