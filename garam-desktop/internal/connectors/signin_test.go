package connectors_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

const (
	access  = "gho_access-token-value"
	refresh = "ghr_refresh-token-value"
)

// provider is the service the tests sign in to.
var provider = connectors.Provider{
	Key: "github", Name: "GitHub", ServerURL: "https://api.githubcopilot.com/mcp/",
	ClientID: "client", DeviceURL: "https://github.example/device", TokenURL: "https://github.example/token",
}

// authorizer is a provider whose sign-ins end with what the test sends
// on ends, and whose refreshes answer refreshed.
type authorizer struct {
	// closing is the app closing as the provider answers a renewal.
	closing func()
	ends    chan result

	mu        sync.Mutex
	refreshed result
	refreshes []connectors.Token
	// hold runs as a refresh is asked, before it is answered.
	hold func(ctx context.Context)
	// clients is the client each refresh named.
	clients []string
}

type result struct {
	tokens connectors.Tokens
	err    error
}

func newAuthorizer() *authorizer { return &authorizer{ends: make(chan result, 1)} }

func (a *authorizer) Start(context.Context, connectors.Provider) (connectors.Device, error) {
	return connectors.Device{
		Code: "device-code", UserCode: "WDJB-MJHT", VerificationURI: "https://github.example/login/device",
		Interval: time.Second, ExpiresAt: time.Now().Add(15 * time.Minute),
	}, nil
}

func (a *authorizer) Wait(ctx context.Context, _ connectors.Provider, _ connectors.Device) (connectors.Tokens, error) {
	select {
	case <-ctx.Done():
		return connectors.Tokens{}, ctx.Err()
	case r := <-a.ends:
		return r.tokens, r.err
	}
}

func (a *authorizer) Refresh(ctx context.Context, p connectors.Provider, token connectors.Token) (connectors.Tokens, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.DeviceURL == "" {
		a.clients = append(a.clients, p.ClientID)
	}
	a.refreshes = append(a.refreshes, token)
	if a.hold != nil {
		a.hold(ctx)
	}
	if a.closing != nil {
		a.closing()
	}
	return a.refreshed.tokens, a.refreshed.err
}

// finished answers the sign-in id once it is no longer waiting.
func finished(t *testing.T, h hub, id string) connectors.SignInProgress {
	t.Helper()
	var progress connectors.SignInProgress
	require.Eventually(t, func() bool {
		var err error
		progress, err = h.connectors.SignInProgress(t.Context(), id)
		require.NoError(t, err)
		return progress.State != connectors.SignInWaiting
	}, 5*time.Second, time.Millisecond)
	return progress
}

// signIn signs in to the provider with tokens.
func signIn(t *testing.T, h hub, tokens connectors.Tokens) connectors.SignInProgress {
	t.Helper()
	started, err := h.connectors.StartSignIn(t.Context(), provider.Key)
	require.NoError(t, err)
	h.authorizer.ends <- result{tokens: tokens}
	return finished(t, h, started.ID)
}

func TestSignIn_KeepsTheProvidersConnectorWithItsTokensInTheKeyring(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	h, path := seeded(t)

	started, err := h.connectors.StartSignIn(t.Context(), "github")
	require.NoError(t, err)
	assert.Equal(t, "WDJB-MJHT", started.UserCode)
	assert.Equal(t, "https://github.example/login/device", started.VerificationURI)
	progress, err := h.connectors.SignInProgress(t.Context(), started.ID)
	require.NoError(t, err)
	assert.Equal(t, connectors.SignInWaiting, progress.State)
	h.authorizer.ends <- result{tokens: connectors.Tokens{Access: access, Refresh: refresh}}
	progress = finished(t, h, started.ID)

	want := connectors.Connector{
		ID: "github", Name: "GitHub", ServerURL: "https://api.githubcopilot.com/mcp/",
		KeyringRef: "connector/github", Provider: "github", Bots: []string{},
	}
	require.NotNil(t, progress.Connector)
	assert.NotEmpty(t, progress.Connector.Connected)
	want.Connected = progress.Connector.Connected
	assert.Equal(t, connectors.SignInProgress{State: connectors.SignInDone, Connector: &want}, progress)
	assert.Equal(t, map[string]string{"connector/github": access, "connector/github/refresh": refresh},
		h.keyring.tokens)
	listed, err := open(t, path, h.keyring).connectors.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []connectors.Connector{want}, listed)

	page, err := json.Marshal([]any{started, progress, listed})
	require.NoError(t, err)
	files, err := filepath.Glob(path + "*")
	require.NoError(t, err)
	for _, secret := range []string{access, refresh, "device-code"} {
		assert.NotContains(t, string(page), secret)
		assert.NotContains(t, logged.String(), secret)
		for _, file := range files {
			kept, err := os.ReadFile(file)
			require.NoError(t, err)
			assert.NotContains(t, string(kept), secret, file)
		}
	}
}

func TestSignIn_AgainKeepsTheConnectorAndItsGrantsAndTakesTheNewTokens(t *testing.T) {
	h, _ := seeded(t)
	first := signIn(t, h, connectors.Tokens{Access: access, Refresh: refresh})
	require.Equal(t, connectors.SignInDone, first.State)
	require.NoError(t, h.connectors.Give(t.Context(), first.Connector.ID, "ann"))

	again := signIn(t, h, connectors.Tokens{Access: "gho_again"})

	require.Equal(t, connectors.SignInDone, again.State)
	assert.Equal(t, first.Connector.ID, again.Connector.ID)
	assert.Equal(t, []string{"ann"}, again.Connector.Bots)
	answer, err := h.permissions.Check(t.Context(), "ann", permission.ActionToolCall, first.Connector.ID,
		permission.About{})
	require.NoError(t, err)
	assert.Equal(t, permission.AnswerAllow, answer)
	// Tokens that do not expire leave no refresh token behind.
	assert.Equal(t, map[string]string{"connector/github": "gho_again"}, h.keyring.tokens)
	listed, err := h.connectors.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, listed, 1)
}

func TestSignIn_EndsAsTheProviderOrTheOwnerEndsIt(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		state connectors.SignInState
	}{
		{"refused", connectors.ErrSignInRefused, connectors.SignInRefused},
		{"expired", connectors.ErrSignInExpired, connectors.SignInExpired},
		{"past the codes' expiry", context.DeadlineExceeded, connectors.SignInExpired},
		{"failed", errors.New("device_flow_disabled"), connectors.SignInFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := seeded(t)
			started, err := h.connectors.StartSignIn(t.Context(), "github")
			require.NoError(t, err)

			h.authorizer.ends <- result{err: tc.err}
			progress := finished(t, h, started.ID)

			assert.Equal(t, tc.state, progress.State)
			assert.Nil(t, progress.Connector)
			listed, err := h.connectors.List(t.Context())
			require.NoError(t, err)
			assert.Empty(t, listed)
			assert.Empty(t, h.keyring.tokens)
		})
	}
}

func TestSignIn_CancelledByTheOwnerOrANewerOneKeepsNothing(t *testing.T) {
	h, _ := seeded(t)
	first, err := h.connectors.StartSignIn(t.Context(), "github")
	require.NoError(t, err)
	second, err := h.connectors.StartSignIn(t.Context(), "github")
	require.NoError(t, err)

	assert.Equal(t, connectors.SignInCancelled, finished(t, h, first.ID).State)
	require.NoError(t, h.connectors.CancelSignIn(t.Context(), second.ID))
	assert.Equal(t, connectors.SignInCancelled, finished(t, h, second.ID).State)

	listed, err := h.connectors.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, listed)
	require.ErrorIs(t, h.connectors.CancelSignIn(t.Context(), "nothing"), connectors.ErrNoSignIn)
}

func TestSignIn_WithoutAKeyringStartsNothing(t *testing.T) {
	h, _ := seeded(t)
	h.keyring.absent = true

	_, err := h.connectors.StartSignIn(t.Context(), "github")

	require.ErrorIs(t, err, connectors.ErrNoKeyring)
	_, err = h.connectors.StartSignIn(t.Context(), "gitlab")
	require.ErrorIs(t, err, connectors.ErrNoProvider)
}

func TestTools_RefreshesATokenItsServerRefusedAndCallsAgain(t *testing.T) {
	h, _ := seeded(t)
	signedIn := signIn(t, h, connectors.Tokens{Access: access, Refresh: refresh})
	require.Equal(t, connectors.SignInDone, signedIn.State)
	h.client.refused[access] = true
	h.authorizer.refreshed = result{tokens: connectors.Tokens{Access: "gho_new", Refresh: "ghr_new"}}

	tools, err := h.connectors.Tools(t.Context(), signedIn.Connector.ID)

	require.NoError(t, err)
	assert.Equal(t, "search", tools[0].Name)
	assert.Equal(t, []connectors.Token{refresh}, h.authorizer.refreshes)
	assert.Equal(t, []connectors.Token{access, "gho_new"}, h.client.tokens)
	assert.Equal(t, map[string]string{"connector/github": "gho_new", "connector/github/refresh": "ghr_new"},
		h.keyring.tokens)
}

func TestTools_ARefreshThatFailsSaysToSignInAgainAndSigningInAgainKeepsTheGrants(t *testing.T) {
	h, _ := seeded(t)
	signedIn := signIn(t, h, connectors.Tokens{Access: access, Refresh: refresh})
	require.NoError(t, h.connectors.Give(t.Context(), signedIn.Connector.ID, "ann"))
	h.client.refused[access] = true
	h.authorizer.refreshed = result{err: connectors.ErrSignInAgain}

	_, err := h.connectors.Tools(t.Context(), signedIn.Connector.ID)

	require.ErrorIs(t, err, connectors.ErrSignInAgain)
	assert.Equal(t, []connectors.Token{access}, h.client.tokens, "the server was asked again with no new token")

	again := signIn(t, h, connectors.Tokens{Access: "gho_again", Refresh: "ghr_again"})
	_, err = h.connectors.Tools(t.Context(), again.Connector.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"ann"}, again.Connector.Bots)
}

// A connector added by hand has no refresh token: its refused token
// needs it added again, and nothing is refreshed.
func TestTools_ARefusedTokenOfAConnectorAddedByHandIsNotRefreshed(t *testing.T) {
	h, _ := seeded(t)
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{
		Name: "Files", ServerURL: "https://files.example/mcp", Token: token,
	})
	require.NoError(t, err)
	h.client.refused[token] = true

	_, err = h.connectors.Tools(t.Context(), added.ID)

	require.ErrorIs(t, err, connectors.ErrSignInAgain)
	assert.Empty(t, h.authorizer.refreshes)
}

func TestRemove_OfASignedInConnectorDeletesItsRefreshToken(t *testing.T) {
	h, _ := seeded(t)
	signedIn := signIn(t, h, connectors.Tokens{Access: access, Refresh: refresh})

	require.NoError(t, h.connectors.Remove(t.Context(), signedIn.Connector.ID))

	assert.Empty(t, h.keyring.tokens)
	assert.Equal(t, []string{"connector/github", "connector/github/refresh", "connector/github/client"}, h.keyring.deletes)
}

func TestWithToken_KeepsARenewedTokenThoughTheAppClosesMeanwhile(t *testing.T) {
	h, _ := seeded(t)
	signedIn := signIn(t, h, connectors.Tokens{Access: access, Refresh: refresh})
	h.authorizer.refreshed = result{tokens: connectors.Tokens{Access: "gho_new", Refresh: "ghr_new"}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h.authorizer.closing = cancel

	err := h.connectors.WithToken(ctx, signedIn.Connector.ID, func(token connectors.Token) error {
		if token == access {
			return connectors.ErrSignInAgain
		}
		return nil
	})

	require.NoError(t, err)
	assert.Contains(t, h.keyring.tokens, signedIn.Connector.KeyringRef)
	assert.Equal(t, "gho_new", h.keyring.tokens[signedIn.Connector.KeyringRef])
}

func TestCall_AToolThatMayHaveRunIsNotCalledAgainWithARenewedToken(t *testing.T) {
	h, _ := seeded(t)
	signedIn := signIn(t, h, connectors.Tokens{Access: access, Refresh: refresh})
	h.authorizer.refreshed = result{tokens: connectors.Tokens{Access: "gho_new", Refresh: "ghr_new"}}
	h.client.refused[access], h.client.ran = true, true

	_, err := h.connectors.Call(t.Context(), signedIn.Connector.ID, connectors.Call{Tool: "search"})

	require.ErrorIs(t, err, connectors.ErrSignInAgain)
	assert.Len(t, h.client.calls, 1)
}

func TestCall_SendsNothingToAConnectorSignedInToSinceItWasShown(t *testing.T) {
	h, _ := seeded(t)
	first := signIn(t, h, connectors.Tokens{Access: access, Refresh: refresh}).Connector
	listed := func() connectors.Connector {
		all, err := h.connectors.List(t.Context())
		require.NoError(t, err)
		require.Len(t, all, 1)
		return all[0]
	}
	shown := &connectors.Shown{ServerURL: first.ServerURL, Connected: listed().Connected}
	call := connectors.Call{Tool: "search", Shown: shown}

	// A renewal of the token is the same account.
	h.client.refused[access] = true
	h.authorizer.refreshed = result{tokens: connectors.Tokens{Access: "gho_new", Refresh: "ghr_new"}}
	_, err := h.connectors.Call(t.Context(), first.ID, call)
	require.NoError(t, err)

	signIn(t, h, connectors.Tokens{Access: "gho_other", Refresh: "ghr_other"})
	calls := len(h.client.calls)
	_, err = h.connectors.Call(t.Context(), first.ID, call)

	require.ErrorIs(t, err, connectors.ErrNotSent)
	require.ErrorIs(t, err, connectors.ErrChangedSince)
	assert.Len(t, h.client.calls, calls)

	_, err = h.connectors.Call(t.Context(), first.ID, connectors.Call{
		Tool: "search", Shown: &connectors.Shown{ServerURL: "https://other.example/mcp", Connected: listed().Connected},
	})
	require.ErrorIs(t, err, connectors.ErrChangedSince)
}

// byCode is a provider signed in to by a code, which registers a client
// for each sign-in.
var byCode = connectors.Provider{Key: "notion", Name: "Notion", ServerURL: "https://notion.example/mcp"}

func TestSignIn_ByACodeKeepsItsClientAndRefreshesWithIt(t *testing.T) {
	h, _ := seeded(t)
	started, err := h.connectors.StartSignIn(t.Context(), byCode.Key)
	require.NoError(t, err)
	h.authorizer.ends <- result{tokens: connectors.Tokens{Access: access, Refresh: refresh, Client: "registered"}}
	signedIn := finished(t, h, started.ID)
	require.Equal(t, connectors.SignInDone, signedIn.State)
	assert.Equal(t, "registered", h.keyring.tokens["connector/notion/client"])
	h.client.refused[access] = true
	// An answer that names no new refresh token leaves the old one.
	h.authorizer.refreshed = result{tokens: connectors.Tokens{Access: "new", Client: "registered"}}

	_, err = h.connectors.Tools(t.Context(), signedIn.Connector.ID)

	require.NoError(t, err)
	assert.Equal(t, []string{"registered"}, h.authorizer.clients)
	assert.Equal(t, map[string]string{
		"connector/notion": "new", "connector/notion/refresh": string(refresh), "connector/notion/client": "registered",
	}, h.keyring.tokens)

	require.NoError(t, h.connectors.Remove(t.Context(), signedIn.Connector.ID))
	assert.Empty(t, h.keyring.tokens)
}

// renewing is a connector of p signed in, whose server refuses its
// token, and whose provider answers a renewal with new ones.
func renewing(t *testing.T, p connectors.Provider) (hub, string) {
	t.Helper()
	h, _ := seeded(t)
	signed := signInTo(t, h, p, connectors.Tokens{Access: access, Refresh: refresh, Client: clientOf(p)})
	h.client.refused[access] = true
	h.authorizer.refreshed = result{tokens: connectors.Tokens{Access: "new", Refresh: "new-refresh", Client: clientOf(p)}}
	return h, signed
}

// clientOf is the client a sign-in to p registers, none for a device
// flow.
func clientOf(p connectors.Provider) string {
	if p.DeviceURL == "" {
		return "registered"
	}
	return ""
}

func signInTo(t *testing.T, h hub, p connectors.Provider, tokens connectors.Tokens) string {
	t.Helper()
	started, err := h.connectors.StartSignIn(t.Context(), p.Key)
	require.NoError(t, err)
	h.authorizer.ends <- result{tokens: tokens}
	done := finished(t, h, started.ID)
	require.Equal(t, connectors.SignInDone, done.State)
	return done.Connector.ID
}

// meanwhile starts step while a renewal of the connector id is under
// way, and lets the renewal end once step has, or has had time to.
func meanwhile(t *testing.T, h hub, id string, step func() error) {
	t.Helper()
	asked, answer := make(chan struct{}), make(chan struct{})
	h.authorizer.hold = func(context.Context) {
		close(asked)
		<-answer
	}
	renewed, stepped := make(chan struct{}), make(chan error, 1)
	go func() {
		defer close(renewed)
		_, _ = h.connectors.Tools(t.Context(), id)
	}()
	<-asked
	go func() { stepped <- step() }()
	var err error
	done := false
	select {
	case err = <-stepped:
		done = true
	case <-time.After(200 * time.Millisecond):
	}
	close(answer)
	<-renewed
	if !done {
		err = <-stepped
	}
	require.NoError(t, err)
}

var signedInBy = []connectors.Provider{provider, byCode}

func TestRemove_WhileATokenIsRenewedLeavesNothingInTheKeyring(t *testing.T) {
	for _, p := range signedInBy {
		t.Run(p.Key, func(t *testing.T) {
			h, id := renewing(t, p)

			meanwhile(t, h, id, func() error { return h.connectors.Remove(t.Context(), id) })

			assert.Empty(t, h.keyring.tokens)
		})
	}
}

func TestSignIn_WhileATokenIsRenewedKeepsTheNewAccountsTokens(t *testing.T) {
	for _, p := range signedInBy {
		t.Run(p.Key, func(t *testing.T) {
			h, id := renewing(t, p)
			started, err := h.connectors.StartSignIn(t.Context(), p.Key)
			require.NoError(t, err)

			meanwhile(t, h, id, func() error {
				h.authorizer.ends <- result{tokens: connectors.Tokens{
					Access: "other", Refresh: "other-refresh", Client: clientOf(p),
				}}
				for {
					progress, err := h.connectors.SignInProgress(t.Context(), started.ID)
					if err != nil || progress.State != connectors.SignInWaiting {
						return err
					}
					time.Sleep(time.Millisecond)
				}
			})

			assert.Equal(t, "other", h.keyring.tokens["connector/"+p.Key])
			assert.Equal(t, "other-refresh", h.keyring.tokens["connector/"+p.Key+"/refresh"])
		})
	}
}

func TestTools_ACallAskedBeforeAnotherAccountSignedInIsNotMadeAgainWithIt(t *testing.T) {
	for _, p := range signedInBy {
		t.Run(p.Key, func(t *testing.T) {
			h, id := renewing(t, p)
			h.client.during = func() {
				h.client.during = nil
				signInTo(t, h, p, connectors.Tokens{Access: "other", Refresh: "other-refresh", Client: clientOf(p)})
			}

			_, err := h.connectors.Tools(t.Context(), id)

			require.ErrorIs(t, err, connectors.ErrChangedSince)
			assert.Equal(t, []connectors.Token{access}, h.client.tokens)
			assert.Empty(t, h.authorizer.refreshes)
		})
	}
}

func TestTools_ARenewalKeptOnlyInPartIsContinuedWithItsNewRefreshToken(t *testing.T) {
	for _, p := range signedInBy {
		t.Run(p.Key, func(t *testing.T) {
			h, id := renewing(t, p)
			h.keyring.refuseOnce = "connector/" + p.Key
			_, err := h.connectors.Tools(t.Context(), id)
			require.Error(t, err)

			_, err = h.connectors.Tools(t.Context(), id)

			require.NoError(t, err)
			assert.Equal(t, []connectors.Token{refresh, "new-refresh"}, h.authorizer.refreshes)
			assert.Equal(t, "new", h.keyring.tokens["connector/"+p.Key])
		})
	}
}

func TestTools_ARenewalsKeepingHasItsOwnTimeAndLeavesTheClient(t *testing.T) {
	h, id := renewing(t, byCode)
	var asking time.Time
	h.authorizer.hold = func(ctx context.Context) {
		asking, _ = ctx.Deadline()
		time.Sleep(20 * time.Millisecond)
	}
	h.keyring.tokens["connector/notion/client"] = "kept"

	_, err := h.connectors.Tools(t.Context(), id)

	require.NoError(t, err)
	assert.True(t, h.keyring.deadline.After(asking), "the keeping shares the request's time")
	assert.Equal(t, "kept", h.keyring.tokens["connector/notion/client"])
}

func TestSignIn_ToOneServiceLeavesHowAnothersEnded(t *testing.T) {
	h, _ := seeded(t)
	first := signIn(t, h, connectors.Tokens{Access: access})
	require.Equal(t, connectors.SignInDone, first.State)
	started, err := h.connectors.StartSignIn(t.Context(), provider.Key)
	require.NoError(t, err)
	h.authorizer.ends <- result{err: connectors.ErrSignInRefused}
	finished(t, h, started.ID)

	_, err = h.connectors.StartSignIn(t.Context(), byCode.Key)
	require.NoError(t, err)

	progress, err := h.connectors.SignInProgress(t.Context(), started.ID)
	require.NoError(t, err)
	assert.Equal(t, connectors.SignInRefused, progress.State)
}

func TestSignIn_AFailureIsSaidByItsKindAndItsCauseLoggedWithNoToken(t *testing.T) {
	var logged bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })
	for err, state := range map[error]connectors.SignInState{
		errors.Join(connectors.ErrSignInFailed, connectors.ErrSignInRejected): connectors.SignInRejected,
		connectors.ErrSignInFailed: connectors.SignInFailed,
	} {
		h, _ := seeded(t)
		logged.Reset()
		started, startErr := h.connectors.StartSignIn(t.Context(), provider.Key)
		require.NoError(t, startErr)
		h.authorizer.ends <- result{err: err}

		assert.Equal(t, state, finished(t, h, started.ID).State)
		assert.Contains(t, logged.String(), "did not sign in")
		assert.NotContains(t, logged.String(), string(access))
	}
}
