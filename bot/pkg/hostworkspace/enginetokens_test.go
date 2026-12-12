package hostworkspace

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

var testNow = time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

// token is an unsigned JWT with the claims, as the tests' stand-in for an issuer's.
func token(claims map[string]any) string {
	enc := base64.RawURLEncoding.EncodeToString
	raw, _ := json.Marshal(claims)
	return enc([]byte(`{"alg":"none"}`)) + "." + enc(raw) + "." + enc([]byte("sig"))
}

// idTokenOf is an id token of the account sub issued to the client, ending at exp.
func idTokenOf(sub string, exp time.Time) string {
	return token(map[string]any{"iss": "https://auth.example", "sub": sub, "aud": []string{"client-1"}, "exp": exp.Unix()})
}

// issuer is a stand-in token endpoint that answers every refresh with the grant, and the requests
// it saw.
type issuer struct {
	*httptest.Server
	calls atomic.Int32
	last  atomic.Value // the last request's JSON body
}

func newIssuer(t *testing.T, status int, grant map[string]any) *issuer {
	t.Helper()
	i := &issuer{}
	i.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i.calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		i.last.Store(string(raw))
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(grant)
	}))
	t.Cleanup(i.Close)
	return i
}

func (i *issuer) refresher() *refresher {
	return &refresher{client: i.Client(), endpoint: i.URL, now: func() time.Time { return testNow }}
}

// codexLogin is a Codex auth.json whose tokens end at exp, for the account sub.
func codexLogin(sub, refresh string, exp time.Time) string {
	b, _ := json.Marshal(map[string]any{
		"OPENAI_API_KEY": nil,
		"tokens": map[string]any{
			"id_token":      idTokenOf(sub, exp),
			"access_token":  token(map[string]any{"sub": sub, "exp": exp.Unix()}),
			"refresh_token": refresh,
			"account_id":    "owner",
		},
	})
	return string(b)
}

func soon() time.Time { return testNow.Add(5 * time.Minute) }
func late() time.Time { return testNow.Add(48 * time.Hour) }

func TestRenewCodex_ExchangesTheRefreshTokenAndKeepsTheRest(t *testing.T) {
	iss := newIssuer(t, 200, map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "access-2", "refresh_token": "refresh-2"})
	out, changed, err := renewCodex(context.Background(), iss.refresher(), []byte(codexLogin("owner", "refresh-1", soon())))
	require.NoError(t, err)
	require.True(t, changed)

	var sent map[string]string
	require.NoError(t, json.Unmarshal([]byte(iss.last.Load().(string)), &sent))
	assert.Equal(t, "refresh_token", sent["grant_type"])
	assert.Equal(t, "refresh-1", sent["refresh_token"])
	assert.Equal(t, "client-1", sent["client_id"], "the client is the one the id token was issued to")

	var got map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(out, &got))
	assert.Contains(t, got, "OPENAI_API_KEY", "what the daemon does not read stays")
	assert.Equal(t, `"`+testNow.Format(time.RFC3339)+`"`, string(got["last_refresh"]))
	tokens := object{}
	require.NoError(t, json.Unmarshal(got["tokens"], &tokens))
	assert.Equal(t, "refresh-2", tokens.str("refresh_token"), "a rotated refresh token is kept")
	assert.Equal(t, "access-2", tokens.str("access_token"))
	assert.Equal(t, "owner", tokens.str("account_id"))
}

func TestRenewCodex_AsksTheIssuerForNothingWhileTheTokenLasts(t *testing.T) {
	iss := newIssuer(t, 200, map[string]any{})
	raw := codexLogin("owner", "refresh-1", late())
	out, changed, err := renewCodex(context.Background(), iss.refresher(), []byte(raw))
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, raw, string(out))
	assert.Zero(t, iss.calls.Load())

	// A login of an API key holds no refresh token and nothing to renew.
	_, changed, err = renewCodex(context.Background(), iss.refresher(), []byte(`{"OPENAI_API_KEY":"sk-x"}`))
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Zero(t, iss.calls.Load())
}

func TestRenewCodex_KeepsTheRefreshTokenWhereTheIssuerRotatesNone(t *testing.T) {
	iss := newIssuer(t, 200, map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "access-2"})
	out, _, err := renewCodex(context.Background(), iss.refresher(), []byte(codexLogin("owner", "refresh-1", soon())))
	require.NoError(t, err)
	assert.Contains(t, string(out), `"refresh_token":"refresh-1"`)
}

func TestRenewCodex_RefusesWhatTheIssuerAnswersWrongWithoutRepeatingIt(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		grant  map[string]any
	}{
		"a refusal":         {400, map[string]any{"error": "secret-detail-of-the-issuer"}},
		"no access token":   {200, map[string]any{"id_token": "x"}},
		"no id token":       {200, map[string]any{"access_token": "a"}},
		"an unreadable one": {200, nil},
	} {
		t.Run(name, func(t *testing.T) {
			iss := newIssuer(t, tc.status, tc.grant)
			_, _, err := renewCodex(context.Background(), iss.refresher(), []byte(codexLogin("owner", "refresh-1", soon())))
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "secret-detail-of-the-issuer")
			assert.NotContains(t, err.Error(), "refresh-1", "no error carries a token")
		})
	}
}

func TestExchange_FollowsNoRedirect(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) }))
	t.Cleanup(other.Close)
	first := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	t.Cleanup(first.Close)
	r := &refresher{client: &http.Client{CheckRedirect: defaultRefresher.client.CheckRedirect}, endpoint: first.URL, now: time.Now}

	_, err := r.exchange(context.Background(), "client-1", "refresh-1")
	require.Error(t, err)
	assert.Zero(t, elsewhere.Load(), "the refresh token is sent to the one address")
}

func TestStripCodex_EmptiesTheRefreshTokenAndNothingElse(t *testing.T) {
	out, err := stripCodex([]byte(codexLogin("owner", "refresh-1", late())))
	require.NoError(t, err)
	assert.NotContains(t, string(out), "refresh-1")
	assert.Contains(t, string(out), `"refresh_token":""`)
	assert.Contains(t, string(out), "access_token")
	assert.Contains(t, string(out), "OPENAI_API_KEY")
}

// opencodeLogin is `opencode auth export` for an OpenAI OAuth entry and an API key.
func opencodeLogin(sub, refresh string, exp time.Time, millis bool) string {
	expires := exp.Unix()
	if millis {
		expires = exp.UnixMilli()
	}
	b, _ := json.Marshal([]map[string]any{
		{"id": "c1", "integrationID": "openai", "label": "me", "active": true, "value": map[string]any{
			"type": "oauth", "methodID": "chatgpt-headless", "refresh": refresh, "expires": expires,
			"access": token(map[string]any{"iss": "https://auth.example", "sub": sub, "client_id": "client-9", "exp": exp.Unix()}),
		}},
		{"id": "c2", "integrationID": "other", "value": map[string]any{"type": "key", "methodID": "key", "key": "sk-keep"}},
	})
	return string(b)
}

func TestRenewOpencode_RenewsTheOpenAIEntryInItsOwnUnit(t *testing.T) {
	for name, millis := range map[string]bool{"milliseconds": true, "seconds": false} {
		t.Run(name, func(t *testing.T) {
			next := token(map[string]any{"iss": "https://auth.example", "sub": "owner", "exp": late().Unix()})
			iss := newIssuer(t, 200, map[string]any{"access_token": next, "refresh_token": "refresh-2"})
			out, changed, err := renewOpencode(context.Background(), iss.refresher(), []byte(opencodeLogin("owner", "refresh-1", soon(), millis)))
			require.NoError(t, err)
			require.True(t, changed)

			var sent map[string]string
			require.NoError(t, json.Unmarshal([]byte(iss.last.Load().(string)), &sent))
			assert.Equal(t, "client-9", sent["client_id"])

			var got []struct {
				Value struct {
					Access  string `json:"access"`
					Refresh string `json:"refresh"`
					Expires int64  `json:"expires"`
					Key     string `json:"key"`
				} `json:"value"`
			}
			require.NoError(t, json.Unmarshal(out, &got))
			assert.Equal(t, next, got[0].Value.Access)
			assert.Equal(t, "refresh-2", got[0].Value.Refresh)
			want := late().Unix()
			if millis {
				want = late().UnixMilli()
			}
			assert.Equal(t, want, got[0].Value.Expires)
			assert.Equal(t, "sk-keep", got[1].Value.Key, "a key is untouched")
		})
	}
}

func TestRenewOpencode_LeavesAnEntryThatLastsOrIsNotOpenAIs(t *testing.T) {
	iss := newIssuer(t, 200, map[string]any{})
	raw := opencodeLogin("owner", "refresh-1", late(), true)
	out, changed, err := renewOpencode(context.Background(), iss.refresher(), []byte(raw))
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, raw, string(out))
	assert.Zero(t, iss.calls.Load())
}

func TestStripOpencode_EmptiesEveryOAuthRefreshTokenAndKeepsKeys(t *testing.T) {
	out, err := stripOpencode([]byte(opencodeLogin("owner", "refresh-1", late(), true)))
	require.NoError(t, err)
	assert.NotContains(t, string(out), "refresh-1")
	assert.Contains(t, string(out), `"refresh":""`)
	assert.Contains(t, string(out), "sk-keep")
}

func TestRenewStore_WritesTheAnswerOfTheRecordedAccountOnly(t *testing.T) {
	l := aStore(t, codexLogin("owner", "refresh-1", soon()))
	grant := map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "access-2", "refresh_token": "refresh-2"}
	iss := newIssuer(t, 200, grant)

	changed, err := renewStore(context.Background(), iss.refresher(), l)
	require.NoError(t, err)
	require.True(t, changed)
	assert.Contains(t, readFile(t, filepath.Join(l.Store, "auth.json")), "refresh-2")
	assert.NotEmpty(t, readFile(t, filepath.Join(l.Store, accountFile)), "the record stays")
	info, err := os.Stat(filepath.Join(l.Store, "auth.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	assert.NoDirExists(t, l.Store+".renew")
}

func TestRenewStore_RefusesARefreshTokenThatBelongsToAnotherAccount(t *testing.T) {
	// A bot kept the owner's id token and access token and put a refresh token of its own account
	// in its copy. Were that written back, the issuer would answer for the other account.
	before := codexLogin("owner", "swapped-in", soon())
	l := aStore(t, before)
	iss := newIssuer(t, 200, map[string]any{"id_token": idTokenOf("attacker", late()), "access_token": "access-evil", "refresh_token": "refresh-evil"})

	changed, err := renewStore(context.Background(), iss.refresher(), l)
	require.ErrorIs(t, err, ErrAccountChanged)
	assert.False(t, changed)
	assert.Equal(t, before, readFile(t, filepath.Join(l.Store, "auth.json")), "the store is as it was")
	assert.NoDirExists(t, l.Store+".renew")
}

func TestRenewStore_RefusesAStoreThatRecordsNoAccount(t *testing.T) {
	l := aStore(t, codexLogin("owner", "refresh-1", soon()))
	require.NoError(t, os.Remove(filepath.Join(l.Store, accountFile)))
	iss := newIssuer(t, 200, map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "a"})
	_, err := renewStore(context.Background(), iss.refresher(), l)
	require.ErrorIs(t, err, ErrAccountChanged)
}

func TestRenewStore_LeavesTheStoreAloneWhereNothingIsDue(t *testing.T) {
	l := aStore(t, codexLogin("owner", "refresh-1", late()))
	before, err := os.Stat(l.Store)
	require.NoError(t, err)
	changed, err := renewStore(context.Background(), newIssuer(t, 200, nil).refresher(), l)
	require.NoError(t, err)
	assert.False(t, changed)
	after, _ := os.Stat(l.Store)
	assert.True(t, os.SameFile(before, after))
}

func TestEngineLogin_RefusesAHarnessTheDaemonCannotRenew(t *testing.T) {
	l := aStore(t, codexAuth)
	l.Harness = "antigravity"
	assert.Error(t, l.valid())
	l.Harness = "codex"
	l.Account = nil
	assert.Error(t, l.valid(), "a login that proves no account is not copied")
}

func TestProvider_RenewalReachesTheCopyOfARunningWorkspaceAndStopsAtItsEnd(t *testing.T) {
	l := aStore(t, codexLogin("owner", "refresh-1", soon()))
	iss := newIssuer(t, 200, map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "access-2", "refresh_token": "refresh-2"})
	old := defaultRefresher
	defaultRefresher = iss.refresher()
	t.Cleanup(func() { defaultRefresher = old })
	p := &Provider{log: slog.New(slog.DiscardHandler), copies: map[v1alpha1.Name]liveCopy{}, cfg: Config{Engines: map[string]Engine{"codex": {Login: l}}}}
	data := t.TempDir()

	// Starting renews the store first, so the copy holds the renewed access token.
	require.NoError(t, p.seedWorkspace(context.Background(), "w1", nil, l, data))
	copyPath := filepath.Join(data, rel, "auth.json")
	assert.Contains(t, readFile(t, copyPath), "access-2")
	assert.NotContains(t, readFile(t, copyPath), "refresh-")

	// A later renewal of the store reaches the running workspace's copy.
	require.NoError(t, os.WriteFile(filepath.Join(l.Store, "auth.json"), []byte(codexLogin("owner", "refresh-2", soon())), 0o600))
	iss2 := newIssuer(t, 200, map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "access-3", "refresh_token": "refresh-3"})
	defaultRefresher = iss2.refresher()
	p.renewAll(context.Background())
	assert.Contains(t, readFile(t, copyPath), "access-3")
	assert.NotContains(t, readFile(t, copyPath), "refresh-")

	// Once it ended, its folder is not written again.
	p.releaseWorkspace("w1")
	require.NoError(t, os.WriteFile(filepath.Join(l.Store, "auth.json"), []byte(codexLogin("owner", "refresh-3", soon())), 0o600))
	iss3 := newIssuer(t, 200, map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "access-4"})
	defaultRefresher = iss3.refresher()
	p.renewAll(context.Background())
	assert.Contains(t, readFile(t, copyPath), "access-3")
}

func TestRenewStore_HoldsNoStoreLockWhileTheIssuerIsAsked(t *testing.T) {
	l := aStore(t, codexLogin("owner", "refresh-1", soon()))
	inside, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(inside)
		<-release
		_ = json.NewEncoder(w).Encode(map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "a2", "refresh_token": "refresh-2"})
	}))
	t.Cleanup(srv.Close)
	r := &refresher{client: srv.Client(), endpoint: srv.URL, now: func() time.Time { return testNow }}
	done := make(chan error, 1)
	go func() { _, err := renewStore(context.Background(), r, l); done <- err }()
	<-inside

	locked := make(chan struct{})
	go func() { storeMu.Lock(); close(locked); storeMu.Unlock() }()
	select {
	case <-locked:
	case <-time.After(5 * time.Second):
		t.Fatal("storeMu is held across the exchange")
	}
	close(release)
	require.NoError(t, <-done)
	assert.Contains(t, readFile(t, filepath.Join(l.Store, "auth.json")), "refresh-2")
}

func TestRenewStore_DiscardsAnAnswerForALoginAnImportReplacedMeanwhile(t *testing.T) {
	l := aStore(t, codexLogin("owner", "refresh-1", soon()))
	inside, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(inside)
		<-release
		_ = json.NewEncoder(w).Encode(map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "a2", "refresh_token": "refresh-2"})
	}))
	t.Cleanup(srv.Close)
	r := &refresher{client: srv.Client(), endpoint: srv.URL, now: func() time.Time { return testNow }}
	done := make(chan error, 1)
	var changed bool
	go func() { var err error; changed, err = renewStore(context.Background(), r, l); done <- err }()
	<-inside
	replacement := codexLogin("owner", "refresh-imported", late())
	storeMu.Lock()
	require.NoError(t, os.WriteFile(filepath.Join(l.Store, "auth.json"), []byte(replacement), 0o600))
	storeMu.Unlock()
	close(release)
	require.NoError(t, <-done)
	assert.False(t, changed)
	assert.Equal(t, replacement, readFile(t, filepath.Join(l.Store, "auth.json")))
}

func TestRenewStore_KeepsARotatedRefreshTokenItCouldNotInstallAndInstallsItNext(t *testing.T) {
	l := aStore(t, codexLogin("owner", "refresh-1", soon()))
	grant := map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "access-2", "refresh_token": "refresh-2"}
	iss := newIssuer(t, 200, grant)
	// A file where the swap puts the old store aside makes the swap fail after the exchange.
	require.NoError(t, os.MkdirAll(filepath.Join(l.Store+".old", "x"), 0o700))
	require.NoError(t, os.Chmod(l.Store+".old", 0o500))
	t.Cleanup(func() { _ = os.Chmod(l.Store+".old", 0o700) })
	if os.Geteuid() == 0 {
		t.Skip("a read-only folder stops nothing for root")
	}

	_, err := renewStore(context.Background(), iss.refresher(), l)
	require.ErrorIs(t, err, ErrRenewedNotKept)
	assert.Contains(t, readFile(t, filepath.Join(l.Store+".renew", "auth.json")), "refresh-2", "the rotated token is on disk")

	require.NoError(t, os.Chmod(l.Store+".old", 0o700))
	require.NoError(t, os.RemoveAll(l.Store+".old"))
	changed, err := renewStore(context.Background(), iss.refresher(), l)
	require.NoError(t, err)
	_ = changed
	assert.Contains(t, readFile(t, filepath.Join(l.Store, "auth.json")), "refresh-2")
	assert.NoDirExists(t, l.Store+".renew")
}

func TestRenewOpencode_KeepsAnOAuthEntryOfAnotherIntegrationAndOnlyStripsItsCopy(t *testing.T) {
	other := map[string]any{"id": "c3", "integrationID": "anthropic", "value": map[string]any{
		"type": "oauth", "refresh": "other-refresh", "expires": soon().Unix(),
		"access": token(map[string]any{"sub": "owner", "exp": soon().Unix()})}}
	entries, err := opencodeEntries([]byte(opencodeLogin("owner", "refresh-1", late(), false)))
	require.NoError(t, err)
	raw, _ := json.Marshal(append(entries, object{}))
	var all []map[string]any
	require.NoError(t, json.Unmarshal(raw, &all))
	all = append(all[:len(all)-1], other)
	raw, _ = json.Marshal(all)

	iss := newIssuer(t, 200, map[string]any{"access_token": "x"})
	out, changed, err := renewOpencode(context.Background(), iss.refresher(), raw)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Zero(t, iss.calls.Load(), "no other integration's refresh token is sent to OpenAI")
	assert.Contains(t, string(out), "other-refresh", "the store keeps the entry")
	stripped, err := stripOpencode(raw)
	require.NoError(t, err)
	assert.Contains(t, string(stripped), `"anthropic"`, "the workspace's copy keeps the entry")
	assert.NotContains(t, string(stripped), "other-refresh")
}

func TestDue_UsesTheLoginsRecordedEndWhereNoTokenSaysOne(t *testing.T) {
	r := &refresher{now: func() time.Time { return testNow }}
	opaque := "not-a-jwt"
	assert.False(t, r.due(testNow.Add(48*time.Hour), opaque), "an end the file records, far off")
	assert.True(t, r.due(testNow.Add(5*time.Minute), opaque), "an end the file records, near")
	assert.True(t, r.due(time.Time{}, opaque), "no end anywhere is renewed rather than guessed")
	assert.False(t, r.due(testNow.Add(5*time.Minute), idTokenOf("o", late())), "a token's own exp outranks the fallback")
}

func TestRenewCodex_ReadsAnOpaqueTokensEndFromLastRefresh(t *testing.T) {
	login := func(lastRefresh string) []byte {
		b, _ := json.Marshal(map[string]any{"last_refresh": lastRefresh, "tokens": map[string]any{
			"id_token": "opaque", "access_token": "opaque", "refresh_token": "r"}})
		return b
	}
	iss := newIssuer(t, 200, map[string]any{"id_token": idTokenOf("owner", late()), "access_token": "a2"})
	_, changed, err := renewCodex(context.Background(), iss.refresher(), login(testNow.Add(-time.Hour).Format(time.RFC3339)))
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Zero(t, iss.calls.Load(), "a login refreshed an hour ago is not asked about again")
}

// anAccount adds a second account folder to l, laid out as its store is, and answers its id.
func anAccount(t *testing.T, l *EngineLogin, sub string, exp time.Time) string {
	t.Helper()
	l.Accounts = filepath.Join(t.TempDir(), "accounts")
	dir := filepath.Join(l.Accounts, "acc2")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "auth.json"), []byte(codexLogin(sub, "refresh-acc2", exp)), 0o600))
	account, err := CodexAccount(dir)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, accountFile), []byte(account), 0o600))
	return "acc2"
}

func TestSeedWorkspace_UsesTheAccountChosenForItAndNoOther(t *testing.T) {
	l := aStore(t, codexLogin("owner", "refresh-1", late()))
	l.Harness = "codex"
	id := anAccount(t, l, "second", late())
	p := &Provider{log: slog.New(slog.DiscardHandler), copies: map[v1alpha1.Name]liveCopy{}}

	d1, d2 := t.TempDir(), t.TempDir()
	require.NoError(t, p.seedWorkspace(context.Background(), "w1", nil, l, d1))
	require.NoError(t, p.seedWorkspace(context.Background(), "w2", map[string]string{LabelAccount: id}, l, d2))
	assert.Contains(t, readFile(t, filepath.Join(d1, rel, "auth.json")), idTokenOf("owner", late()))
	assert.Contains(t, readFile(t, filepath.Join(d2, rel, "auth.json")), idTokenOf("second", late()))
	assert.NotContains(t, readFile(t, filepath.Join(d2, rel, "auth.json")), "refresh-acc2")

	for name, bad := range map[string]string{"a path": "../x", "a missing account": "nope", "a dot": ".."} {
		assert.Error(t, p.seedWorkspace(context.Background(), "w3", map[string]string{LabelAccount: bad}, l, t.TempDir()), name)
	}
}

func TestRenewAll_RenewsTheAccountsToo(t *testing.T) {
	l := aStore(t, codexLogin("owner", "refresh-1", late()))
	l.Harness = "codex"
	id := anAccount(t, l, "second", soon())
	iss := newIssuer(t, 200, map[string]any{"id_token": idTokenOf("second", late()), "access_token": "access-acc2", "refresh_token": "refresh-new"})
	old := defaultRefresher
	defaultRefresher = iss.refresher()
	t.Cleanup(func() { defaultRefresher = old })
	p := &Provider{log: slog.New(slog.DiscardHandler), copies: map[v1alpha1.Name]liveCopy{}, cfg: Config{Engines: map[string]Engine{"codex": {Login: l}}}}

	p.renewAll(context.Background())
	assert.Contains(t, readFile(t, filepath.Join(l.Accounts, id, "auth.json")), "refresh-new")
	assert.Equal(t, int32(1), iss.calls.Load(), "the store's own login lasts and is not renewed")
}

func TestSwitchAccount_ReseedsTheRunningWorkspacesOfTheBotAndNoOtherBotsAndRenewalFollows(t *testing.T) {
	l := aStore(t, codexLogin("owner", "refresh-1", late()))
	l.Harness = "codex"
	id := anAccount(t, l, "second", late())
	p := &Provider{log: slog.New(slog.DiscardHandler), copies: map[v1alpha1.Name]liveCopy{}}
	mine, other := t.TempDir(), t.TempDir()
	require.NoError(t, p.seedWorkspace(context.Background(), "w1", map[string]string{labelBotName: "bot-a"}, l, mine))
	require.NoError(t, p.seedWorkspace(context.Background(), "w2", map[string]string{labelBotName: "bot-b"}, l, other))

	n, err := p.SwitchAccount(context.Background(), "bot-a", id)
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.Contains(t, readFile(t, filepath.Join(mine, rel, "auth.json")), idTokenOf("second", late()))
	assert.Contains(t, readFile(t, filepath.Join(other, rel, "auth.json")), idTokenOf("owner", late()), "another Bot's workspace keeps its account")
	assert.Equal(t, filepath.Join(l.Accounts, id), p.copies["w1"].login.Store, "a renewal now follows the new account")

	_, err = p.SwitchAccount(context.Background(), "bot-a", "nope")
	assert.Error(t, err)
}
