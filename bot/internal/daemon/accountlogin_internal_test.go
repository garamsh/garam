package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// accountHarness is a codex login whose device sign-in makes the login folder of the person it is
// given, and hands it to keep as the engine's harness does (ACCT-5).
type accountHarness struct {
	t      *testing.T
	person string
	run    *accountRun
}

func (h *accountHarness) Harness() string { return "codex" }
func (h *accountHarness) Check(context.Context) (LoginFinding, error) {
	return LoginFinding{Token: TokenNone}, nil
}

func (h *accountHarness) Verify(context.Context) (LoginFinding, error) {
	return LoginFinding{Token: TokenNone}, nil
}

func (h *accountHarness) SignIn(context.Context) (LoginSignIn, error) {
	return h.SignInAccount(context.Background(), nil)
}

func (h *accountHarness) SignInAccount(_ context.Context, keep func(string) error) (LoginSignIn, error) {
	h.run = &accountRun{dir: codexFolder(h.t, h.person), keep: keep, authorised: make(chan struct{}), ended: make(chan struct{})}
	return h.run, nil
}

type accountRun struct {
	dir        string
	keep       func(string) error
	authorised chan struct{}
	ended      chan struct{}
}

func (r *accountRun) URL() string      { return "https://auth.example/device" }
func (r *accountRun) UserCode() string { return "WXYZ-12345" }
func (r *accountRun) Code(string) (string, error) {
	return "", errors.New("a device sign-in takes no code")
}
func (r *accountRun) End() bool { close(r.ended); return true }
func (r *accountRun) Wait(verifying func()) (string, error) {
	select {
	case <-r.authorised:
	case <-r.ended:
		return "", errors.New("the sign-in ended")
	}
	verifying()
	if r.keep == nil {
		return "digest", nil
	}

	return "", r.keep(r.dir)
}

// signInPlace is accountPlace with a codex login harness that signs in person.
func signInPlace(t *testing.T, person string) (*service, *accountHarness, string, *recorderOf) {
	s, _, recorder, _, second := accountPlace(t)
	h := &accountHarness{t: t, person: person}
	s.logins["codex"] = &login{Login: v1alpha1.Login{Harness: "codex", State: v1alpha1.LoginUnknown}, harness: h}
	return s, h, second, &recorderOf{recorder}
}

type recorderOf struct{ *switchRecorder }

func sessionState(t *testing.T, s *service) *v1alpha1.LoginSession {
	t.Helper()
	l, err := s.Login("codex")
	require.NoError(t, err)
	return l.Session
}

func finish(t *testing.T, s *service, state string) *v1alpha1.LoginSession {
	t.Helper()
	require.Eventually(t, func() bool {
		session := sessionState(t, s)
		return session != nil && session.State == state
	}, 5*time.Second, 10*time.Millisecond)

	return sessionState(t, s)
}

func ids(t *testing.T, s *service) []string {
	t.Helper()
	list, err := s.Accounts("codex")
	require.NoError(t, err)
	var out []string
	for _, a := range list {
		out = append(out, a.ID)
	}

	return out
}

func TestStartLogin_ANewAccountSessionAddsTheLoginAndLeavesTheEnginesOwn(t *testing.T) {
	s, h, second, _ := signInPlace(t, "third")
	before := ids(t, s)
	l, err := s.StartLogin(context.Background(), "codex", v1alpha1.NewAccount)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.NewAccount, l.Session.Account, "ACCT-5")
	assert.Equal(t, "WXYZ-12345", l.Session.UserCode)

	// A running session does not delay the accounts (ACCT-5).
	assert.Equal(t, before, ids(t, s))
	require.NoError(t, s.SetAccountOrder("codex", []string{second, "default"}))
	require.NoError(t, s.SetAccountOrder("codex", before))

	close(h.run.authorised)
	session := finish(t, s, v1alpha1.SessionSucceeded)
	assert.Equal(t, v1alpha1.NewAccount, session.Account)
	after := ids(t, s)
	assert.Len(t, after, len(before)+1, "ACCT-5: the login is added")
	assert.Equal(t, before, after[:len(before)])
	got, err := s.Login("codex")
	require.NoError(t, err)
	assert.NotEqual(t, v1alpha1.LoginLoggedIn, got.State, "ACCT-5: the engine's own login is not what the session signed in")
}

func TestStartLogin_ANewAccountSessionOfAnAccountTheplaceHoldsFails(t *testing.T) {
	s, h, _, _ := signInPlace(t, "second")
	before := ids(t, s)
	_, err := s.StartLogin(context.Background(), "codex", v1alpha1.NewAccount)
	require.NoError(t, err)
	close(h.run.authorised)
	session := finish(t, s, v1alpha1.SessionFailed)
	assert.Equal(t, "the place already holds this account", session.Message)
	assert.Equal(t, before, ids(t, s))
}

func TestStartLogin_ASessionOfAnExpiredAccountSignsItInAgainAndOfAnotherAccountFails(t *testing.T) {
	s, h, second, _ := signInPlace(t, "second")
	require.NoError(t, s.opts.Accounts.Expire("codex", second))
	_, err := s.StartLogin(context.Background(), "codex", second)
	require.NoError(t, err)
	close(h.run.authorised)
	finish(t, s, v1alpha1.SessionSucceeded)
	list, err := s.Accounts("codex")
	require.NoError(t, err)
	for _, a := range list {
		if a.ID == second {
			assert.Equal(t, "ready", a.State, "ACCT-5: the account is ready again")
		}
	}

	// Control: a login of another person than the account's is refused and changes nothing.
	s2, h2, second2, _ := signInPlace(t, "somebody-else")
	require.NoError(t, s2.opts.Accounts.Expire("codex", second2))
	_, err = s2.StartLogin(context.Background(), "codex", second2)
	require.NoError(t, err)
	close(h2.run.authorised)
	session := finish(t, s2, v1alpha1.SessionFailed)
	assert.Equal(t, "the login is of another account than the one signed in again", session.Message)
	list, err = s2.Accounts("codex")
	require.NoError(t, err)
	for _, a := range list {
		if a.ID == second2 {
			assert.Equal(t, "expired", a.State)
		}
	}
}

func TestStartLogin_RefusesAnAccountItCannotSignIn(t *testing.T) {
	s, _, _, _ := signInPlace(t, "third")
	_, err := s.StartLogin(context.Background(), "codex", "no-such-account")
	assert.ErrorIs(t, err, ErrNotFound)
	assert.Nil(t, sessionState(t, s), "a refusal starts no session")

	// A harness that keeps no accounts.
	s.logins["claude-code"] = &login{Login: v1alpha1.Login{Harness: "claude-code"}, harness: &claudeStub{}}
	_, err = s.StartLogin(context.Background(), "claude-code", v1alpha1.NewAccount)
	assert.ErrorIs(t, err, ErrNotFound)

	// An engine of accounts whose harness cannot sign one in.
	s.logins["codex"].harness = &claudeStubNamed{claudeStub{}, "codex"}
	_, err = s.StartLogin(context.Background(), "codex", v1alpha1.NewAccount)
	assert.ErrorIs(t, err, ErrInvalidRequest)

	// Control: the engine's own login still starts.
	_, err = s.StartLogin(context.Background(), "codex", "")
	assert.NoError(t, err)
}

type claudeStub struct{}

func (*claudeStub) Harness() string { return "claude-code" }
func (*claudeStub) Check(context.Context) (LoginFinding, error) {
	return LoginFinding{}, nil
}

func (*claudeStub) Verify(context.Context) (LoginFinding, error) {
	return LoginFinding{}, nil
}

func (*claudeStub) SignIn(context.Context) (LoginSignIn, error) {
	return &accountRun{authorised: make(chan struct{}), ended: make(chan struct{})}, nil
}

type claudeStubNamed struct {
	claudeStub
	name string
}

func (c *claudeStubNamed) Harness() string { return c.name }

func TestStartLogin_AClaudeSignInAnswersAClearErrorThatNamesTheIssue(t *testing.T) {
	s, _, _, _ := signInPlace(t, "second")
	for _, account := range []string{"", v1alpha1.NewAccount} {
		_, err := s.StartLogin(context.Background(), "claude-code", account)
		require.ErrorIs(t, err, ErrInvalidRequest)
		assert.Contains(t, err.Error(), "garamsh/garam#2738")
	}
}
