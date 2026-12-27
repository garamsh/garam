package session_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// native is an app registered with the issuer as its native client.
var native = session.App{SignIn: "sign in again here", Client: issuertest.Client}

// nativeSession is a session of native with issuer, kept in a file of
// the test's own.
func nativeSession(t *testing.T, issuer http.Handler) (*session.Session, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(issuer)
	t.Cleanup(srv.Close)
	return session.New(native, srv.URL, filepath.Join(t.TempDir(), "credentials"), srv.Client()), srv
}

// authorizationParams is the query of a's authorization request.
func authorizationParams(t *testing.T, a *session.Authorization) url.Values {
	t.Helper()
	u, err := url.Parse(a.URL)
	require.NoError(t, err)
	return u.Query()
}

// callbackWith is a's redirect URI carrying params.
func callbackWith(t *testing.T, a *session.Authorization, params url.Values) string {
	t.Helper()
	return authorizationParams(t, a).Get("redirect_uri") + "?" + params.Encode()
}

func TestAuthorize_SignsInThroughTheBrowserAndRefreshesAtTheIssuer(t *testing.T) {
	issuer := issuertest.New()
	s, srv := nativeSession(t, issuer)

	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	params := authorizationParams(t, a)
	redirect, err := url.Parse(params.Get("redirect_uri"))
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1", redirect.Hostname(), "the redirect URI is a loopback IP literal, never localhost")
	assert.Equal(t, "/callback", redirect.Path)
	assert.Equal(t, "S256", params.Get("code_challenge_method"))
	assert.Equal(t, issuertest.Client, params.Get("client_id"))

	status, err := issuertest.Approve(srv.Client(), a.URL)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	require.NoError(t, s.Complete(bounded(t), a))

	bearer, err := s.Bearer(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "access-1", bearer)
	assert.Zero(t, issuer.Refreshes)

	later := time.Now().Add(2 * time.Hour)
	s.Now = func() time.Time { return later }
	issuer.Now = s.Now
	bearer, err = s.Bearer(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "access-2", bearer, "a lapsed access token is refreshed at the issuer")
	assert.Equal(t, 1, issuer.Refreshes)
}

func TestAuthorize_ListensForOneAnswerOnly(t *testing.T) {
	s, srv := nativeSession(t, issuertest.New())
	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), a.URL)
	require.NoError(t, err)
	require.NoError(t, s.Complete(bounded(t), a))

	_, err = http.Get(callbackWith(t, a, url.Values{"state": {authorizationParams(t, a).Get("state")}, "code": {"again"}}))

	var refused *net.OpError
	assert.ErrorAs(t, err, &refused, "the listener closed once it took a code")
}

func TestAuthorize_RefusesAnotherStateOrPathAndWaitsOn(t *testing.T) {
	s, srv := nativeSession(t, issuertest.New())
	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	state := authorizationParams(t, a).Get("state")

	wrongState, err := http.Get(callbackWith(t, a, url.Values{"state": {"not-" + state}, "code": {"stolen"}}))
	require.NoError(t, err)
	_ = wrongState.Body.Close()
	assert.Equal(t, http.StatusBadRequest, wrongState.StatusCode)

	redirect, err := url.Parse(authorizationParams(t, a).Get("redirect_uri"))
	require.NoError(t, err)
	redirect.Path = "/elsewhere"
	redirect.RawQuery = url.Values{"state": {state}, "code": {"stolen"}}.Encode()
	wrongPath, err := http.Get(redirect.String())
	require.NoError(t, err)
	_ = wrongPath.Body.Close()
	assert.Equal(t, http.StatusNotFound, wrongPath.StatusCode)

	// Control: the listener still takes this sign-in's own answer.
	status, err := issuertest.Approve(srv.Client(), a.URL)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	require.NoError(t, s.Complete(bounded(t), a))
	assert.True(t, signedIn(t, s))
}

func TestAuthorize_RefusesAnAnswerFromAnotherIssuer(t *testing.T) {
	s, _ := nativeSession(t, issuertest.New())
	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	state := authorizationParams(t, a).Get("state")

	resp, err := http.Get(callbackWith(t, a, url.Values{"state": {state}, "code": {"c"}, "iss": {"https://evil.example/api"}}))
	require.NoError(t, err)
	_ = resp.Body.Close()

	err = s.Complete(bounded(t), a)
	assert.True(t, errorx.IsKind(err, errorx.KindPermissionDenied), "got %v", err)
	assert.False(t, signedIn(t, s))
}

func TestAuthorize_RefusesAnIDTokenThatDoesNotHold(t *testing.T) {
	foreign, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	for name, tamper := range map[string]func(*issuertest.Issuer){
		"another sign-in's nonce": func(i *issuertest.Issuer) {
			i.IDClaims = func(c map[string]any) { c["nonce"] = "replayed" }
		},
		"another client's audience": func(i *issuertest.Issuer) {
			i.IDClaims = func(c map[string]any) { c["aud"] = "console" }
		},
		"another issuer": func(i *issuertest.Issuer) {
			i.IDClaims = func(c map[string]any) { c["iss"] = "https://evil.example/api" }
		},
		"lapsed": func(i *issuertest.Issuer) {
			i.IDClaims = func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }
		},
		"a key the set does not publish": func(i *issuertest.Issuer) { i.SignWith = foreign },
	} {
		t.Run(name, func(t *testing.T) {
			issuer := issuertest.New()
			tamper(issuer)
			s, srv := nativeSession(t, issuer)
			a, err := s.Authorize(t.Context())
			require.NoError(t, err)
			_, err = issuertest.Approve(srv.Client(), a.URL)
			require.NoError(t, err)

			err = s.Complete(bounded(t), a)

			assert.True(t, errorx.IsKind(err, errorx.KindPermissionDenied), "got %v", err)
			assert.False(t, signedIn(t, s))
		})
	}
}

func TestAuthorize_RefusesAnIssuerNamingItselfOtherwise(t *testing.T) {
	issuer := issuertest.New()
	s, _ := nativeSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/.well-known/openid-configuration" {
			issuer.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		issuer.ServeHTTP(rec, r)
		var doc map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &doc)
		doc["issuer"] = "https://evil.example/api"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(doc)
	}))

	_, err := s.Authorize(t.Context())

	assert.True(t, errorx.IsKind(err, errorx.KindFailedPrecondition), "got %v", err)
}

func TestAuthorize_ClosesWhenTheBrowserDoesNotComeBack(t *testing.T) {
	s, _ := nativeSession(t, issuertest.New())
	s.SignInWait = 50 * time.Millisecond
	a, err := s.Authorize(t.Context())
	require.NoError(t, err)

	err = s.Complete(bounded(t), a)

	assert.True(t, errorx.IsKind(err, errorx.KindDeadlineExceeded), "got %v", err)
	_, err = http.Get(callbackWith(t, a, url.Values{"state": {authorizationParams(t, a).Get("state")}, "code": {"late"}}))
	var refused *net.OpError
	assert.ErrorAs(t, err, &refused, "the listener closed when the wait lapsed")
}

func TestBearer_ARefusedClientRefreshIsSignedOut(t *testing.T) {
	issuer := issuertest.New()
	s, srv := nativeSession(t, issuer)
	a, err := s.Authorize(t.Context())
	require.NoError(t, err)
	_, err = issuertest.Approve(srv.Client(), a.URL)
	require.NoError(t, err)
	require.NoError(t, s.Complete(bounded(t), a))
	later := time.Now().Add(2 * time.Hour)
	s.Now = func() time.Time { return later }
	issuer.Now = s.Now
	issuer.Revoke()

	_, err = s.Bearer(t.Context())

	assert.True(t, errorx.IsKind(err, errorx.KindUnauthenticated), "got %v", err)
}

// signedIn reports whether s's file holds a session.
func signedIn(t *testing.T, s *session.Session) bool {
	t.Helper()
	var held bool
	require.NoError(t, s.Store.Update(func(f *session.File) (bool, error) {
		held = f.Endpoints[s.Endpoint].SignedIn(time.Now())
		return false, nil
	}))
	return held
}

// bounded is the test's context, ended after ten seconds so a sign-in
// the browser never finishes fails the test rather than hanging it.
func bounded(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// A sign-in for one person keeps nothing of another's, and theirs ends
// the session that was there.
func TestCompleteAs_KeepsThatPersonsSignInAlone(t *testing.T) {
	issuer := issuertest.New()
	loggedOut := 0
	s, srv := nativeSession(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/auth/logout" {
			loggedOut++
			w.WriteHeader(http.StatusNoContent)
			return
		}
		issuer.ServeHTTP(w, r)
	}))
	signIn := func(person string) error {
		a, err := s.AuthorizeAgain(t.Context())
		require.NoError(t, err)
		_, err = issuertest.Approve(srv.Client(), a.URL)
		require.NoError(t, err)
		return s.CompleteAs(bounded(t), a, person)
	}
	require.NoError(t, signIn(issuertest.Subject))
	first, err := s.Bearer(t.Context())
	require.NoError(t, err)

	require.ErrorIs(t, signIn("grn:user/eve"), session.ErrOtherPerson)
	still, err := s.Bearer(t.Context())
	require.NoError(t, err)
	assert.Equal(t, first, still)
	assert.Zero(t, loggedOut)

	require.NoError(t, signIn(issuertest.Subject))
	next, err := s.Bearer(t.Context())
	require.NoError(t, err)
	assert.NotEqual(t, first, next)
	assert.Equal(t, 1, loggedOut)
	person := func() string {
		who, err := s.Person()
		require.NoError(t, err)
		return who
	}
	assert.Equal(t, issuertest.Subject, person(), "kept, so that no issuer is asked")
	_, err = s.Logout(t.Context())
	require.NoError(t, err)
	assert.Empty(t, person())
}
