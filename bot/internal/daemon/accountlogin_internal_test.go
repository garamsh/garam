package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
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

// claudeSignerStub stands in for Claude Code's sign-in: it records the folder it was started in and
// finishes when the person does.
type claudeSignerStub struct {
	dir  string
	run  *accountRun
	fail bool
}

func (c *claudeSignerStub) SignInFolder(_ context.Context, dir string) (LoginSignIn, error) {
	c.dir = dir
	c.run = &accountRun{authorised: make(chan struct{}), ended: make(chan struct{})}

	return c.run, nil
}

func claudeSignInPlace(t *testing.T) (*service, *claudeSignerStub, *accounts.Store) {
	t.Helper()
	dir := t.TempDir()
	store := accounts.Open("", nil).WithClaude("", filepath.Join(dir, "claude"))
	stub := &claudeSignerStub{}
	opts := Options{
		StateDir:        filepath.Join(dir, "state"),
		DeclarationsDir: filepath.Join(dir, "declarations"),
		BindingsDir:     filepath.Join(dir, "bindings"),
		Accounts:        store,
		ClaudeSigner:    stub,
		LoginOwners:     []int{1000},
	}
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	require.NoError(t, os.MkdirAll(opts.BindingsDir, 0o700))
	svc, err := NewService(opts)
	require.NoError(t, err)

	return svc.(*service), stub, store
}

type failingSigner struct{ dir string }

func (f *failingSigner) SignInFolder(_ context.Context, dir string) (LoginSignIn, error) {
	f.dir = dir

	return nil, errors.New("Claude Code's sign-in showed no address in time")
}

func TestStartLogin_AClaudeSignInThatStartsNothingRemovesItsFolderAndSaysWhy(t *testing.T) {
	s, _, store := claudeSignInPlace(t)
	failing := &failingSigner{}
	s.opts.ClaudeSigner = failing
	_, err := s.StartLogin(context.Background(), "claude-code", v1alpha1.NewAccount)
	require.NoError(t, err)
	session := claudeSession(t, s, v1alpha1.SessionFailed)
	assert.Equal(t, "Claude Code's sign-in showed no address in time", session.Message)
	assert.NoDirExists(t, failing.dir)
	list, err := store.List("claude-code")
	require.NoError(t, err)
	assert.Empty(t, list)
}

func claudeSession(t *testing.T, s *service, state string) *v1alpha1.LoginSession {
	t.Helper()
	require.Eventually(t, func() bool {
		l, err := s.Login("claude-code")
		return err == nil && l.Session != nil && l.Session.State == state
	}, 5*time.Second, 10*time.Millisecond)
	l, _ := s.Login("claude-code")

	return l.Session
}

func TestStartLogin_ANewClaudeAccountMakesItsFolderAndRunsClaudeCodesLoginThere(t *testing.T) {
	s, stub, store := claudeSignInPlace(t)
	l, err := s.StartLogin(context.Background(), "claude-code", v1alpha1.NewAccount)
	require.NoError(t, err)
	assert.NotNil(t, l.Session)
	claudeSession(t, s, v1alpha1.SessionWaitingForCode)

	list, err := store.List("claude-code")
	require.NoError(t, err)
	assert.Empty(t, list, "the account is not listed, so no Bot moves to it, while it is signed in to")
	info, err := os.Stat(stub.dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())

	close(stub.run.authorised)
	claudeSession(t, s, v1alpha1.SessionSucceeded)
	list, err = store.List("claude-code")
	require.NoError(t, err)
	require.Len(t, list, 1, "a completed sign-in lists the account")
	assert.Equal(t, filepath.Join(store.Dir("claude-code"), list[0].ID), stub.dir, "the run was in the account's own folder")
	assert.DirExists(t, stub.dir, "the session end that follows a completed sign-in removes nothing")
}

func TestStartLogin_AClaudeSignInThatDoesNotCompleteRemovesTheFolderItMade(t *testing.T) {
	s, stub, store := claudeSignInPlace(t)
	_, err := s.StartLogin(context.Background(), "claude-code", v1alpha1.NewAccount)
	require.NoError(t, err)
	claudeSession(t, s, v1alpha1.SessionWaitingForCode)

	l, err := s.CancelLogin("claude-code", "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionCancelled, l.Session.State)
	_, statErr := os.Stat(stub.dir)
	assert.True(t, os.IsNotExist(statErr), "the folder a cancelled sign-in made is removed")
	list, err := store.List("claude-code")
	require.NoError(t, err)
	assert.Empty(t, list)
}

func TestStartLogin_AHeldClaudeAccountSignsInAgainInItsFolderAndKeepsItWhenCancelled(t *testing.T) {
	s, stub, store := claudeSignInPlace(t)
	made, err := store.Create("Work")
	require.NoError(t, err)
	_, err = s.StartLogin(context.Background(), "claude-code", made.ID)
	require.NoError(t, err)
	claudeSession(t, s, v1alpha1.SessionWaitingForCode)
	assert.Equal(t, filepath.Join(store.Dir("claude-code"), made.ID), stub.dir)
	_, err = s.CancelLogin("claude-code", "")
	require.NoError(t, err)
	_, statErr := os.Stat(stub.dir)
	assert.NoError(t, statErr, "a folder that was held stays")

	_, err = s.StartLogin(context.Background(), "claude-code", "no-such-account")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestClaudeLogin_IsNotAStoreTheDaemonReadsAndBlocksNoBot(t *testing.T) {
	s, _, _ := claudeSignInPlace(t)
	l, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginUnknown, l.State)
	s.checkLogins(context.Background())
	l, err = s.Login("claude-code")
	require.NoError(t, err)
	assert.Nil(t, l.CheckedAt, "no check or verification runs for it: the daemon reads no Claude login")
	s.mu.Lock()
	defer s.mu.Unlock()
	assert.False(t, s.loginBlocksLocked(&declaration.Bot{Spec: declaration.BotSpec{Agent: declaration.Agent{Harness: "claude-code"}}}))
}

func TestStartLogin_APlaceWithoutClaudeAccountsRunsNoClaudeSignIn(t *testing.T) {
	s, _, _, _ := signInPlace(t, "second")
	_, err := s.StartLogin(context.Background(), "claude-code", v1alpha1.NewAccount)
	require.ErrorIs(t, err, ErrInvalidRequest)
}

func TestGatewayHostsOf_OnlyASubscriptionClaudeBotsMachineGetsTheFourHosts(t *testing.T) {
	served := workspace.Capabilities{GatewayHosts: true}
	sub := AccessBot{Harness: "claude-code", AuthKind: v1alpha1.AuthKindSubscription}
	assert.Equal(t, []string{"api.anthropic.com:443", "claude.ai:443", "console.anthropic.com:443", "platform.claude.com:443"}, gatewayHostsOf(sub, served))
	assert.Nil(t, gatewayHostsOf(AccessBot{Harness: "claude-code", AuthKind: v1alpha1.AuthKindAPIKey}, served), "an API-key bot goes through the LLM gateway")
	assert.Nil(t, gatewayHostsOf(sub, workspace.Capabilities{}), "a provider with no destination list takes none")
	assert.Nil(t, gatewayHostsOf(AccessBot{Harness: "codex", AuthKind: v1alpha1.AuthKindSubscription}, served), "another harness's bot reaches nothing of Anthropic's")
	got := gatewayHostsOf(sub, served)
	got[0] = "changed"
	assert.Equal(t, "api.anthropic.com:443", ClaudeSubscriptionHosts[0], "the list is a copy")
}

func TestAccessBot_AClaudeBotIsSubscriptionWhereThePlaceKeepsClaudeAccountsAndAPIKeyWhereItDoesNot(t *testing.T) {
	const bot = `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"kai"},"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"}}}`
	for name, withAccounts := range map[string]bool{"subscription": true, "apiKey": false} {
		var s *service
		if withAccounts {
			s, _, _ = claudeSignInPlace(t)
		} else {
			s, _, _, _ = signInPlace(t, "x")
		}
		_, _, err := s.PutObject(v1alpha1.KindBot, "kai", []byte(bot), Precondition{})
		require.NoError(t, err)
		s.SetHost(v1alpha1.HostRunning, "instance-1", "")
		got, ok, err := s.AccessBot("kai")
		require.NoError(t, err)
		require.True(t, ok, name)
		want := v1alpha1.AuthKindAPIKey
		if withAccounts {
			want = v1alpha1.AuthKindSubscription
		}
		assert.Equal(t, want, got.AuthKind, name)
	}
}
