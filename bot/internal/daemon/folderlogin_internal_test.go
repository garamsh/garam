package daemon

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// guardedPlace is a place whose Bots run on login folders under guard, with a Bot ada of Claude Code.
func guardedPlace(t *testing.T, e *loginEngine) (*service, *LoginGuard) {
	t.Helper()
	s, _, _ := claudeSignInPlace(t)
	s.opts.Accounts = accounts.Open(nil).WithLogins(AccountsDir(s.opts.StateDir), filepath.Join(s.opts.StateDir, "logins"))
	g := openGuard(t, s.opts.StateDir, e)
	putAdaRuns(t, s, hostworkspace.ClaudeHarness, "")
	s.SetLoginGuard(g)
	return s, g
}

func loginState(t *testing.T, s *service, state string) {
	t.Helper()
	require.Eventually(t, func() bool {
		l, err := s.Login(hostworkspace.ClaudeHarness)
		return err == nil && l.State == state
	}, 5*time.Second, 5*time.Millisecond, state)
}

func answerCode(t *testing.T, s *service, account, code string) *v1alpha1.LoginSession {
	t.Helper()
	l, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, account)
	require.NoError(t, err)
	require.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State, l.Session.Message)
	require.True(t, l.Session.TakesCode)
	l, err = s.AnswerLoginCode(t.Context(), hostworkspace.ClaudeHarness, l.Session.ID, code)
	require.NoError(t, err)
	return l.Session
}

// environmentOf is the answer to the last call the Bot's host makes before a message's task.
func environmentOf(t *testing.T, s *service) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	r.SetPathValue("name", "ada")
	r.SetPathValue("message", "task-1")
	w := httptest.NewRecorder()
	(&hostingServer{log: slog.New(slog.DiscardHandler)}).environment(w, r, HostingSession{Place: s})
	return w
}

func TestFolderLogin_ABotWaitsForTheSignInAndRunsAfterIt(t *testing.T) {
	e := &loginEngine{}
	s, _ := guardedPlace(t, e)
	loginState(t, s, v1alpha1.LoginMissing)
	var account EngineAccount
	require.Eventually(t, func() bool {
		var err error
		account, err = s.EngineAccount("ada")
		return errors.Is(err, ErrAuthExhausted)
	}, 5*time.Second, 5*time.Millisecond)
	assert.Contains(t, account.Message, "sign-in")
	list, err := s.Accounts(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.AccountMissing, list[0].State, "none was ever there")

	assert.Equal(t, v1alpha1.SessionFailed, answerCode(t, s, "", "bad").State)
	loginState(t, s, v1alpha1.LoginMissing)
	assert.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	loginState(t, s, v1alpha1.LoginLoggedIn)
	account, err = s.EngineAccount("ada")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, account.ID)
	assert.Equal(t, http.StatusOK, environmentOf(t, s).Code)

	// What another Bot did to the login is seen before ada's next piece of work.
	e.put("another")
	refused := environmentOf(t, s)
	assert.Equal(t, http.StatusServiceUnavailable, refused.Code)
	assert.Contains(t, refused.Body.String(), needsSignIn)
	loginState(t, s, v1alpha1.LoginExpired)
	_, err = s.EngineAccount("ada")
	require.ErrorIs(t, err, ErrAuthExhausted)
	assert.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	assert.Empty(t, s.LoginWaits(t.Context(), "ada"))
	_, err = s.EngineAccount("ada")
	assert.NoError(t, err)

	e.put("another")
	_, err = s.EngineAccount("ada")
	assert.ErrorIs(t, err, ErrAuthExhausted, "nor does her workspace start on it")
}

func TestFolderLogin_AnAccountAlreadySignedInToIsFoundAtTheStart(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	s, _ := guardedPlace(t, e)
	loginState(t, s, v1alpha1.LoginLoggedIn)
}

func TestFolderLogin_AnAccountMadeForASignInStaysOnlyWhereItCompletes(t *testing.T) {
	e := &loginEngine{}
	s, _ := guardedPlace(t, e)
	loginState(t, s, v1alpha1.LoginMissing)
	// The first look at the account writes that it needs a sign-in.
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(s.opts.Accounts.Dir(hostworkspace.ClaudeHarness), "default.json"))
		return err == nil
	}, 5*time.Second, 5*time.Millisecond)
	ids := func() int {
		list, err := s.opts.Accounts.List(hostworkspace.ClaudeHarness)
		require.NoError(t, err)
		kept, err := filepath.Glob(filepath.Join(s.opts.Accounts.Dir(hostworkspace.ClaudeHarness), "*.json"))
		require.NoError(t, err)
		assert.Len(t, kept, len(list), "one that is not listed is not kept either")
		return len(list)
	}
	require.Equal(t, 1, ids())
	assert.Equal(t, v1alpha1.SessionFailed, answerCode(t, s, v1alpha1.NewAccount, "bad").State)
	assert.Equal(t, 1, ids())
	l, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, v1alpha1.NewAccount)
	require.NoError(t, err)
	require.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State)
	_, err = s.CancelLogin(hostworkspace.ClaudeHarness, "")
	require.NoError(t, err)
	assert.Equal(t, 1, ids())
	e.set(func() { e.noSignIn = errors.New("the engine's sign-in ended before it showed an address") })
	l, err = s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, v1alpha1.NewAccount)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionFailed, l.Session.State)
	assert.Equal(t, 1, ids())
	e.set(func() { e.noSignIn = nil })
	assert.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	assert.Equal(t, 2, ids())
	assert.NotEqual(t, accounts.DefaultID, e.signIns[len(e.signIns)-1].account)

	_, err = s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, "none-such")
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = s.StartLogin(t.Context(), "codex", v1alpha1.NewAccount)
	assert.ErrorIs(t, err, ErrInvalidRequest)
}
