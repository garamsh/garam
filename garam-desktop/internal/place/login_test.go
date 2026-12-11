package place_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveHandler serves handler on a socket the environment names.
func serveHandler(t *testing.T, handler http.Handler) {
	t.Helper()
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	server := &http.Server{Handler: handler, ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
}

// serveOwned serves the reference daemon with this account as the
// place's owner, whose login it is (T-5).
func serveOwned(t *testing.T) *reference.Server {
	t.Helper()
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	serveHandler(t, daemon.Handler())
	return daemon
}

func TestLogin_ReadsTheReferencePlacesLoginAsMissing(t *testing.T) {
	serveOwned(t)

	login, err := place.New(nil).Login(t.Context(), place.ClaudeCode)

	require.NoError(t, err)
	assert.Equal(t, place.ClaudeCode, login.Harness)
	assert.Equal(t, v1alpha1.LoginMissing, login.State)
	assert.Nil(t, login.Session)
}

func TestLogin_SignsInWithTheCodeTheHarnessTakes(t *testing.T) {
	daemon := serveOwned(t)
	client := place.New(nil)

	started, err := client.StartLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)
	require.NotNil(t, started.Session)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, started.Session.State)
	assert.True(t, strings.HasPrefix(started.Session.URL, "https://"))
	code, err := daemon.LoginCode(place.ClaudeCode)
	require.NoError(t, err)

	signed, err := client.AnswerLogin(t.Context(), place.ClaudeCode, started.Session.ID, code)

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginLoggedIn, signed.State)
	assert.Equal(t, v1alpha1.SessionSucceeded, signed.Session.State)
}

func TestLogin_ARefusedCodeFailsTheSessionAndIsInNoError(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	started, err := client.StartLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)
	const code = "not-the-code-1234"

	failed, err := client.AnswerLogin(t.Context(), place.ClaudeCode, started.Session.ID, code)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionFailed, failed.Session.State)
	assert.Equal(t, v1alpha1.LoginMissing, failed.State)

	// The session took its one code (LOGIN-6).
	_, err = client.AnswerLogin(t.Context(), place.ClaudeCode, started.Session.ID, code)
	require.ErrorIs(t, err, place.ErrLoginNotWaiting)
	assert.NotContains(t, err.Error(), code)
}

func TestLogin_ACodeOnTwoLinesIsRefusedAndIsInNoError(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	started, err := client.StartLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)
	const code = "secret-part\nsecond"

	_, err = client.AnswerLogin(t.Context(), place.ClaudeCode, started.Session.ID, code)

	require.ErrorIs(t, err, place.ErrInvalid)
	assert.NotContains(t, err.Error(), "secret-part")
}

func TestLogin_ASecondStartWhileOneRunsIsInProgress(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	_, err := client.StartLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)

	_, err = client.StartLogin(t.Context(), place.ClaudeCode)

	require.ErrorIs(t, err, place.ErrLoginInProgress)
}

func TestLogin_CancelEndsTheRunningSession(t *testing.T) {
	serveOwned(t)
	client := place.New(nil)
	_, err := client.StartLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)

	cancelled, err := client.CancelLogin(t.Context(), place.ClaudeCode)

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionCancelled, cancelled.Session.State)
	assert.Empty(t, cancelled.Session.URL)
}

func TestLogin_OfAnotherOwnersPlaceIsForbidden(t *testing.T) {
	serve(t)

	_, err := place.New(nil).Login(t.Context(), place.ClaudeCode)

	require.ErrorIs(t, err, place.ErrLoginForbidden)
}

func TestLogin_OfAHarnessThePlaceKeepsNoLoginForIsNoLogin(t *testing.T) {
	serveOwned(t)

	_, err := place.New(nil).Login(t.Context(), "codex")

	require.ErrorIs(t, err, place.ErrNoLogin)
}

// A 0.3.0 daemon serves no login (LOGIN-1 is 0.4.0's).
func TestLogin_OfADaemonOlderThanLoginsIsUnsupportedAndAsksNothing(t *testing.T) {
	asked := false
	serveHandler(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != v1alpha1.VersionsPath {
			asked = true
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.3.0"}]}`))
	}))

	_, err := place.New(nil).Login(t.Context(), place.ClaudeCode)

	require.ErrorIs(t, err, place.ErrDaemonOlder)
	assert.False(t, asked)
}
