package daemon_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// fakeClaude stands in for the engine on its login folders (bot ADR 0109). Its sign-in is a device one,
// which prints an address and ends by itself once the person finishes.
type fakeClaude struct {
	daemon.LoginEngine // what the guard asks of no other method is a panic
	nextURL            string
	run                *deviceSignIn
	mu                 sync.Mutex
	file               hostworkspace.LoginFile
}

func (c *fakeClaude) Takes(context.Context, string) error { return nil }

func (c *fakeClaude) Confines(context.Context, string) error { return nil }

func (c *fakeClaude) Confined(string) (error, bool) { return nil, true } //nolint:revive // as daemon.LoginEngine has it

func (c *fakeClaude) DropSignIns(context.Context, string, func(string) bool) error { return nil }

func (c *fakeClaude) Running(context.Context, string, string) ([]string, error) { return nil, nil }

func (c *fakeClaude) Stop(context.Context, string, string) error { return nil }

func (c *fakeClaude) File(context.Context, string, string) (hostworkspace.LoginFile, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.file.Present {
		return c.file, hostworkspace.ErrNoLogin
	}
	return c.file, nil
}

func (c *fakeClaude) Owner(context.Context, string, string, daemon.OwnerQuestion) (daemon.LoginOwner, error) {
	return daemon.LoginOwner{ID: "the person"}, nil
}

func (c *fakeClaude) SignIn(_ context.Context, _, _, _ string, hooks daemon.LoginSignInHooks) (daemon.LoginSignIn, error) {
	address := cmp.Or(c.nextURL, "https://claude.ai/oauth/authorize?state=test")
	c.nextURL = ""
	c.run = &deviceSignIn{engine: c, hooks: hooks, address: address, authorised: make(chan error, 1), ended: make(chan struct{})}
	return c.run, nil
}

// deviceSignIn is one run of fakeClaude (LOGIN-10).
type deviceSignIn struct {
	engine     *fakeClaude
	hooks      daemon.LoginSignInHooks
	once       sync.Once
	address    string
	authorised chan error
	ended      chan struct{}
}

func (s *deviceSignIn) URL() string      { return s.address }
func (s *deviceSignIn) UserCode() string { return "" }
func (s *deviceSignIn) Code(string) error {
	return errors.New("a device sign-in takes no code")
}

func (s *deviceSignIn) End() {
	s.once.Do(func() {
		_ = s.hooks.Ended(false)
		close(s.ended)
	})
}

func (s *deviceSignIn) Wait(verifying func()) error {
	select {
	case err := <-s.authorised:
		if err != nil {
			s.End()
			return err
		}
		verifying()
		s.once.Do(func() {
			err = errors.Join(s.hooks.Place(func() error {
				s.engine.mu.Lock()
				defer s.engine.mu.Unlock()
				s.engine.file.Present, s.engine.file.Inode = true, s.engine.file.Inode+1
				return nil
			}), s.hooks.Ended(true))
		})
		return err
	case <-s.ended:
		return errors.New("the sign-in ended")
	}
}

// loginFixture starts a place whose Bots run on login folders, and that serves the sign-ins to them.
func loginFixture(t *testing.T) (*fixture, *fakeClaude, daemon.Service) {
	t.Helper()
	f := newFixture(t)
	f.opts.Accounts = accounts.Open(nil).WithLogins(daemon.AccountsDir(f.opts.StateDir), filepath.Join(f.opts.StateDir, "logins"))
	f.opts.LoginOwners = []int{1000}
	svc := f.start(t)
	c := &fakeClaude{}
	guard, err := daemon.NewLoginGuard(daemon.LoginGuardOptions{
		StateDir: f.opts.StateDir, Engine: c, Held: func(string, string) string { return "" },
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = guard.Close() })
	svc.SetLoginFolders(&daemon.WorkspaceProvider{Guard: guard})
	require.Eventually(t, func() bool { return mustLogin(t, svc, "claude-code").State == v1alpha1.LoginMissing }, 5*time.Second, 5*time.Millisecond)
	return f, c, svc
}

func TestLogins_AnswerEachAndRefuseAnUnknownHarness(t *testing.T) {
	_, _, svc := loginFixture(t)
	logins := svc.Logins()
	require.Len(t, logins, 2)
	assert.Equal(t, "claude-code", logins[0].Harness)
	assert.Equal(t, "codex", logins[1].Harness)
	assert.Equal(t, v1alpha1.LoginMissing, logins[0].State)
	assert.Equal(t, logins[0], mustLogin(t, svc, "claude-code"))
	_, err := svc.Login("opencode")
	assert.ErrorIs(t, err, daemon.ErrNotFound, "LOGIN-1")
	_, err = svc.StartLogin(context.Background(), "opencode", "", "")
	assert.ErrorIs(t, err, daemon.ErrNotFound, "LOGIN-1")
}

func TestLogins_APlaceThatRunsNoClaudeSignInKeepsNoLogin(t *testing.T) {
	f := newFixture(t)
	f.opts.LoginOwners = []int{1000}
	svc := f.start(t)
	assert.Empty(t, svc.Logins(), "LOGIN-1")
	_, err := svc.StartLogin(context.Background(), "claude-code", "", "")
	assert.ErrorIs(t, err, daemon.ErrClaudeSignIn)
}

func TestLogins_ASignInShowsTheAddressAndEndsByItself(t *testing.T) {
	_, c, svc := loginFixture(t)
	l, err := svc.StartLogin(context.Background(), "claude-code", "", "")
	require.NoError(t, err)
	require.NotNil(t, l.Session)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State, "LOGIN-10")
	assert.Equal(t, "https://claude.ai/oauth/authorize?state=test", l.Session.URL, "LOGIN-5")
	require.NotNil(t, l.Session.ExpiresAt, "LOGIN-3")

	_, err = svc.StartLogin(context.Background(), "claude-code", "", "")
	assert.ErrorIs(t, err, daemon.ErrLoginInProgress, "LOGIN-4")
	_, err = svc.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "a-code")
	assert.ErrorIs(t, err, daemon.ErrLoginNotWaiting, "LOGIN-10: a device session takes no code")

	c.run.authorised <- nil
	l = eventually(t, svc, v1alpha1.SessionSucceeded)
	assert.Empty(t, l.Session.UserCode, "LOGIN-3")
	assert.Empty(t, l.Session.URL, "LOGIN-3")
	assert.Equal(t, v1alpha1.LoginLoggedIn, l.State, "LOGIN-2")
}

func TestLogins_ASignInThatFailsSaysWhy(t *testing.T) {
	_, c, svc := loginFixture(t)
	_, err := svc.StartLogin(context.Background(), "claude-code", "", "")
	require.NoError(t, err)
	c.run.authorised <- errors.New("no sign-in in the account's folder is reported by Claude Code")
	l := eventually(t, svc, v1alpha1.SessionFailed)
	assert.Equal(t, "no sign-in in the account's folder is reported by Claude Code", l.Session.Message)
}

func TestLogins_SessionAnswersHTTPSAlone(t *testing.T) {
	_, c, svc := loginFixture(t)
	c.nextURL = "http://claude.ai/oauth/authorize"
	l, err := svc.StartLogin(context.Background(), "claude-code", "", "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionFailed, l.Session.State, "LOGIN-5")
	assert.Empty(t, l.Session.URL, "LOGIN-5")
}

func TestLogins_CancelAndExpire(t *testing.T) {
	f, c, svc := loginFixture(t)
	_, err := svc.StartLogin(context.Background(), "claude-code", "", "")
	require.NoError(t, err)
	first := c.run
	cancelled, err := svc.CancelLogin("claude-code", "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionCancelled, cancelled.Session.State, "LOGIN-8")
	select {
	case <-first.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("a cancel did not end the run")
	}
	again, err := svc.CancelLogin("claude-code", "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionCancelled, again.Session.State, "an ended session is left as it is (LOGIN-8)")

	l, err := svc.StartLogin(context.Background(), "claude-code", "", "")
	require.NoError(t, err)
	require.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State)
	f.clock.Add(v1alpha1.CodeWait)
	expired, err := svc.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionExpired, expired.Session.State, "LOGIN-8")
}

func TestLogins_ReportTheAuthKind(t *testing.T) {
	_, _, svc := loginFixture(t)
	entry := putBot(t, svc, "mira", "", "Game Lead")
	assert.Equal(t, v1alpha1.AuthKindSubscription, entry.AuthKind, "OBJ-9")
	other := fmt.Sprintf(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"nova"},` +
		`"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"opencode"}}}`)
	entry, _, err := svc.PutObject(v1alpha1.KindBot, "nova", []byte(other), daemon.Precondition{})
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.AuthKindAPIKey, entry.AuthKind, "OBJ-9")
}

// codeSigner signs a Bot's workspace in with a run that takes the code the person pasted (LOGIN-11).
type codeSigner struct{}

func (codeSigner) Prepare(context.Context, string) (func(context.Context) (daemon.LoginSignIn, error), error) {
	return func(context.Context) (daemon.LoginSignIn, error) { return codeRun{}, nil }, nil
}

type codeRun struct{}

func (codeRun) URL() string { return "https://claude.ai/oauth/authorize?code=true" }
func (codeRun) Code(code string) error {
	if code != "the-code" {
		return errors.New("the workspace was not reported signed in after the code")
	}
	return nil
}
func (codeRun) End() {}

func TestLogins_ABotsSignInTakesOneCode(t *testing.T) {
	_, _, svc := loginFixture(t)
	putBot(t, svc, "mira", "", "Game Lead")
	svc.SetWorkspaceSigner(codeSigner{})
	l, err := svc.StartBotLogin(context.Background(), "claude-code", "mira")
	require.NoError(t, err)
	require.NotNil(t, l.Session)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State, "LOGIN-11")

	for _, bad := range []string{"", strings.Repeat("c", v1alpha1.MaxLoginCode+1), "one\ntwo"} {
		_, err = svc.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, bad)
		assert.ErrorIs(t, err, daemon.ErrInvalidRequest, "LOGIN-6")
	}
	_, err = svc.AnswerLoginCode(context.Background(), "claude-code", "00000000-0000-4000-8000-000000000000", "the-code")
	assert.ErrorIs(t, err, daemon.ErrLoginNotWaiting, "LOGIN-6")

	answered, err := svc.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "the-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionSucceeded, answered.Session.State, "LOGIN-6")
	assert.Empty(t, answered.Session.URL, "LOGIN-3")
	assert.Equal(t, v1alpha1.LoginMissing, answered.State, "a Bot's sign-in changes nothing of the place's login (LOGIN-11)")

	_, err = svc.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "the-code")
	assert.ErrorIs(t, err, daemon.ErrLoginNotWaiting, "LOGIN-6")
}

func mustLogin(t *testing.T, svc daemon.Service, harness string) v1alpha1.Login {
	t.Helper()
	l, err := svc.Login(harness)
	require.NoError(t, err)
	return l
}

func eventually(t *testing.T, svc daemon.Service, state string) v1alpha1.Login {
	t.Helper()
	var l v1alpha1.Login
	require.Eventually(t, func() bool {
		l = mustLogin(t, svc, "claude-code")
		return l.Session != nil && l.Session.State == state
	}, 5*time.Second, 10*time.Millisecond)
	return l
}
