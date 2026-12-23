package app_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func ids(accounts []place.EngineAccount) []string {
	out := make([]string, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, a.ID)
	}
	return out
}

func TestEngineAccounts_ListOrderRenameAndRemove(t *testing.T) {
	serveLogins(t, nil)
	service := app.NewEngineAccountService(place.New(nil), nil)

	listed, err := service.List(t.Context(), reference.AccountHarness)
	require.NoError(t, err)
	assert.Equal(t, app.AccountsRead, listed.State)
	assert.Equal(t, []string{"default", "second"}, ids(listed.Accounts))

	ordered, err := service.Order(t.Context(), reference.AccountHarness, []string{"second", "default"})
	require.NoError(t, err)
	assert.Equal(t, []string{"second", "default"}, ids(ordered.Accounts))

	renamed, err := service.Rename(t.Context(), reference.AccountHarness, "second", "Work")
	require.NoError(t, err)
	assert.Equal(t, "Work", renamed.Accounts[0].Label)

	removed, err := service.Remove(t.Context(), reference.AccountHarness, "second")
	require.NoError(t, err)
	assert.Equal(t, []string{"default"}, ids(removed.Accounts))
}

func TestEngineAccounts_RefusesTheEnginesOwnLoginRemoval(t *testing.T) {
	serveLogins(t, nil)

	_, err := app.NewEngineAccountService(place.New(nil), nil).
		Remove(t.Context(), reference.AccountHarness, "default")

	require.Error(t, err)
}

func TestEngineAccounts_AnswersNoneForAHarnessWithoutAccounts(t *testing.T) {
	serveLogins(t, nil)

	answer, err := app.NewEngineAccountService(place.New(nil), nil).List(t.Context(), "opencode")

	require.NoError(t, err)
	assert.Equal(t, app.AccountsNone, answer.State)
}

// Accounts the daemon serves to another account are none of this
// one's, which the page leaves to the login to explain; the control is
// another refusal of the same route, which stays an error.
func TestEngineAccounts_AnswersNoneWhereTheLoginIsAnotherAccounts(t *testing.T) {
	serveRoutes(t, "/accounts/", refuse(http.StatusForbidden, v1alpha1.ErrLoginForbidden))

	answer, err := app.NewEngineAccountService(place.New(nil), nil).List(t.Context(), reference.AccountHarness)

	require.NoError(t, err)
	assert.Equal(t, app.AccountsNone, answer.State)

	serveRoutes(t, "/accounts/", refuse(http.StatusForbidden, v1alpha1.ErrForbiddenPeer))

	_, err = app.NewEngineAccountService(place.New(nil), nil).List(t.Context(), reference.AccountHarness)

	require.Error(t, err)
}

// The folders opened are the ones the place names; the control is a
// harness it keeps no accounts for, which opens none.
func TestEngineAccounts_OpensTheFoldersRecordsStayedIn(t *testing.T) {
	serveLogins(t, nil)
	var opened []string
	service := app.NewEngineAccountService(place.New(nil), func(folder string) error {
		opened = append(opened, folder)
		return nil
	})
	records, err := service.LeftRecords(t.Context(), reference.AccountHarness)
	require.NoError(t, err)
	require.Len(t, records, 1)

	require.NoError(t, service.OpenLeftRecords(t.Context(), "opencode"))
	assert.Empty(t, opened)
	require.NoError(t, service.OpenLeftRecords(t.Context(), reference.AccountHarness))
	assert.Equal(t, []string{records[0].Folder}, opened)
}
