package oauth_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/oauth"
)

const issuer = "https://mcp.notion.example"

// codeServer is a fake authorization server of a sign-in by a code: it
// registers a client and answers each ask for tokens with answer.
type codeServer struct {
	*httptest.Server

	mu         sync.Mutex
	registered map[string]any
	answer     map[string]any
	forms      []url.Values
	// echo has the token endpoint say back what it was sent.
	echo bool
}

func serveCode(t *testing.T) *codeServer {
	t.Helper()
	s := &codeServer{answer: map[string]any{
		"access_token": access, "refresh_token": refresh, "token_type": "bearer",
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /register", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&s.registered))
		w.WriteHeader(http.StatusCreated)
		write(w, map[string]any{"client_id": "registered-client"})
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		assert.NoError(t, r.ParseForm())
		s.forms = append(s.forms, r.PostForm)
		if s.echo {
			write(w, map[string]any{"error": "invalid_grant", "error_description": r.PostForm.Encode()})
			return
		}
		write(w, s.answer)
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func (s *codeServer) provider() connectors.Provider {
	return connectors.Provider{
		Key: "notion", Name: "Notion", ServerURL: issuer + "/mcp", Issuer: issuer,
		AuthorizeURL: issuer + "/authorize", RegisterURL: s.URL + "/register", TokenURL: s.URL + "/token",
		Scopes: []string{"default"},
	}
}

func (s *codeServer) asked() []url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.forms
}

// started is a sign-in waiting for the browser.
type started struct {
	device connectors.Device
	query  url.Values
}

func start(t *testing.T, s *codeServer) started {
	t.Helper()
	d, err := oauth.New().Start(t.Context(), s.provider())
	require.NoError(t, err)
	at, err := url.Parse(d.VerificationURI)
	require.NoError(t, err)
	assert.Equal(t, issuer+"/authorize", at.Scheme+"://"+at.Host+at.Path)
	return started{device: d, query: at.Query()}
}

// comeBack is the browser returning with query; it answers the status,
// or an error where nothing listens.
func (one started) comeBack(t *testing.T, query url.Values) (int, error) {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 5 * time.Second}
	resp, err := client.Get(one.query.Get("redirect_uri") + "?" + query.Encode())
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

func (one started) approved() url.Values {
	return url.Values{"state": {one.query.Get("state")}, "iss": {issuer}, "code": {"the-code"}}
}

func (one started) wait(ctx context.Context, s *codeServer) (connectors.Tokens, error) {
	return oauth.New().Wait(ctx, s.provider(), one.device)
}

// gone reports that nothing listens where the sign-in did.
func (one started) gone(t *testing.T) {
	t.Helper()
	_, err := one.comeBack(t, one.approved())
	assert.Error(t, err, "the listener still answers")
}

func TestCodeStart_RegistersAClientForAListenerOnTheLoopbackAddress(t *testing.T) {
	s := serveCode(t)
	before := time.Now()

	one := start(t, s)

	redirect, err := url.Parse(one.query.Get("redirect_uri"))
	require.NoError(t, err)
	assert.Equal(t, "http", redirect.Scheme)
	assert.Equal(t, "127.0.0.1", redirect.Hostname())
	assert.NotEmpty(t, redirect.Port())
	assert.Equal(t, []any{redirect.String()}, s.registered["redirect_uris"])
	assert.Equal(t, "none", s.registered["token_endpoint_auth_method"])
	assert.Equal(t, "registered-client", one.query.Get("client_id"))
	assert.Equal(t, "code", one.query.Get("response_type"))
	assert.Equal(t, "S256", one.query.Get("code_challenge_method"))
	assert.Equal(t, issuer+"/mcp", one.query.Get("resource"))
	assert.NotEmpty(t, one.query.Get("state"))
	assert.Empty(t, one.device.UserCode)
	assert.WithinDuration(t, before.Add(10*time.Minute), one.device.ExpiresAt, 5*time.Second)

	other := start(t, s)
	assert.NotEqual(t, one.query.Get("state"), other.query.Get("state"))
	assert.NotEqual(t, one.query.Get("code_challenge"), other.query.Get("code_challenge"))
}

func TestCodeWait_RedeemsTheReturnedCodeWithItsVerifierAndStopsListening(t *testing.T) {
	s := serveCode(t)
	one := start(t, s)

	status, err := one.comeBack(t, one.approved())
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	tokens, err := one.wait(t.Context(), s)

	require.NoError(t, err)
	assert.Equal(t, connectors.Tokens{Access: access, Refresh: refresh, Client: "registered-client"}, tokens)
	require.Len(t, s.asked(), 1)
	form := s.asked()[0]
	assert.Equal(t, "authorization_code", form.Get("grant_type"))
	assert.Equal(t, "the-code", form.Get("code"))
	assert.Equal(t, one.query.Get("redirect_uri"), form.Get("redirect_uri"))
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	assert.Equal(t, one.query.Get("code_challenge"), base64.RawURLEncoding.EncodeToString(sum[:]))
	assert.GreaterOrEqual(t, len(form.Get("code_verifier")), 43)
	one.gone(t)
}

func TestCodeWait_AReturnOfAnotherStateIsRefusedAndTheSignInStillWaits(t *testing.T) {
	s := serveCode(t)
	one := start(t, s)
	forged := one.approved()
	forged.Set("state", "another")

	status, err := one.comeBack(t, forged)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Empty(t, s.asked())

	status, err = one.comeBack(t, one.approved())
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	_, err = one.wait(t.Context(), s)
	require.NoError(t, err)
}

func TestCodeWait_ASecondReturnIsRefused(t *testing.T) {
	s := serveCode(t)
	one := start(t, s)

	status, err := one.comeBack(t, one.approved())
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)

	one.gone(t)
}

func TestCodeWait_ARefusalAtTheProviderIsRefused(t *testing.T) {
	s := serveCode(t)
	one := start(t, s)
	refused := one.approved()
	refused.Del("code")
	refused.Set("error", "access_denied")

	_, err := one.comeBack(t, refused)
	require.NoError(t, err)
	_, err = one.wait(t.Context(), s)

	assert.ErrorIs(t, err, connectors.ErrSignInRefused)
	assert.Empty(t, s.asked())
	one.gone(t)
}

func TestCodeWait_AReturnOfAnotherIssuerKeepsNothing(t *testing.T) {
	s := serveCode(t)
	one := start(t, s)
	mixed := one.approved()
	mixed.Set("iss", "https://other.example")

	_, err := one.comeBack(t, mixed)
	require.NoError(t, err)
	_, err = one.wait(t.Context(), s)

	assert.ErrorIs(t, err, connectors.ErrSignInFailed)
	assert.Empty(t, s.asked())
	control := start(t, s)
	_, err = control.comeBack(t, control.approved())
	require.NoError(t, err)
	_, err = control.wait(t.Context(), s)
	require.NoError(t, err)
}

func TestCodeWait_ACancelledWaitStopsListening(t *testing.T) {
	s := serveCode(t)
	one := start(t, s)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := one.wait(ctx, s)

	assert.ErrorIs(t, err, context.Canceled)
	one.gone(t)
}

func TestCodeWait_AFailedExchangeHoldsNoCodeOrVerifier(t *testing.T) {
	s := serveCode(t)
	s.answer = map[string]any{"error": "invalid_request"}
	one := start(t, s)

	_, err := one.comeBack(t, one.approved())
	require.NoError(t, err)
	_, err = one.wait(t.Context(), s)

	require.ErrorIs(t, err, connectors.ErrSignInFailed)
	assert.NotContains(t, err.Error(), "the-code")
	assert.NotContains(t, err.Error(), s.asked()[0].Get("code_verifier"))
}

func TestRefresh_OfARegisteredClientNamesItAndTheServer(t *testing.T) {
	s := serveCode(t)
	p := s.provider()
	p.ClientID = "registered-client"

	tokens, err := oauth.New().Refresh(t.Context(), p, refresh)

	require.NoError(t, err)
	assert.Equal(t, "registered-client", tokens.Client)
	assert.Equal(t, "registered-client", s.asked()[0].Get("client_id"))
	assert.Equal(t, issuer+"/mcp", s.asked()[0].Get("resource"))

	s.answer = map[string]any{"error": "invalid_client"}
	_, err = oauth.New().Refresh(t.Context(), p, refresh)
	assert.ErrorIs(t, err, connectors.ErrSignInAgain)
}

func TestCodeWait_ARefusalThatNamesNoIssuerIsStillARefusal(t *testing.T) {
	s := serveCode(t)
	one := start(t, s)
	refused := url.Values{"state": {one.query.Get("state")}, "error": {"access_denied"}}

	status, err := one.comeBack(t, refused)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, status)
	_, err = one.wait(t.Context(), s)

	assert.ErrorIs(t, err, connectors.ErrSignInRefused)
}

func TestCodeWait_ACodeOrAnErrorOfAWrongIssuerIsRefused(t *testing.T) {
	s := serveCode(t)
	for name, change := range map[string]func(url.Values){
		"a code with none":      func(q url.Values) { q.Del("iss") },
		"an issuer twice":       func(q url.Values) { q.Add("iss", issuer) },
		"an error of another's": func(q url.Values) { q.Set("iss", "https://other.example"); q.Set("error", "access_denied") },
	} {
		t.Run(name, func(t *testing.T) {
			one := start(t, s)
			query := one.approved()
			change(query)

			_, err := one.comeBack(t, query)
			require.NoError(t, err)
			_, err = one.wait(t.Context(), s)

			assert.ErrorIs(t, err, connectors.ErrSignInFailed)
			assert.NotErrorIs(t, err, connectors.ErrSignInRefused)
			assert.Empty(t, s.asked())
		})
	}
}

func TestCodeWait_AReturnToAnotherHostIsRefused(t *testing.T) {
	s := serveCode(t)
	one := start(t, s)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		one.query.Get("redirect_uri")+"?"+one.approved().Encode(), nil)
	require.NoError(t, err)
	req.Host = "attacker.example"

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	status, err := one.comeBack(t, one.approved())
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
}

func TestCodeWait_AConnectionThatAsksNothingDoesNotHoldTheEndUp(t *testing.T) {
	s := serveCode(t)
	one := start(t, s)
	redirect, err := url.Parse(one.query.Get("redirect_uri"))
	require.NoError(t, err)
	idle, err := net.Dial("tcp", redirect.Host)
	require.NoError(t, err)
	defer func() { _ = idle.Close() }()
	_, err = one.comeBack(t, one.approved())
	require.NoError(t, err)
	began := time.Now()

	_, err = one.wait(t.Context(), s)

	require.NoError(t, err)
	assert.Less(t, time.Since(began), 2*time.Second)
}

func TestCodeWait_AnErrorThatEchoesTheCodeOrVerifierHoldsNeither(t *testing.T) {
	s := serveCode(t)
	one := start(t, s)
	_, err := one.comeBack(t, one.approved())
	require.NoError(t, err)
	s.echo = true

	_, err = one.wait(t.Context(), s)

	require.ErrorIs(t, err, connectors.ErrSignInRejected)
	assert.NotContains(t, err.Error(), "the-code")
	assert.NotContains(t, err.Error(), s.asked()[0].Get("code_verifier"))
}
