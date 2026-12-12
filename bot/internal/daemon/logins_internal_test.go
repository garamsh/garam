package daemon

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// TestRefuseConnectorLoginOwner holds T-5's connector rule: the uid garam's connector runs as is
// refused as a login owner, and a host without that account refuses nothing (garam-bot#1464).
func TestRefuseConnectorLoginOwner(t *testing.T) {
	was := connectorUIDOf
	t.Cleanup(func() { connectorUIDOf = was })

	connectorUIDOf = func() (int, bool) { return 4242, true }
	assert.ErrorIs(t, RefuseConnectorLoginOwner([]int{1000, 4242}), ErrConnectorOwner)
	assert.NoError(t, RefuseConnectorLoginOwner([]int{1000}))

	connectorUIDOf = func() (int, bool) { return 0, false }
	assert.NoError(t, RefuseConnectorLoginOwner([]int{4242}))
}

// scriptedHarness answers what the store holds and what the provider answers, and counts the
// authenticated calls made, which spend the owner's subscription (LOGIN-2).
type scriptedHarness struct {
	mu       sync.Mutex
	store    LoginFinding
	verdict  LoginVerdict
	reason   string
	checkErr error
	verifies int
	checks   int
}

func (h *scriptedHarness) Harness() string { return "claude-code" }

func (h *scriptedHarness) Check(context.Context) (LoginFinding, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.checks++
	return h.store, h.checkErr
}

func (h *scriptedHarness) Verify(context.Context) (LoginFinding, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.verifies++
	finding := h.store
	if finding.Token == TokenPresent {
		finding.Verdict = h.verdict
		if h.verdict == VerdictInconclusive {
			finding.Reason = h.reason
		}
	}
	return finding, nil
}

func (h *scriptedHarness) SignIn(context.Context) (LoginSignIn, error) { return nil, os.ErrInvalid }

func (h *scriptedHarness) set(store LoginFinding, verdict LoginVerdict) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.store, h.verdict = store, verdict
}

func (h *scriptedHarness) counts() (verifies, checks int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.verifies, h.checks
}

// loginPlace is a place that keeps h's login, on a clock the test moves.
func loginPlace(t *testing.T, h *scriptedHarness) (*service, *time.Time) {
	t.Helper()
	dir := t.TempDir()
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	opts := Options{
		StateDir:        filepath.Join(dir, "state"),
		DeclarationsDir: filepath.Join(dir, "declarations"),
		BindingsDir:     filepath.Join(dir, "bindings"),
		Now:             func() time.Time { return now },
		LoginHarnesses:  []LoginHarness{h},
		LoginOwners:     []int{1000},
	}
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	require.NoError(t, os.MkdirAll(opts.BindingsDir, 0o700))
	svc, err := NewService(opts)
	require.NoError(t, err)
	return svc.(*service), &now
}

var aToken = LoginFinding{Token: TokenPresent, Digest: "aaaa"}

func TestLoginChecks_TheStartVerifiesWithTheProviderAndTheStoreCheckSpendsNothing(t *testing.T) {
	h := &scriptedHarness{store: aToken, verdict: VerdictVerified}
	s, now := loginPlace(t, h)

	before, err := s.Login("claude-code")
	require.NoError(t, err)
	require.Equal(t, v1alpha1.LoginUnknown, before.State, "unknown until a verification (LOGIN-2)")

	s.checkLogins(context.Background())
	l, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginLoggedIn, l.State, "the start's authenticated call signs it in (LOGIN-2)")
	assert.Contains(t, l.Message, "verified by a call of the harness at 2026-12-08T09:00:00Z")
	verifies, _ := h.counts()
	assert.Equal(t, 1, verifies)

	// Every CheckEvery after, the store alone is read: the same token keeps its verdict, and no call
	// spends the subscription (LOGIN-2).
	*now = now.Add(v1alpha1.CheckEvery)
	s.checkLogins(context.Background())
	l, err = s.Login("claude-code")
	require.NoError(t, err)
	verifies, checks := h.counts()
	assert.Equal(t, 1, verifies, "a store check makes no call")
	assert.Equal(t, 1, checks)
	assert.Equal(t, v1alpha1.LoginLoggedIn, l.State)
	assert.Contains(t, l.Message, "verified by a call of the harness at 2026-12-08T09:00:00Z; the store holds the same token")

	// VerifyEvery after the verdict, the provider is asked again.
	*now = now.Add(VerifyEvery)
	s.checkLogins(context.Background())
	verifies, _ = h.counts()
	assert.Equal(t, 2, verifies, "a signed-in login is verified again every VerifyEvery (LOGIN-2)")
}

func TestLoginChecks_ATokenTheProviderRefusesIsExpiredAndNotAskedAgain(t *testing.T) {
	h := &scriptedHarness{store: aToken, verdict: VerdictRefused}
	s, now := loginPlace(t, h)
	s.checkLogins(context.Background())
	l, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginExpired, l.State, "a refused token is expired, whatever `auth status` says (LOGIN-2)")

	// The same dead token is not sent again; a new one in the store is verified.
	*now = now.Add(v1alpha1.CheckEvery)
	s.checkLogins(context.Background())
	verifies, _ := h.counts()
	assert.Equal(t, 1, verifies, "the refused token is not asked about again")

	h.set(LoginFinding{Token: TokenPresent, Digest: "bbbb"}, VerdictVerified)
	*now = now.Add(v1alpha1.CheckEvery)
	s.checkLogins(context.Background())
	s.checkLogins(context.Background())
	l, err = s.Login("claude-code")
	require.NoError(t, err)
	verifies, _ = h.counts()
	assert.Equal(t, 2, verifies, "a token the store gained is verified")
	assert.Equal(t, v1alpha1.LoginLoggedIn, l.State)
}

func TestLoginChecks_NoVerdictKeepsTheLastAndIsTriedAgain(t *testing.T) {
	h := &scriptedHarness{store: aToken, verdict: VerdictInconclusive}
	s, now := loginPlace(t, h)
	s.checkLogins(context.Background())
	l, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginUnknown, l.State, "no verdict since the start is unknown, never loggedIn (LOGIN-2)")
	assert.Contains(t, l.Message, "reached no verdict")

	// It is tried again at the next store check, and a verdict then signs it in.
	h.set(aToken, VerdictVerified)
	*now = now.Add(v1alpha1.CheckEvery)
	s.checkLogins(context.Background())
	s.checkLogins(context.Background())
	l, err = s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginLoggedIn, l.State)

	// A later call that reaches no verdict, such as one the provider's outage stops, keeps loggedIn
	// and says so, and is not retried at every tick.
	h.set(aToken, VerdictInconclusive)
	*now = now.Add(VerifyEvery)
	s.checkLogins(context.Background())
	s.checkLogins(context.Background())
	l, err = s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginLoggedIn, l.State, "a short outage does not stop every Bot")
	assert.Contains(t, l.Message, "reached no verdict: the harness gave no reason; last verified at")
	verifies, _ := h.counts()
	assert.Equal(t, 3, verifies, "a call with no verdict is tried again after CheckEvery, not at every tick")
}

func TestLoginChecks_NoVerdictLogsAndSaysWhy(t *testing.T) {
	h := &scriptedHarness{store: aToken, verdict: VerdictInconclusive, reason: "the provider answered an error, status 403"}
	s, now := loginPlace(t, h)
	var logged bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&logged, nil))
	s.checkLogins(context.Background())
	l, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginUnknown, l.State, "LOGIN-2")
	assert.Contains(t, l.Message, "reached no verdict: the provider answered an error, status 403")
	assert.Contains(t, logged.String(), `msg="a login's verification reached no verdict" harness=claude-code reason="the provider answered an error, status 403"`)

	// A store check that fails is unknown too, and its log line names the error.
	logged.Reset()
	h.mu.Lock()
	h.checkErr = errors.New("the engine is not running")
	h.mu.Unlock()
	*now = now.Add(v1alpha1.CheckEvery)
	s.checkLogins(context.Background())
	l, err = s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginUnknown, l.State)
	assert.Contains(t, logged.String(), `msg="a login's store could not be checked" harness=claude-code error="the engine is not running"`)
}

func TestLoginChecks_AStoreWithNoUsableTokenIsMissing(t *testing.T) {
	for name, store := range map[string]LoginFinding{
		"no token":    {Token: TokenNone},
		"a malformed": {Token: TokenMalformed},
	} {
		t.Run(name, func(t *testing.T) {
			h := &scriptedHarness{store: store, verdict: VerdictVerified}
			s, _ := loginPlace(t, h)
			s.checkLogins(context.Background())
			l, err := s.Login("claude-code")
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.LoginMissing, l.State, "LOGIN-2")
		})
	}
}

func TestLoginChecks_ASubscriptionBotsFailedTaskHasTheLoginVerifiedAgain(t *testing.T) {
	h := &scriptedHarness{store: aToken, verdict: VerdictVerified}
	s, now := loginPlace(t, h)
	s.checkLogins(context.Background())
	_, _, err := s.PutObject(v1alpha1.KindBot, "mira", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"mira"},"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"}}}`), Precondition{})
	require.NoError(t, err)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")

	// Within failedTaskVerifyGap of the last call, a failed task asks for none.
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-1", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeFailed}))
	s.checkLogins(context.Background())
	verifies, _ := h.counts()
	require.Equal(t, 1, verifies, "a failing Bot does not keep spending the subscription")

	// Control: past the gap, a task that is done asks for nothing.
	*now = now.Add(failedTaskVerifyGap)
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-2", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone}))
	s.checkLogins(context.Background())
	verifies, _ = h.counts()
	require.Equal(t, 1, verifies)

	// Past the gap, a failed task has the token verified at the next tick, and a refusal holds the
	// Bots.
	h.set(aToken, VerdictRefused)
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-3", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeFailed}))
	s.checkLogins(context.Background())
	verifies, _ = h.counts()
	assert.Equal(t, 2, verifies, "LOGIN-2")
	l, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginExpired, l.State)
}

// TestEndSessionLocked_LeavesASessionAReaderHoldsAsItWas holds that a session handed to a reader is
// never written to: the daemon ends a session from another goroutine while the HTTP handler encodes
// the one it was given, so each transition makes a new value.
func TestEndSessionLocked_LeavesASessionAReaderHoldsAsItWas(t *testing.T) {
	s := &service{opts: Options{Now: func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }}, changes: map[changeKey]changeMark{}, wake: make(chan struct{}, 1)}
	expires := s.clock().Add(time.Minute)
	l := &login{}
	l.Harness = "codex"
	l.Session = &v1alpha1.LoginSession{ID: "s1", State: v1alpha1.SessionWaitingForCode, URL: "https://auth.example", UserCode: "ABCD-1234", ExpiresAt: &expires}
	held := l.Login.Session

	s.endSessionLocked(l, v1alpha1.SessionExpired, "gone")

	assert.Equal(t, v1alpha1.SessionWaitingForCode, held.State)
	assert.Equal(t, "ABCD-1234", held.UserCode)
	assert.Equal(t, "https://auth.example", held.URL)
	require.NotNil(t, held.ExpiresAt)
	assert.Equal(t, v1alpha1.SessionExpired, l.Session.State)
	assert.Empty(t, l.Session.UserCode)
}
