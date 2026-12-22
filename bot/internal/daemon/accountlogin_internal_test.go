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

// accountRun is a device sign-in that finishes when the test closes authorised (LOGIN-10).
type accountRun struct {
	authorised chan struct{}
	ended      chan struct{}
}

func (r *accountRun) URL() string      { return "https://auth.example/device" }
func (r *accountRun) UserCode() string { return "WXYZ-12345" }
func (r *accountRun) Code(string) error {
	return errors.New("a device sign-in takes no code")
}
func (r *accountRun) End() { close(r.ended) }
func (r *accountRun) Wait(verifying func()) error {
	select {
	case <-r.authorised:
	case <-r.ended:
		return errors.New("the sign-in ended")
	}
	verifying()

	return nil
}

// noClaudeSignInPlace is accountPlace's service: a place that holds Claude accounts but runs no Claude
// sign-in, so it keeps no login.
func noClaudeSignInPlace(t *testing.T) *service {
	t.Helper()
	s, _, _, _, _ := accountPlace(t)

	return s
}

// claudeSignerStub stands in for Claude Code's sign-in: it records the folder it was started in and
// finishes when the person does.
type claudeSignerStub struct {
	dir string
	run *accountRun
	// notInstalled is a PC without Claude Code.
	notInstalled bool
}

func (c *claudeSignerStub) SignInFolder(_ context.Context, dir string) (LoginSignIn, error) {
	c.dir = dir
	c.run = &accountRun{authorised: make(chan struct{}), ended: make(chan struct{})}

	return c.run, nil
}

// Status reports a folder signed in where the test put a credential file in it, and no Claude Code
// where the test says so.
func (c *claudeSignerStub) Status(_ context.Context, dir string) string {
	if c.notInstalled {
		return v1alpha1.LoginNotInstalled
	}
	if _, err := os.Stat(filepath.Join(dir, ".credentials.json")); err != nil {
		return v1alpha1.LoginMissing
	}

	return v1alpha1.LoginLoggedIn
}

func claudeSignInPlace(t *testing.T) (*service, *claudeSignerStub, *accounts.Store) {
	t.Helper()
	dir := t.TempDir()
	store := accounts.Open(nil).WithClaude("", filepath.Join(dir, "claude"))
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

func (f *failingSigner) Status(context.Context, string) string { return v1alpha1.LoginUnknown }

func (f *failingSigner) SignInFolder(_ context.Context, dir string) (LoginSignIn, error) {
	f.dir = dir

	return nil, errors.New("the sign-in of Claude Code showed no address in time")
}

func TestStartLogin_AClaudeSignInThatStartsNothingRemovesItsFolderAndSaysWhy(t *testing.T) {
	s, _, store := claudeSignInPlace(t)
	failing := &failingSigner{}
	s.opts.ClaudeSigner = failing
	_, err := s.StartLogin(context.Background(), "claude-code", v1alpha1.NewAccount)
	require.NoError(t, err)
	session := claudeSession(t, s, v1alpha1.SessionFailed)
	assert.Equal(t, "the sign-in of Claude Code showed no address in time", session.Message)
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
	_, _, err := s.PutObject(v1alpha1.KindBot, "kai", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"kai"},"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"}}}`), Precondition{})
	require.NoError(t, err)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	l, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginMissing, l.State, "Claude Code reports no login in any folder")
	assert.Nil(t, l.CheckedAt, "no check or verification runs for it")
	assert.Equal(t, claudeLoginMessage, l.Message)
	s.mu.Lock()
	defer s.mu.Unlock()
	condition := s.availableLocked(s.objects[v1alpha1.KindBot+"/kai"].value.(*declaration.Bot))
	assert.Equal(t, reasonStarting, condition.Reason, "a login the daemon does not read holds no Bot back: the host's report decides")
}

func TestStartLogin_APlaceWithoutClaudeAccountsRunsNoClaudeSignIn(t *testing.T) {
	s := noClaudeSignInPlace(t)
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
			s = noClaudeSignInPlace(t)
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
