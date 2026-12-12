package daemon_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// fakeHarness is a harness's own login, as a test drives it (LOGIN-2, LOGIN-4). Its store holds no
// token until a session writes one.
type fakeHarness struct {
	nextURL string
	code    string
	// run is the latest session's run.
	run *fakeSignIn
	// hold makes a session's write wait for release, as a write in progress does.
	hold bool
}

func (h *fakeHarness) Harness() string { return "claude-code" }

func (h *fakeHarness) Check(context.Context) (daemon.LoginFinding, error) {
	return daemon.LoginFinding{Token: daemon.TokenNone}, nil
}

func (h *fakeHarness) Verify(context.Context) (daemon.LoginFinding, error) {
	return daemon.LoginFinding{Token: daemon.TokenNone}, nil
}

func (h *fakeHarness) SignIn(context.Context) (daemon.LoginSignIn, error) {
	address := h.nextURL
	h.nextURL = ""
	if address == "" {
		address = "https://login.example/authorize?state=test"
	}
	h.code = "the-code"
	h.run = &fakeSignIn{harness: h, address: address, writing: make(chan struct{}), release: make(chan struct{})}
	return h.run, nil
}

// fakeSignIn is one session of a fakeHarness.
type fakeSignIn struct {
	harness *fakeHarness
	address string
	// writing is closed once the session's write begins; release lets a held write end.
	writing chan struct{}
	release chan struct{}
	began   atomic.Bool
}

func (s *fakeSignIn) URL() string { return s.address }

func (s *fakeSignIn) Code(code string) (string, error) {
	if code != s.harness.code {
		return "", errors.New("the provider refused the code")
	}
	s.began.Store(true)
	close(s.writing)
	if s.harness.hold {
		<-s.release
	}
	return "digest-of-the-new-token", nil
}

// End cancels the run, unless its write has begun (LOGIN-8).
func (s *fakeSignIn) End() bool { return !s.began.Load() }

// loginFixture starts a place that keeps the fake harness's login.
func loginFixture(t *testing.T) (*fixture, *fakeHarness, daemon.Service) {
	t.Helper()
	f := newFixture(t)
	h := &fakeHarness{}
	f.opts.LoginHarnesses = []daemon.LoginHarness{h}
	f.opts.LoginOwners = []int{1000}
	return f, h, f.start(t)
}

func TestLogins_AnswerEachAndRefuseAnUnknownHarness(t *testing.T) {
	_, _, svc := loginFixture(t)
	logins := svc.Logins()
	require.Len(t, logins, 1)
	assert.Equal(t, "claude-code", logins[0].Harness)
	assert.NotEmpty(t, logins[0].State, "LOGIN-1")
	assert.Equal(t, logins[0], mustLogin(t, svc, "claude-code"))
	_, err := svc.Login("codex")
	assert.ErrorIs(t, err, daemon.ErrNotFound, "LOGIN-1")
	_, err = svc.StartLogin(context.Background(), "codex", "")
	assert.ErrorIs(t, err, daemon.ErrNotFound, "LOGIN-1")
}

func TestLogins_SignInTakesOneCode(t *testing.T) {
	_, _, svc := loginFixture(t)
	l, err := svc.StartLogin(context.Background(), "claude-code", "")
	require.NoError(t, err)
	require.NotNil(t, l.Session)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State, "LOGIN-4")
	assert.Equal(t, "https://login.example/authorize?state=test", l.Session.URL, "LOGIN-5")
	require.NotNil(t, l.Session.ExpiresAt, "LOGIN-3")

	_, err = svc.StartLogin(context.Background(), "claude-code", "")
	assert.ErrorIs(t, err, daemon.ErrLoginInProgress, "LOGIN-4")

	for _, bad := range []string{"", strings.Repeat("c", v1alpha1.MaxLoginCode+1), "one\ntwo"} {
		_, err = svc.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, bad)
		assert.ErrorIs(t, err, daemon.ErrInvalidRequest, "LOGIN-6")
	}
	_, err = svc.AnswerLoginCode(context.Background(), "claude-code", "00000000-0000-4000-8000-000000000000", "the-code")
	assert.ErrorIs(t, err, daemon.ErrLoginNotWaiting, "LOGIN-6")
	assert.Equal(t, v1alpha1.SessionWaitingForCode, mustLogin(t, svc, "claude-code").Session.State, "LOGIN-6")

	l, err = svc.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "the-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionSucceeded, l.Session.State, "LOGIN-6")
	assert.Empty(t, l.Session.URL, "LOGIN-3")
	assert.Equal(t, v1alpha1.LoginLoggedIn, l.State, "LOGIN-4")
	assert.Equal(t, l.Session, mustLogin(t, svc, "claude-code").Session, "LOGIN-1")

	_, err = svc.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "the-code")
	assert.ErrorIs(t, err, daemon.ErrLoginNotWaiting, "LOGIN-6")
}

func TestLogins_RefusedCodeFailsTheSessionAndLeavesTheLogin(t *testing.T) {
	_, _, svc := loginFixture(t)
	require.NoError(t, svc.SetLoginState("claude-code", v1alpha1.LoginExpired, ""))
	l, err := svc.StartLogin(context.Background(), "claude-code", "")
	require.NoError(t, err)
	l, err = svc.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "wrong-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionFailed, l.Session.State, "LOGIN-6")
	assert.Equal(t, v1alpha1.LoginExpired, l.State, "a session that fails leaves the login (LOGIN-4)")
}

func TestLogins_SessionAnswersHTTPSAlone(t *testing.T) {
	_, h, svc := loginFixture(t)
	h.nextURL = "http://login.example/authorize"
	l, err := svc.StartLogin(context.Background(), "claude-code", "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionFailed, l.Session.State, "LOGIN-5")
	assert.Empty(t, l.Session.URL, "LOGIN-5")
}

func TestLogins_CancelAndExpire(t *testing.T) {
	f, _, svc := loginFixture(t)
	_, err := svc.StartLogin(context.Background(), "claude-code", "")
	require.NoError(t, err)
	cancelled, err := svc.CancelLogin("claude-code", "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionCancelled, cancelled.Session.State, "LOGIN-8")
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

func TestLogins_ACancelOnceTheWriteBeganEndsAsTheWriteDoes(t *testing.T) {
	_, h, svc := loginFixture(t)
	h.hold = true
	l, err := svc.StartLogin(context.Background(), "claude-code", "")
	require.NoError(t, err)
	answered := make(chan v1alpha1.Login)
	go func() {
		l, _ := svc.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "the-code")
		answered <- l
	}()
	<-h.run.writing

	// The store is being written: a cancel no longer stops the session, and does not report a
	// cancel the store did not see (LOGIN-8).
	during, err := svc.CancelLogin("claude-code", "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionVerifying, during.Session.State, "LOGIN-8")

	close(h.run.release)
	after := <-answered
	assert.Equal(t, v1alpha1.SessionSucceeded, after.Session.State, "the session ends as its write does (LOGIN-8)")
	assert.Equal(t, v1alpha1.LoginLoggedIn, after.State)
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

func TestLogins_AWaitForTheLoginHoldsTheBotUnavailable(t *testing.T) {
	_, _, svc := loginFixture(t)
	entry := putBot(t, svc, "mira", "", "Game Lead")
	svc.SetHost(v1alpha1.HostRunning, "instance-1", "")
	require.NoError(t, svc.ReportAvailability("instance-1", "mira", hosting.Report{
		Available: true, Reason: hosting.ReasonAvailable, ObservedGeneration: objectOf(t, entry).Metadata.Generation,
	}))
	_, reason, _, ok := availableOf(t, getBot(t, svc, "mira"))
	require.True(t, ok)
	assert.Equal(t, "WaitingForGateway", reason, "a Bot whose login is not signed in is not available (garam-bot#1449)")

	require.NoError(t, svc.SetLoginState("claude-code", v1alpha1.LoginLoggedIn, "person@example"))
	status, reason, _, ok := availableOf(t, getBot(t, svc, "mira"))
	require.True(t, ok)
	assert.Equal(t, "True", status, "a Bot whose login is signed in reports what its host does (DMN-2)")
	assert.Equal(t, hosting.ReasonAvailable, reason)
}

func mustLogin(t *testing.T, svc daemon.Service, harness string) v1alpha1.Login {
	t.Helper()
	l, err := svc.Login(harness)
	require.NoError(t, err)
	return l
}

// availableOf is a Bot entry's Available condition, and false where it has none.
func availableOf(t *testing.T, e v1alpha1.Entry) (status, reason, message string, ok bool) {
	t.Helper()
	for _, c := range objectOf(t, e).Status.Conditions {
		if c.Type == v1alpha1.ConditionAvailable {
			return c.Status, c.Reason, c.Message, true
		}
	}
	return "", "", "", false
}

// deviceHarness is a harness whose sign-in is a device sign-in (LOGIN-10): the person types a code
// at the address, and the run ends by itself.
type deviceHarness struct {
	name string
	run  *deviceSignIn
}

func (h *deviceHarness) Harness() string { return h.name }
func (h *deviceHarness) Check(context.Context) (daemon.LoginFinding, error) {
	return daemon.LoginFinding{Token: daemon.TokenNone}, nil
}

func (h *deviceHarness) Verify(context.Context) (daemon.LoginFinding, error) {
	return daemon.LoginFinding{Token: daemon.TokenNone}, nil
}

func (h *deviceHarness) SignIn(context.Context) (daemon.LoginSignIn, error) {
	h.run = &deviceSignIn{authorised: make(chan error, 1), ended: make(chan struct{})}
	return h.run, nil
}

type deviceSignIn struct {
	authorised chan error
	ended      chan struct{}
}

func (s *deviceSignIn) URL() string      { return "https://auth.example/device" }
func (s *deviceSignIn) UserCode() string { return "WXYZ-12345" }
func (s *deviceSignIn) Code(string) (string, error) {
	return "", errors.New("a device sign-in takes no code")
}

func (s *deviceSignIn) End() bool {
	select {
	case <-s.ended:
	default:
		close(s.ended)
	}
	return true
}

func (s *deviceSignIn) Wait(verifying func()) (string, error) {
	select {
	case err := <-s.authorised:
		if err != nil {
			return "", err
		}
		verifying()
		return "digest-of-the-device-login", nil
	case <-s.ended:
		return "", errors.New("the sign-in ended")
	}
}

func deviceFixture(t *testing.T) (*deviceHarness, daemon.Service) {
	t.Helper()
	f := newFixture(t)
	h := &deviceHarness{name: "codex"}
	f.opts.LoginHarnesses = []daemon.LoginHarness{h}
	f.opts.LoginOwners = []int{1000}
	return h, f.start(t)
}

func eventually(t *testing.T, svc daemon.Service, state string) v1alpha1.Login {
	t.Helper()
	var l v1alpha1.Login
	require.Eventually(t, func() bool {
		l = mustLogin(t, svc, "codex")
		return l.Session != nil && l.Session.State == state
	}, 5*time.Second, 10*time.Millisecond)
	return l
}

func TestLogins_ADeviceSignInShowsItsCodeAndEndsByItself(t *testing.T) {
	h, svc := deviceFixture(t)
	l, err := svc.StartLogin(context.Background(), "codex", "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State, "LOGIN-10")
	assert.Equal(t, "WXYZ-12345", l.Session.UserCode, "LOGIN-10")
	assert.Equal(t, "https://auth.example/device", l.Session.URL, "LOGIN-5")

	_, err = svc.AnswerLoginCode(context.Background(), "codex", l.Session.ID, "WXYZ-12345")
	assert.ErrorIs(t, err, daemon.ErrLoginNotWaiting, "LOGIN-10: a device session takes no code")

	h.run.authorised <- nil
	l = eventually(t, svc, v1alpha1.SessionSucceeded)
	assert.Empty(t, l.Session.UserCode, "LOGIN-3")
	assert.Empty(t, l.Session.URL, "LOGIN-3")
	assert.Equal(t, v1alpha1.LoginLoggedIn, l.State, "LOGIN-4")
}

func TestLogins_ADeviceSignInThatFailsLeavesTheLogin(t *testing.T) {
	h, svc := deviceFixture(t)
	_, err := svc.StartLogin(context.Background(), "codex", "")
	require.NoError(t, err)
	h.run.authorised <- errors.New("the provider refused the login")
	l := eventually(t, svc, v1alpha1.SessionFailed)
	assert.Equal(t, "the provider refused the login", l.Session.Message)
	assert.NotEqual(t, v1alpha1.LoginLoggedIn, l.State)
}

func TestLogins_CancellingADeviceSignInEndsItsRun(t *testing.T) {
	h, svc := deviceFixture(t)
	_, err := svc.StartLogin(context.Background(), "codex", "")
	require.NoError(t, err)
	l, err := svc.CancelLogin("codex", "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionCancelled, l.Session.State, "LOGIN-8")
	select {
	case <-h.run.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the run was not ended")
	}
	assert.Equal(t, v1alpha1.SessionCancelled, mustLogin(t, svc, "codex").Session.State, "a late end does not rewrite the session")
}
