package app_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveLogins serves the reference daemon, which answers its versions
// as 0.4.0 or later, with login answering every login route.
func serveLogins(t *testing.T, login http.HandlerFunc) {
	t.Helper()
	serveRoutes(t, "/logins/", login)
}

// serveRoutes serves the reference daemon with handler answering every
// route under the prefix's path below it, where handler is not nil.
func serveRoutes(t *testing.T, routes string, handler http.HandlerFunc) {
	t.Helper()
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	mux := http.NewServeMux()
	mux.Handle("/", daemon.Handler())
	if handler != nil {
		mux.Handle(v1alpha1.Prefix+routes, handler)
	}
	server := &http.Server{Handler: mux, ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
}

func refuse(status int, code string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"` + code + `","message":"refused"}`))
	}
}

func TestLogin_AnswersThePlacesClaudeLogin(t *testing.T) {
	serveLogins(t, nil)

	answer, err := app.NewLoginService(place.New(nil)).Login(t.Context())

	require.NoError(t, err)
	assert.Equal(t, app.LoginRead, answer.State)
	require.NotNil(t, answer.Login)
	assert.Equal(t, v1alpha1.LoginUnknown, answer.Login.State)
}

// A daemon started without --user-login-dir keeps no login (LOGIN-1),
// and one that names no owner uid serves it to none (T-5): the page
// says why the step is unavailable rather than showing an error.
func TestLogin_AnswersWhyTheStepIsUnavailable(t *testing.T) {
	for name, tc := range map[string]struct {
		handler http.HandlerFunc
		want    app.LoginState
	}{
		"no login store": {refuse(http.StatusNotFound, v1alpha1.ErrNotFound), app.LoginNone},
		"not the owner":  {refuse(http.StatusForbidden, v1alpha1.ErrLoginForbidden), app.LoginForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			serveLogins(t, tc.handler)

			answer, err := app.NewLoginService(place.New(nil)).Login(t.Context())

			require.NoError(t, err)
			assert.Equal(t, tc.want, answer.State)
			assert.Nil(t, answer.Login)
		})
	}
}

func TestLogin_SaysWhetherTheDaemonNamesTheBotsThatWait(t *testing.T) {
	for release, named := range map[string]bool{"0.31.0": false, "0.33.0": true} {
		serveDaemon(t, http.StatusOK, `{"versions":[{"version":"v1alpha1","specRelease":"`+release+`"}],"harness":"claude-code","state":"missing"}`)

		answer, err := app.NewLoginService(place.New(nil)).Login(t.Context())

		require.NoError(t, err)
		assert.Equal(t, app.LoginRead, answer.State)
		assert.Equal(t, named, answer.WaitingNamed, release)
	}
}

func TestLogin_AnswersADaemonOlderThanLogins(t *testing.T) {
	serveDaemon(t, http.StatusOK, `{"versions":[{"version":"v1alpha1","specRelease":"0.3.0"}]}`)

	answer, err := app.NewLoginService(place.New(nil)).Login(t.Context())

	require.NoError(t, err)
	assert.Equal(t, app.LoginDaemonOlder, answer.State)
}

func TestLogin_AnAccountSignInOfAHarnessWithoutAccountsIsNone(t *testing.T) {
	serveLogins(t, nil)

	answer, err := app.NewLoginService(place.New(nil)).StartAccountLogin(t.Context(), place.ClaudeCode, v1alpha1.NewAccount, false)

	require.NoError(t, err)
	assert.Equal(t, app.LoginNone, answer.State)
}

func TestLogin_AccountLoginsReadAndCancelTheNamedHarness(t *testing.T) {
	serveLogins(t, nil)
	service := app.NewLoginService(place.New(nil))
	started, err := service.StartAccountLogin(t.Context(), place.ClaudeCode, "", false)
	require.NoError(t, err)
	require.Equal(t, app.LoginRead, started.State)

	read, err := service.AccountLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)
	assert.Equal(t, started.Login.Session.ID, read.Login.Session.ID)

	cancelled, err := service.CancelAccountLogin(t.Context(), place.ClaudeCode)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionCancelled, cancelled.Login.Session.State)
}

func TestLogin_AnAccountSignInOfADaemonBeforeAccountsIsOlder(t *testing.T) {
	serveDaemon(t, http.StatusOK, `{"versions":[{"version":"v1alpha1","specRelease":"0.10.0"}]}`)

	answer, err := app.NewLoginService(place.New(nil)).StartAccountLogin(t.Context(), place.ClaudeCode, v1alpha1.NewAccount, false)

	require.NoError(t, err)
	assert.Equal(t, app.LoginDaemonOlder, answer.State)
}

func TestLogin_AnswerAccountLoginHandsTheCodeOnceAndKeepsItOutOfTheAnswer(t *testing.T) {
	serveLogins(t, nil)
	service := app.NewLoginService(place.New(nil))
	started, err := service.StartAccountLogin(t.Context(), place.ClaudeCode, "", false)
	require.NoError(t, err)
	const code = "wrong-code-1234"

	answered, err := service.AnswerAccountLogin(t.Context(), place.ClaudeCode, started.Login.Session.ID, code)

	require.NoError(t, err)
	require.Equal(t, app.LoginRead, answered.State)
	assert.Equal(t, v1alpha1.SessionFailed, answered.Login.Session.State)
	assert.NotContains(t, answered.Login.Session.Message, code)

	// The session took its one code (LOGIN-6).
	again, err := service.AnswerAccountLogin(t.Context(), place.ClaudeCode, started.Login.Session.ID, code)
	require.NoError(t, err)
	assert.Equal(t, app.LoginNotWaiting, again.State)
	assert.NotContains(t, again.Detail, code)
}

func TestLogin_AnswerAccountLoginOfACodeOnTwoLinesIsInvalid(t *testing.T) {
	serveLogins(t, nil)
	service := app.NewLoginService(place.New(nil))
	started, err := service.StartAccountLogin(t.Context(), place.ClaudeCode, "", false)
	require.NoError(t, err)

	answered, err := service.AnswerAccountLogin(t.Context(), place.ClaudeCode, started.Login.Session.ID, "secret-part\nsecond")

	require.NoError(t, err)
	assert.Equal(t, app.LoginInvalid, answered.State)
	assert.NotContains(t, answered.Detail, "secret-part")
}

func TestLogin_ABotsWorkspaceThatIsNotThereYetOrNotRunningIsNotReady(t *testing.T) {
	for code, body := range map[int]string{
		http.StatusNotFound: `{"error":"no_home","message":"mira has no workspace yet"}`,
		http.StatusConflict: `{"error":"workspace_stopped","message":"mira's workspace is not running"}`,
	} {
		serveLogins(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			_, _ = w.Write([]byte(body))
		})

		answer, err := app.NewLoginService(place.New(nil)).StartBot(t.Context(), "mira")

		require.NoError(t, err)
		assert.Equal(t, app.LoginNotReady, answer.State, body)
	}
}

func TestLogin_ABotSignInAnswersTheSessionWaitingForItsCode(t *testing.T) {
	serveLogins(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"harness":"claude-code","state":"unknown","session":{"id":"s1","state":"waitingForCode",` +
			`"url":"https://claude.ai/oauth/authorize?x=1","bot":"mira","createdAt":"2026-12-12T00:00:00Z","updatedAt":"2026-12-12T00:00:00Z"}}`))
	})

	answer, err := app.NewLoginService(place.New(nil)).StartBot(t.Context(), "mira")

	require.NoError(t, err)
	require.Equal(t, app.LoginRead, answer.State)
	assert.Equal(t, "mira", answer.Login.Session.Bot)
	assert.Equal(t, "https://claude.ai/oauth/authorize?x=1", answer.Login.Session.URL)
}
