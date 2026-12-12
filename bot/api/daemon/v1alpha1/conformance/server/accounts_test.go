//go:build conformance

package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// accountHarness is the engine the suite reads accounts of.
const accountHarness = "codex"

// since0100 skips a test of release 0.10.0 against a daemon that serves an earlier one, and one
// against a place that keeps no accounts of the engine, and runs it with the accounts the place lists.
func since0100(test func(t *testing.T, held []v1alpha1.Account)) func(*testing.T) {
	return sinceAccounts(10, "0.10.0", test)
}

// since0110 is since0100 for a test of release 0.11.0.
func since0110(test func(t *testing.T, held []v1alpha1.Account)) func(*testing.T) {
	return sinceAccounts(11, "0.11.0", test)
}

func sinceAccounts(minor int, release string, test func(t *testing.T, held []v1alpha1.Account)) func(*testing.T) {
	return func(t *testing.T) {
		var versions v1alpha1.Versions
		do(t, socket, http.MethodGet, v1alpha1.VersionsPath, nil).unmarshal(t, &versions)
		for _, v := range versions.Versions {
			if v.Version == v1alpha1.Version && !atLeast(v.SpecRelease, minor) {
				t.Skipf("the daemon serves %s %s, before %s", v.Version, v.SpecRelease, release)
			}
		}
		got := api(t, http.MethodGet, "/accounts/"+accountHarness, nil)
		if got.status == http.StatusNotFound {
			t.Skip("the place keeps no accounts of " + accountHarness)
		}
		require.Equal(t, http.StatusOK, got.status, got.raw)
		var list v1alpha1.List[v1alpha1.Account]
		got.unmarshal(t, &list)
		test(t, list.Items)
	}
}

func idsOf(list []v1alpha1.Account) []string {
	var ids []string
	for _, a := range list {
		ids = append(ids, a.ID)
	}
	return ids
}

func putJSON(t *testing.T, path string, body any) answer {
	t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	return api(t, http.MethodPut, path, raw)
}

// accountsListInOrder holds ACCT-1: each account has an id, a label, a kind and a state, the engine's
// own login is `default`, and no member carries a credential.
func accountsListInOrder(t *testing.T, held []v1alpha1.Account) {
	require.NotEmpty(t, held)
	assert.Contains(t, idsOf(held), "default")
	for _, a := range held {
		assert.NotEmpty(t, a.ID)
		assert.NotEmpty(t, a.Label)
		assert.Contains(t, []string{"subscription", "apiKey"}, a.Kind)
		assert.Contains(t, []string{"ready", "resting", "expired"}, a.State)
	}
	// Control: a harness the place keeps no accounts for is refused.
	assert.Equal(t, http.StatusNotFound, api(t, http.MethodGet, "/accounts/no-such-harness", nil).status)
}

// accountsSetOrder holds ACCT-2: an order that names each account once is taken and answered, and one
// that does not is refused.
func accountsSetOrder(t *testing.T, held []v1alpha1.Account) {
	original := idsOf(held)
	t.Cleanup(func() { putJSON(t, "/accounts/"+accountHarness+"/order", v1alpha1.AccountOrder{Order: original}) })
	reversed := slices.Clone(original)
	slices.Reverse(reversed)

	got := putJSON(t, "/accounts/"+accountHarness+"/order", v1alpha1.AccountOrder{Order: reversed})
	require.Equal(t, http.StatusOK, got.status, got.raw)
	var list v1alpha1.List[v1alpha1.Account]
	got.unmarshal(t, &list)
	assert.Equal(t, reversed, idsOf(list.Items))

	for name, order := range map[string][]string{
		"one left out":     reversed[:len(reversed)-1],
		"one twice":        append(slices.Clone(reversed), reversed[0]),
		"one that is none": append(slices.Clone(reversed[1:]), "no-such-account"),
	} {
		assert.Equal(t, http.StatusBadRequest, putJSON(t, "/accounts/"+accountHarness+"/order", v1alpha1.AccountOrder{Order: order}).status, name)
	}
	var after v1alpha1.List[v1alpha1.Account]
	api(t, http.MethodGet, "/accounts/"+accountHarness, nil).unmarshal(t, &after)
	assert.Equal(t, reversed, idsOf(after.Items), "a refused order changes none")
}

// accountsRename holds ACCT-3.
func accountsRename(t *testing.T, held []v1alpha1.Account) {
	target := held[0]
	t.Cleanup(func() {
		putJSON(t, "/accounts/"+accountHarness+"/"+target.ID, v1alpha1.AccountLabel{Label: target.Label})
	})
	got := putJSON(t, "/accounts/"+accountHarness+"/"+target.ID, v1alpha1.AccountLabel{Label: "Renamed"})
	require.Equal(t, http.StatusOK, got.status, got.raw)
	var list v1alpha1.List[v1alpha1.Account]
	got.unmarshal(t, &list)
	i := slices.IndexFunc(list.Items, func(a v1alpha1.Account) bool { return a.ID == target.ID })
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, "Renamed", list.Items[i].Label)

	for name, label := range map[string]string{"empty": "", "a line break": "a\nb", "too long": string(make([]byte, 129))} {
		assert.Equal(t, http.StatusBadRequest, putJSON(t, "/accounts/"+accountHarness+"/"+target.ID, v1alpha1.AccountLabel{Label: label}).status, name)
	}
	assert.Equal(t, http.StatusNotFound, putJSON(t, "/accounts/"+accountHarness+"/no-such-account", v1alpha1.AccountLabel{Label: "x"}).status)
}

// accountsRefuseWhatStays holds ACCT-4's refusals: the engine's own login stays, and an account the
// place does not hold is not found. The removal itself changes the place's accounts for the tests after
// it, and is held by the daemon's own tests.
func accountsRefuseWhatStays(t *testing.T, _ []v1alpha1.Account) {
	assert.Equal(t, http.StatusBadRequest, api(t, http.MethodDelete, "/accounts/"+accountHarness+"/default", nil).status)
	assert.Equal(t, http.StatusNotFound, api(t, http.MethodDelete, "/accounts/"+accountHarness+"/no-such-account", nil).status)
	// Control: the default account is still listed.
	var list v1alpha1.List[v1alpha1.Account]
	api(t, http.MethodGet, "/accounts/"+accountHarness, nil).unmarshal(t, &list)
	assert.Contains(t, idsOf(list.Items), "default")
}

// accountsRefuseASession holds ACCT-5's refusals on every login the place keeps: a session that names
// an account the harness does not keep, or one the place does not hold, or a body that is no JSON, is
// refused, and the refusal starts no session. A session that signs an account in needs the engine's own
// sign-in and is held by the daemon's own tests.
func accountsRefuseASession(t *testing.T, _ []v1alpha1.Account) {
	logins := loginList(t)
	require.NotEmpty(t, logins)
	for _, l := range logins {
		path := "/logins/" + l.Harness + "/session"
		before := loginOf(t, l.Harness).Session
		kept := api(t, http.MethodGet, "/accounts/"+l.Harness, nil).status == http.StatusOK
		unknown, _ := json.Marshal(v1alpha1.LoginSessionStart{Account: "no-such-account"})
		got := api(t, http.MethodPost, path, unknown)
		if kept {
			assert.Equal(t, http.StatusNotFound, got.status, l.Harness+" an account the place does not hold")
			assert.Equal(t, http.StatusBadRequest, api(t, http.MethodPost, path, []byte("{not json")).status, l.Harness+" a body that is no JSON")
		} else {
			assert.Equal(t, http.StatusNotFound, got.status, l.Harness+" keeps no accounts")
		}
		// Control: the refusal started no session.
		assert.Equal(t, before, loginOf(t, l.Harness).Session, l.Harness)
	}
}
