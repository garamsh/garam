//go:build conformance

package server

import (
	"encoding/json"
	"net/http"
	"path"
	"slices"
	"testing"
	"time"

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

// since0280 is since0100 for a test of release 0.28.0.
func since0280(test func(t *testing.T, held []v1alpha1.Account)) func(*testing.T) {
	return sinceAccounts(28, "0.28.0", test)
}

// since0310 is since0100 for a test of release 0.31.0.
func since0310(test func(t *testing.T, held []v1alpha1.Account)) func(*testing.T) {
	return sinceAccounts(31, "0.31.0", test)
}

// since0340 is since0100 for a test of release 0.34.0.
func since0340(test func(t *testing.T, held []v1alpha1.Account)) func(*testing.T) {
	return sinceAccounts(34, "0.34.0", test)
}

// since0440 is since0100 for a test of release 0.44.0.
func since0440(test func(t *testing.T, held []v1alpha1.Account)) func(*testing.T) {
	return sinceAccounts(44, "0.44.0", test)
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
		assert.Contains(t, []string{"ready", "resting", "expired", "missing"}, a.State)
	}
	// Control: a harness the place keeps no accounts for is refused.
	assert.Equal(t, http.StatusNotFound, api(t, http.MethodGet, "/accounts/no-such-harness", nil).status)
}

// accountsSayWhoWaits holds ACCT-6: an account that a sign-in is asked for is no usable one, and each Bot
// that waits for it is one the place holds.
func accountsSayWhoWaits(t *testing.T, held []v1alpha1.Account) {
	for _, a := range held {
		if a.SignIn == "" {
			assert.Empty(t, a.WaitingBots, a.ID)
			continue
		}
		assert.Contains(t, []string{v1alpha1.SignInNeeded, v1alpha1.SignInMayBeNeeded}, a.SignIn)
		assert.Contains(t, []string{"expired", "missing"}, a.State)
		assert.True(t, slices.IsSorted(a.WaitingBots))
		for _, name := range a.WaitingBots {
			assert.Equal(t, http.StatusOK, api(t, http.MethodGet, "/objects/Bot/"+name, nil).status, name)
		}
	}
}

// accountsListChanges holds ACCT-7: the changes come the oldest first, each of a known kind.
func accountsListChanges(t *testing.T, _ []v1alpha1.Account) {
	got := api(t, http.MethodGet, "/accounts/"+accountHarness+"/changes", nil)
	require.Equal(t, http.StatusOK, got.status, got.raw)
	var list v1alpha1.List[v1alpha1.LoginChange]
	got.unmarshal(t, &list)
	require.NotNil(t, list.Items)
	assert.LessOrEqual(t, len(list.Items), 500)
	for i, c := range list.Items {
		assert.NotEmpty(t, c.Account)
		assert.Contains(t, []string{v1alpha1.LoginChangeSignedIn, v1alpha1.LoginChangeRenewed, v1alpha1.LoginChangeGone, v1alpha1.LoginChangeReplaced}, c.Change)
		assert.False(t, c.At.IsZero())
		assert.False(t, c.Since != nil && c.Since.After(c.At))
		assert.False(t, i > 0 && c.At.Before(list.Items[i-1].At), "the oldest first")
	}
	assert.Equal(t, http.StatusNotFound, api(t, http.MethodGet, "/accounts/no-such-harness/changes", nil).status)
}

// accountsListLeftRecords holds ACCT-8: each folder is named by its whole path and says what stayed.
func accountsListLeftRecords(t *testing.T, _ []v1alpha1.Account) {
	got := api(t, http.MethodGet, "/accounts/"+accountHarness+"/records", nil)
	require.Equal(t, http.StatusOK, got.status, got.raw)
	var list v1alpha1.List[v1alpha1.LeftRecords]
	got.unmarshal(t, &list)
	require.NotNil(t, list.Items)
	for _, r := range list.Items {
		assert.True(t, path.IsAbs(r.Folder), r.Folder)
		assert.True(t, r.Unknown > 0 || r.Unread > 0 || r.LeftBehind || r.EngineNotes || len(r.NotCopied) > 0, r.Folder)
	}
	assert.Equal(t, http.StatusNotFound, api(t, http.MethodGet, "/accounts/no-such-harness/records", nil).status)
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

// inUseOf are the accounts of the list that are in use.
func inUseOf(list []v1alpha1.Account) []string {
	return idsOf(slices.DeleteFunc(slices.Clone(list), func(a v1alpha1.Account) bool { return !a.InUse }))
}

// accountsHaveOneInUse holds ACCT-10.
func accountsHaveOneInUse(t *testing.T, held []v1alpha1.Account) {
	before := inUseOf(held)
	require.Len(t, before, 1)
	use := "/accounts/" + accountHarness + "/in-use"
	t.Cleanup(func() { putJSON(t, use, v1alpha1.AccountInUse{Account: before[0]}) })
	for _, a := range held {
		got := putJSON(t, use, v1alpha1.AccountInUse{Account: a.ID})
		if a.State == v1alpha1.AccountMissing || a.State == "expired" || a.Kind != "subscription" {
			assert.Equal(t, http.StatusBadRequest, got.status, a.ID)
			continue
		}
		require.Equal(t, http.StatusOK, got.status, got.raw)
		var list v1alpha1.List[v1alpha1.Account]
		got.unmarshal(t, &list)
		assert.Equal(t, []string{a.ID}, inUseOf(list.Items))
		var bots []string
		for _, one := range list.Items {
			assert.True(t, slices.IsSorted(one.Bots))
			bots = append(bots, one.Bots...)
		}
		assert.Len(t, slices.Compact(slices.Sorted(slices.Values(bots))), len(bots), "a Bot runs on one account")
		before := inUseOf(list.Items)
		assert.Equal(t, http.StatusNotFound, putJSON(t, use, v1alpha1.AccountInUse{Account: "no-such-account"}).status)
		api(t, http.MethodGet, "/accounts/"+accountHarness, nil).unmarshal(t, &list)
		assert.Equal(t, before, inUseOf(list.Items), "a refused choice changes none")
	}
	assert.Equal(t, http.StatusNotFound, putJSON(t, "/accounts/no-such-harness/in-use", v1alpha1.AccountInUse{Account: before[0]}).status)
}

// accountsSwitchWhereThePersonSays holds ACCT-11.
func accountsSwitchWhereThePersonSays(t *testing.T, _ []v1alpha1.Account) {
	const path = "/account-switching"
	read := func() v1alpha1.AccountSwitching {
		var s v1alpha1.AccountSwitching
		got := api(t, http.MethodGet, path, nil)
		require.Equal(t, http.StatusOK, got.status, got.raw)
		got.unmarshal(t, &s)
		return s
	}
	before := read()
	t.Cleanup(func() {
		putJSON(t, path, v1alpha1.AccountSwitchingWrite{Claude: new(before.Claude == v1alpha1.ClaudeOn), Codex: &before.Codex})
	})
	put := func(w v1alpha1.AccountSwitchingWrite) {
		got := putJSON(t, path, w)
		require.Equal(t, http.StatusOK, got.status, got.raw)
	}
	for _, auto := range []bool{true, false} {
		put(v1alpha1.AccountSwitchingWrite{Auto: &auto})
		assert.Equal(t, auto, read().Auto)
		assert.Equal(t, auto, read().Codex)
	}
	put(v1alpha1.AccountSwitchingWrite{Claude: new(true)})
	assert.Equal(t, v1alpha1.ClaudeOn, read().Claude)
	assert.False(t, read().Codex, "one engine's switch is its own")
	put(v1alpha1.AccountSwitchingWrite{Claude: new(false), IfUnset: true})
	assert.Equal(t, v1alpha1.ClaudeOn, read().Claude, "what is set is not set again")
	assert.Equal(t, http.StatusBadRequest, putJSON(t, path, map[string]any{}).status)
	assert.Equal(t, v1alpha1.ClaudeOn, read().Claude, "a refused body changes nothing")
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

// accountsSayTheirUsage holds ACCT-9: each window once, a percent of 0 to 100, when the engine said so,
// and no window that began anew since.
func accountsSayTheirUsage(t *testing.T, held []v1alpha1.Account) {
	for _, a := range held {
		assert.LessOrEqual(t, len(a.Usage), v1alpha1.MaxUsageLimits, a.ID)
		seen := map[string]bool{}
		for _, u := range a.Usage {
			assert.NotEmpty(t, u.Window, a.ID)
			assert.False(t, seen[u.Window], "%s names %s twice", a.ID, u.Window)
			seen[u.Window] = true
			assert.True(t, u.Percent != nil || u.Limited, "%s says nothing of %s", a.ID, u.Window)
			if u.Percent != nil {
				assert.GreaterOrEqual(t, *u.Percent, 0.0, a.ID)
				assert.LessOrEqual(t, *u.Percent, 100.0, a.ID)
			}
			assert.False(t, u.AsOf.IsZero(), a.ID)
			if u.ResetsAt != nil {
				assert.True(t, u.ResetsAt.After(time.Now()), "%s: %s began anew", a.ID, u.Window)
			}
		}
	}
}
