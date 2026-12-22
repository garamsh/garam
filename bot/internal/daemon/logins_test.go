package daemon_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// fakeClaude stands in for Claude Code's own `claude auth login` (bot ADR 0077): a device sign-in that
// prints an address and ends by itself once the person finishes the login. Nothing it writes is read.
type fakeClaude struct {
	nextURL string
	// dir is the folder the latest run was started in.
	dir string
	run *deviceSignIn
	// status is what Claude Code reports of any folder.
	status string
}

func (c *fakeClaude) SignInFolder(_ context.Context, dir string) (daemon.LoginSignIn, error) {
	address := c.nextURL
	c.nextURL = ""
	if address == "" {
		address = "https://claude.ai/oauth/authorize?state=test"
	}
	c.dir = dir
	c.run = &deviceSignIn{address: address, authorised: make(chan error, 1), ended: make(chan struct{})}
	return c.run, nil
}

// Status is the answer a test sets; a fake that is set none answers unknown.
func (c *fakeClaude) Status(context.Context, string) string {
	return cmp.Or(c.status, v1alpha1.LoginUnknown)
}

// deviceSignIn is one run of fakeClaude (LOGIN-10).
type deviceSignIn struct {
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
	select {
	case <-s.ended:
	default:
		close(s.ended)
	}
}

func (s *deviceSignIn) Wait(verifying func()) error {
	select {
	case err := <-s.authorised:
		if err != nil {
			return err
		}
		verifying()
		return nil
	case <-s.ended:
		return errors.New("the sign-in ended")
	}
}

// loginFixture starts a place that runs Claude Code's own sign-in in the PC's Claude folder and in the
// folders of further accounts.
func loginFixture(t *testing.T) (*fixture, *fakeClaude, daemon.Service) {
	t.Helper()
	f := newFixture(t)
	dir := t.TempDir()
	pc := filepath.Join(dir, "pc-claude")
	require.NoError(t, os.MkdirAll(pc, 0o700))
	c := &fakeClaude{}
	f.opts.Accounts = accounts.Open(nil).WithClaude(pc, filepath.Join(dir, "accounts"))
	f.opts.ClaudeSigner = c
	f.opts.LoginOwners = []int{1000}
	return f, c, f.start(t)
}

func TestLogins_AnswerEachAndRefuseAnUnknownHarness(t *testing.T) {
	_, _, svc := loginFixture(t)
	logins := svc.Logins()
	require.Len(t, logins, 1)
	assert.Equal(t, "claude-code", logins[0].Harness)
	assert.Equal(t, v1alpha1.LoginUnknown, logins[0].State, "the daemon reads no login, so it never finds one (ADR 0097)")
	assert.Equal(t, logins[0], mustLogin(t, svc, "claude-code"))
	_, err := svc.Login("codex")
	assert.ErrorIs(t, err, daemon.ErrNotFound, "LOGIN-1")
	_, err = svc.StartLogin(context.Background(), "codex", "")
	assert.ErrorIs(t, err, daemon.ErrNotFound, "LOGIN-1")
}

func TestLogins_APlaceThatRunsNoClaudeSignInKeepsNoLogin(t *testing.T) {
	f := newFixture(t)
	f.opts.LoginOwners = []int{1000}
	svc := f.start(t)
	assert.Empty(t, svc.Logins(), "LOGIN-1")
	_, err := svc.StartLogin(context.Background(), "claude-code", "")
	assert.ErrorIs(t, err, daemon.ErrClaudeSignIn)
}

func TestLogins_ASignInShowsTheAddressAndEndsByItselfInThePCsFolder(t *testing.T) {
	_, c, svc := loginFixture(t)
	l, err := svc.StartLogin(context.Background(), "claude-code", "")
	require.NoError(t, err)
	require.NotNil(t, l.Session)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State, "LOGIN-10")
	assert.Equal(t, "https://claude.ai/oauth/authorize?state=test", l.Session.URL, "LOGIN-5")
	require.NotNil(t, l.Session.ExpiresAt, "LOGIN-3")
	assert.True(t, strings.HasSuffix(c.dir, "pc-claude"), "the default account is the PC's own folder, got %s", c.dir)

	_, err = svc.StartLogin(context.Background(), "claude-code", "")
	assert.ErrorIs(t, err, daemon.ErrLoginInProgress, "LOGIN-4")
	_, err = svc.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "a-code")
	assert.ErrorIs(t, err, daemon.ErrLoginNotWaiting, "LOGIN-10: a device session takes no code")

	c.run.authorised <- nil
	l = eventually(t, svc, v1alpha1.SessionSucceeded)
	assert.Empty(t, l.Session.UserCode, "LOGIN-3")
	assert.Empty(t, l.Session.URL, "LOGIN-3")
	assert.Equal(t, v1alpha1.LoginUnknown, l.State, "a finished sign-in is not read, so the login stays as it was")
}

func TestLogins_ASignInThatFailsSaysWhy(t *testing.T) {
	_, c, svc := loginFixture(t)
	_, err := svc.StartLogin(context.Background(), "claude-code", "")
	require.NoError(t, err)
	c.run.authorised <- errors.New("no sign-in in the account's folder is reported by Claude Code")
	l := eventually(t, svc, v1alpha1.SessionFailed)
	assert.Equal(t, "no sign-in in the account's folder is reported by Claude Code", l.Session.Message)
}

func TestLogins_SessionAnswersHTTPSAlone(t *testing.T) {
	_, c, svc := loginFixture(t)
	c.nextURL = "http://claude.ai/oauth/authorize"
	l, err := svc.StartLogin(context.Background(), "claude-code", "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionFailed, l.Session.State, "LOGIN-5")
	assert.Empty(t, l.Session.URL, "LOGIN-5")
}

func TestLogins_CancelAndExpire(t *testing.T) {
	f, c, svc := loginFixture(t)
	_, err := svc.StartLogin(context.Background(), "claude-code", "")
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

	l, err := svc.StartLogin(context.Background(), "claude-code", "")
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
		`"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"codex"}}}`)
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
	assert.Equal(t, v1alpha1.LoginUnknown, answered.State, "a Bot's sign-in changes nothing of the place's login (LOGIN-11)")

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
