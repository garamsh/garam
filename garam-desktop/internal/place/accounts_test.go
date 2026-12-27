package place_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func TestEngineAccounts_ListOrderRenameAndRemoveOverTheReferenceDaemon(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	harness := reference.AccountHarness

	listed, err := client.EngineAccounts(t.Context(), harness)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, "default", listed[0].ID)

	ordered, err := client.OrderEngineAccounts(t.Context(), harness, []string{"second", "default"})
	require.NoError(t, err)
	assert.Equal(t, "second", ordered[0].ID)

	renamed, err := client.RenameEngineAccount(t.Context(), harness, "second", "Work")
	require.NoError(t, err)
	assert.Equal(t, "Work", renamed[0].Label)

	removed, err := client.RemoveEngineAccount(t.Context(), harness, "second")
	require.NoError(t, err)
	require.Len(t, removed, 1)
	assert.Equal(t, "default", removed[0].ID)
}

func TestEngineAccounts_RefuseWhatThePlaceRefuses(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	harness := reference.AccountHarness

	_, err := client.EngineAccounts(t.Context(), "opencode")
	require.ErrorIs(t, err, place.ErrNoAccounts)

	_, err = client.RemoveEngineAccount(t.Context(), harness, "default")
	require.Error(t, err)

	_, err = client.RenameEngineAccount(t.Context(), harness, "second", "")
	require.Error(t, err)

	_, err = client.OrderEngineAccounts(t.Context(), harness, []string{"default"})
	require.Error(t, err)
}

func TestUseEngineAccount_ChoosesOneAndRefusesOneThatNeedsASignIn(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	harness := reference.AccountHarness

	used, err := client.UseEngineAccount(t.Context(), harness, "default")
	require.NoError(t, err)
	assert.True(t, used[0].InUse)
	assert.False(t, used[1].InUse)

	_, err = client.UseEngineAccount(t.Context(), harness, "second")
	require.Error(t, err)
}

func TestAccountAuto_IsWhatWasSetForEachEngine(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)

	read, err := client.AccountAuto(t.Context())
	require.NoError(t, err)
	assert.Equal(t, place.AccountSwitching{Claude: new(true)}, read)

	require.NoError(t, client.SetAccountAuto(t.Context(), "codex", true))
	require.NoError(t, client.SetAccountAuto(t.Context(), "claude-code", false))
	require.NoError(t, client.SettleAccountAuto(t.Context(), true))

	read, err = client.AccountAuto(t.Context())
	require.NoError(t, err)
	assert.Equal(t, place.AccountSwitching{Claude: new(false), Codex: true}, read, "what is set is not settled again")
}

func TestLeftRecords_ReadsTheReferencePlaces(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)

	records, err := client.LeftRecords(t.Context(), reference.AccountHarness)
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.Equal(t, 3, records[0].Unknown)

	_, err = client.LeftRecords(t.Context(), "opencode")
	require.ErrorIs(t, err, place.ErrNoAccounts)
}
