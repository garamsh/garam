package daemon

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// guardedPlace is a place whose Bots run on login folders under guard, with a Bot ada of Claude Code.
func guardedPlace(t *testing.T, e *loginEngine) (*service, *LoginGuard) {
	t.Helper()
	return guardedPlaceOf(t, e, WorkspaceProvider{})
}

// guardedPlaceOf is guardedPlace with the gateway and the moves of the provider p.
func guardedPlaceOf(t *testing.T, e *loginEngine, p WorkspaceProvider) (*service, *LoginGuard) {
	t.Helper()
	s := loginFoldersPlace(t)
	g := openGuard(t, s.opts.StateDir, e)
	putAdaRuns(t, s, hostworkspace.ClaudeHarness, "")
	p.Guard = g
	s.SetLoginFolders(&p)
	lookedAt(t, s, g)
	return s, g
}

// lookedAt waits until the look the guard has at the place's start is over and says something of the
// account: its answer would else be of an engine or a login the test has changed since.
func lookedAt(t *testing.T, s *service, g *LoginGuard) {
	t.Helper()
	require.Eventually(t, func() bool {
		list, err := s.opts.Accounts.List(hostworkspace.ClaudeHarness)
		if err != nil {
			return false
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		key := hostworkspace.ClaudeHarness + "/" + accounts.DefaultID
		l := g.kept.Logins[key]
		if g.checks[key] != nil {
			return false
		}
		return l != nil && l.Owner != "" || slices.ContainsFunc(list, func(a accounts.Account) bool {
			return a.ID == accounts.DefaultID && a.State == accounts.StateExpired
		})
	}, 5*time.Second, time.Millisecond, "the look at the start")
}

// looksEach sets how often the guard asks again, which it may be reading.
func looksEach(g *LoginGuard, d time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.looks = d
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
	l, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, account, "")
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

	bad := answerCode(t, s, "", "bad")
	assert.Equal(t, v1alpha1.SessionFailed, bad.State)
	assert.Equal(t, v1alpha1.SessionCodeRefused, bad.Reason)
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

func TestFolderLogin_AMethodIsServedForItsOwnEngineAlone_LOGIN13_LOGIN14(t *testing.T) {
	e := &loginEngine{}
	s, _ := guardedPlace(t, e)
	for why, start := range map[string]struct{ harness, method string }{
		"a method nobody defined":        {hostworkspace.ClaudeHarness, "no-such-method"},
		"the method of another engine's": {"codex", v1alpha1.MethodConsole},
		"Codex's method of Claude Code":  {hostworkspace.ClaudeHarness, v1alpha1.MethodBrowser},
	} {
		_, err := s.StartLogin(t.Context(), start.harness, v1alpha1.NewAccount, start.method)
		assert.ErrorIs(t, err, ErrInvalidRequest, why)
	}
	assert.Empty(t, e.signIns)

	_, err := s.StartLogin(t.Context(), hostworkspace.CodexHarness, "", v1alpha1.MethodBrowser)
	require.NoError(t, err)
	require.Len(t, e.signIns, 1)
	assert.Equal(t, v1alpha1.MethodBrowser, e.signIns[0].method)
	_, err = s.CancelLogin(hostworkspace.CodexHarness, "")
	require.NoError(t, err)
	e.signIns = nil

	l, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, "", v1alpha1.MethodConsole)
	require.NoError(t, err)
	require.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State)
	require.Len(t, e.signIns, 1)
	assert.Equal(t, v1alpha1.MethodConsole, e.signIns[0].method)
	l, err = s.AnswerLoginCode(t.Context(), hostworkspace.ClaudeHarness, l.Session.ID, "good")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionSucceeded, l.Session.State)
	list, err := s.Accounts(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.MethodConsole, list[0].Method, "ACCT-1")
	assert.Equal(t, string(accounts.KindSubscription), list[0].Kind)
	answerCode(t, s, "", "good")
	list, err = s.Accounts(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	assert.Empty(t, list[0].Method, "the next sign-in is a subscription's")
	s.mu.Lock()
	defer s.mu.Unlock()
	assert.Equal(t, v1alpha1.AuthKindSubscription, s.authKindLocked(s.objects[v1alpha1.KindBot+"/ada"].value.(*declaration.Bot)), "OBJ-9")
}

func TestFolderLogin_AnAccountIsNamedByItsOwnersEmailUnlessThePersonNamedIt(t *testing.T) {
	e := &loginEngine{email: "me@example.invalid"}
	s, g := guardedPlace(t, e)
	var log bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&log, nil))
	labels := func() map[string]string {
		list, err := s.Accounts(hostworkspace.ClaudeHarness)
		require.NoError(t, err)
		got := map[string]string{}
		for _, a := range list {
			got[a.ID] = a.Label
		}
		return got
	}
	named := func(id, label string) {
		t.Helper()
		require.Eventually(t, func() bool { return labels()[id] == label }, 5*time.Second, 5*time.Millisecond, "%s: %v", label, labels())
	}
	own := labels()[accounts.DefaultID]
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	named(accounts.DefaultID, "me@example.invalid")

	// Of an account no Bot has work on too.
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	further := e.signIns[1].account
	named(further, "me@example.invalid")

	require.NoError(t, s.SetAccountLabel(hostworkspace.ClaudeHarness, further, "Work"))
	e.set(func() { e.email = "you@example.invalid" })
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, further, "good").State)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	named(accounts.DefaultID, "you@example.invalid")
	assert.Equal(t, "Work", labels()[further])

	// The login another put there is not whose the account is. The question after the sign-in has ended.
	g.work.Wait()
	e.set(func() { e.email = "another@example.invalid" })
	e.put("another")
	require.Equal(t, needsSignIn, g.Check(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, "ada"))
	assert.Equal(t, "you@example.invalid", labels()[accounts.DefaultID])

	// Nor is the email of the login before a sign-in.
	e.set(func() { e.email = "" })
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	named(accounts.DefaultID, own)
	assert.NotContains(t, log.String(), "example.invalid")
}

// A renewal under way when the daemon ends loses the login the person just made.
func TestFolderLogin_TheQuestionAfterASignInRenewsNothingAndOneOfBeforeAsksNoMore(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{email: "me@example.invalid"}
	e.put("owner")
	s, g := guardedPlace(t, e)
	require.Empty(t, g.Check(t.Context(), harness, accounts.DefaultID, "ada"))
	g.work.Wait()
	// The login changes while the engine is asked, so the check would ask again, and by then the person
	// signed in.
	asked, signed := make(chan struct{}), make(chan struct{})
	e.put("owner")
	e.set(func() {
		e.asked, e.renewed = 0, 0
		e.onAsk = func() {
			e.onAsk = nil
			e.file.Inode++
			e.mu.Unlock()
			close(asked)
			<-signed
			e.mu.Lock()
		}
	})
	g.look(harness, accounts.DefaultID)
	<-asked
	e.set(func() {
		assert.Equal(t, 1, e.renewed, "control: a question of a login that changed renews it")
		e.asked, e.renewed = 0, 0
	})
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	close(signed)

	g.work.Wait()
	require.Empty(t, g.Check(t.Context(), harness, accounts.DefaultID, "ada"))
	e.set(func() {
		assert.Zero(t, e.renewed)
		assert.Equal(t, 1, e.asked, "the check of before does not ask of the new login")
	})
}

func TestFolderLogin_AQuestionThatWaitsForTheAccountWhileThePersonSignsInStartsNoEngine(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	e.put("owner")
	s, g := guardedPlace(t, e)
	require.Empty(t, g.Check(t.Context(), harness, accounts.DefaultID, "ada"))
	g.work.Wait()
	waits, signed := make(chan struct{}), make(chan struct{})
	e.put("owner")
	e.set(func() {
		e.asked, e.renewed = 0, 0
		e.onWait = func() {
			e.set(func() { e.onWait = nil })
			close(waits)
			<-signed
		}
	})
	g.look(harness, accounts.DefaultID)
	<-waits
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	require.Empty(t, g.Check(t.Context(), harness, accounts.DefaultID, "ada"))
	close(signed)

	g.work.Wait()
	e.set(func() {
		assert.Zero(t, e.renewed)
		assert.Equal(t, 1, e.asked, "the question of before starts no engine")
	})
}

func TestFolderLogin_ADaemonStartedAgainShowsNoEmailOfALoginBefore(t *testing.T) {
	const harness, email = hostworkspace.ClaudeHarness, "me@example.invalid"
	e := &loginEngine{email: email}
	e.put("owner")
	s, g := guardedPlace(t, e)
	require.Empty(t, g.Check(t.Context(), harness, accounts.DefaultID, "ada"))
	g.work.Wait()
	label := func() string {
		list, err := s.Accounts(harness)
		require.NoError(t, err)
		return list[0].Label
	}
	restart := func() {
		require.NoError(t, g.Close())
		s.opts.Accounts = accounts.Open(nil).WithLogins(AccountsDir(s.opts.StateDir), filepath.Join(s.opts.StateDir, "logins"))
		require.Equal(t, email, label(), "control: the file says it")
		g = openGuard(t, s.opts.StateDir, e)
		s.SetLoginFolders(&WorkspaceProvider{Guard: g})
	}
	restart()
	require.Equal(t, email, label())

	// The drop at the sign-in fails, and the engine names no email of the new login.
	e.set(func() { e.email = "" })
	written := filepath.Join(s.opts.Accounts.Dir(harness), accounts.DefaultID+".json.tmp")
	require.NoError(t, os.Mkdir(written, 0o700))
	g.mu.Lock()
	g.signedInLocked(harness, accounts.DefaultID, accounts.LoginSubscription)
	g.mu.Unlock()
	restart()
	assert.NotEqual(t, email, label(), "where the engine has not said whose the new login is")
	require.NoError(t, os.Remove(written))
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
	l, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, v1alpha1.NewAccount, "")
	require.NoError(t, err)
	require.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State)
	_, err = s.CancelLogin(hostworkspace.ClaudeHarness, "")
	require.NoError(t, err)
	assert.Equal(t, 1, ids())
	e.set(func() { e.noSignIn = errors.New("the engine's sign-in ended before it showed an address") })
	l, err = s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, v1alpha1.NewAccount, "")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionFailed, l.Session.State)
	assert.Equal(t, 1, ids())
	e.set(func() { e.noSignIn = nil })
	assert.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	assert.Equal(t, 2, ids())
	made := e.signIns[len(e.signIns)-1].account
	assert.NotEqual(t, accounts.DefaultID, made)
	_, err = s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, made, "")
	require.NoError(t, err)
	_, err = s.CancelLogin(hostworkspace.ClaudeHarness, "")
	require.NoError(t, err)
	assert.Equal(t, 2, ids(), "an account that was held stays where a sign-in to it is cancelled")

	_, err = s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, "none-such", "")
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = s.StartLogin(t.Context(), "codex", v1alpha1.NewAccount, "")
	assert.ErrorIs(t, err, ErrInvalidRequest)
}

const refusedLogin = `API Error: 401 {"type":"authentication_error","message":"OAuth token has expired"}`

// askedOf runs ada's message until it fails with what the engine said, with between run before the failure
// is reported, and answers what her host is told of a run again.
func askedOf(t *testing.T, s *service, id string, between func(), said string) string {
	t.Helper()
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), "ada"))
	require.NoError(t, records.Create(id, time.Now()))
	require.NoError(t, s.ReportTask("instance-1", "ada", "t-"+id, hosting.Task{Summary: "review", Message: id}))
	require.Equal(t, http.StatusOK, environmentOf(t, s).Code)
	between()
	require.NoError(t, records.Ask(id, said))
	require.NoError(t, s.ReportTask("instance-1", "ada", "t-"+id, hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeFailed, Message: id}))
	var retry string
	require.Eventually(t, func() bool {
		record, err := records.Get(id)
		require.NoError(t, err)
		retry = record.Retry
		return retry != bot.RetryAsked
	}, 5*time.Second, time.Millisecond)
	return retry
}

func TestFolderLogin_ATaskWhoseLoginIsRefusedWaitsForTheSignInAndRunsAgain(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	s, _ := guardedPlace(t, e)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	loginState(t, s, v1alpha1.LoginLoggedIn)
	_, err := s.EngineAccount("ada")
	require.NoError(t, err)

	assert.Equal(t, bot.RetryRun, askedOf(t, s, "m1", func() { e.set(func() { e.owner = "" }) }, refusedLogin))
	loginState(t, s, v1alpha1.LoginExpired)
	held := environmentOf(t, s)
	assert.Equal(t, http.StatusServiceUnavailable, held.Code, "the run again is held until the person signs in, though the file is as it was")
	assert.Contains(t, held.Body.String(), needsSignIn)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	assert.Equal(t, http.StatusOK, environmentOf(t, s).Code)

	// A run refused on the login of before does not take the one the person has signed in since.
	assert.Equal(t, bot.RetryRun, askedOf(t, s, "m2", func() {
		require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	}, refusedLogin))
	assert.Equal(t, http.StatusOK, environmentOf(t, s).Code)
	loginState(t, s, v1alpha1.LoginLoggedIn)
}

// A sign-in that is ended may still wait for the workspaces of its account, and may have changed the
// login by then.
func TestFolderLogin_TheEndOfASignInHoldsUpNothingAndItsResultIsWhatHappened(t *testing.T) {
	e := &loginEngine{placing: make(chan struct{})}
	s, g := guardedPlace(t, e)
	loginState(t, s, v1alpha1.LoginMissing)
	l, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, "", "")
	require.NoError(t, err)
	go func() { _, _ = s.AnswerLoginCode(t.Context(), hostworkspace.ClaudeHarness, l.Session.ID, "good") }()
	require.Eventually(t, func() bool { return len(g.Changes()) == 1 }, 5*time.Second, 5*time.Millisecond)
	cancelled := make(chan struct{})
	go func() {
		defer close(cancelled)
		_, err := s.CancelLogin(hostworkspace.ClaudeHarness, "")
		assert.NoError(t, err)
	}()
	require.Eventually(t, func() bool {
		l, err := s.Login(hostworkspace.ClaudeHarness)
		return err == nil && l.Session.State == v1alpha1.SessionCancelled
	}, 2*time.Second, 5*time.Millisecond, "the service answers while the run ends")
	next := make(chan v1alpha1.Login, 1)
	go func() {
		l, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, "", "")
		assert.NoError(t, err)
		next <- l
	}()
	session := func() v1alpha1.LoginSession {
		l, err := s.Login(hostworkspace.ClaudeHarness)
		require.NoError(t, err)
		return *l.Session
	}
	require.Eventually(t, func() bool { return session().ID != l.Session.ID }, 2*time.Second, 5*time.Millisecond)
	require.Never(t, func() bool { return session().State != v1alpha1.SessionStarting }, 100*time.Millisecond, 5*time.Millisecond)
	close(e.placing)
	<-cancelled
	loginState(t, s, v1alpha1.LoginLoggedIn)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, (<-next).Session.State, "and another waits for its end")
}

func TestFolderLogin_AnAccountRemovedWhileItIsSignedInToGetsNoLogin(t *testing.T) {
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	id := e.signIns[0].account
	l, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, id, "")
	require.NoError(t, err)
	require.NoError(t, s.RemoveAccount(hostworkspace.ClaudeHarness, id))
	file := e.file
	l, err = s.AnswerLoginCode(t.Context(), hostworkspace.ClaudeHarness, l.Session.ID, "good")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionFailed, l.Session.State)
	assert.Equal(t, file, e.file, "the new login got no place")
	assert.False(t, g.SignedInOnce(hostworkspace.ClaudeHarness, id))
	list, err := s.opts.Accounts.List(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	assert.Len(t, list, 1)

	// A look that began before the removal asks of it after.
	assert.Equal(t, needsSignIn, g.Check(t.Context(), hostworkspace.ClaudeHarness, id, ""))
	assert.False(t, g.Suspect(hostworkspace.ClaudeHarness, id, false)())
	assert.False(t, g.SignedInOnce(hostworkspace.ClaudeHarness, id))
}

func TestSetLoginFolders_MarksTheAccountsAsTheGuardKnowsThem(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	e.put("owner")
	s, g := guardedPlace(t, e)
	loginState(t, s, v1alpha1.LoginLoggedIn)
	store := s.opts.Accounts
	state := func(id string) accounts.State {
		list, err := store.List(harness)
		require.NoError(t, err)
		for _, a := range list {
			if a.ID == id {
				return a.State
			}
		}
		return "none"
	}
	restart := func() {
		require.NoError(t, g.Close())
		g = openGuard(t, s.opts.StateDir, e)
		s.SetLoginFolders(&WorkspaceProvider{Guard: g})
	}
	// The daemon ends after the guard kept a refusal and before the account was marked.
	g.expire = func(string, string) {}
	require.Empty(t, checked(t, g, "ada"), "the first look has ended")
	e.put("another")
	require.Equal(t, needsSignIn, checked(t, g, "ada"))
	require.Equal(t, accounts.StateReady, state(accounts.DefaultID))
	restart()
	assert.Equal(t, accounts.StateExpired, state(accounts.DefaultID))
	loginState(t, s, v1alpha1.LoginExpired)

	// It ends after a sign-in, once to the account there is and once to one made for it.
	made, err := store.CreatePending("")
	require.NoError(t, err)
	for _, id := range []string{accounts.DefaultID, made} {
		run, err := g.signIn(t.Context(), harness, id, "", held, func(bool) error { return errors.New("the daemon ended") })
		require.NoError(t, err)
		require.Error(t, run.Code("good"))
	}
	require.Equal(t, accounts.StateExpired, state(accounts.DefaultID))
	require.Equal(t, accounts.State("none"), state(made))
	restart()
	assert.Equal(t, accounts.StateReady, state(accounts.DefaultID))
	assert.Equal(t, accounts.StateReady, state(made))

	// A login its provider refused a task is none of the guard's, and stays as it was marked.
	require.NoError(t, store.Expire(harness, made))
	restart()
	assert.Equal(t, accounts.StateExpired, state(made))
}

func TestFolderLogin_ABotOfARefusedLoginMovesToNoOther(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	second := e.signIns[1].account
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	runsOn := func() string {
		t.Helper()
		account, err := s.EngineAccount("ada")
		if err != nil {
			require.ErrorIs(t, err, ErrAuthExhausted)
		}
		return account.ID
	}
	require.Equal(t, accounts.DefaultID, runsOn())
	// A usage limit moves her, as before.
	require.NoError(t, s.opts.Accounts.Rest(harness, accounts.DefaultID, time.Now().Add(time.Hour)))
	require.Equal(t, second, runsOn())
	e.put("another")
	require.Empty(t, runsOn())
	s.LeaveEngineAccount("ada")
	require.NoError(t, s.opts.Accounts.Rest(harness, accounts.DefaultID, time.Now().Add(time.Millisecond)))
	require.Eventually(t, func() bool {
		list, err := s.opts.Accounts.List(harness)
		return err == nil && list[0].State == accounts.StateReady
	}, time.Second, time.Millisecond)
	assert.Empty(t, runsOn(), "she could be what changed the second, and the first is good")
	require.NoError(t, g.Close())
	s.SetLoginFolders(&WorkspaceProvider{Guard: openGuard(t, s.opts.StateDir, e)})
	assert.Empty(t, runsOn(), "nor after a restart")
	require.NoError(t, s.RemoveAccount(harness, second))
	e.put("owner")
	assert.Equal(t, accounts.DefaultID, runsOn(), "the account is no more")
}

// failOn has a task of ada's start on the login there is, change as she could have it, and fail with the
// engine's words, and answers what the host is told of running it again.
func failOn(t *testing.T, s *service, id, said string, change func()) func() string {
	t.Helper()
	startTask(t, s, "ada", id)
	change()
	records := askTask(t, s, "ada", id, said)
	return func() string {
		record, err := records.Get(id)
		require.NoError(t, err)
		return record.Retry
	}
}

const (
	saidLimit = "Claude AI usage limit reached. Try again in 2 hours."
)

// twoAccounts is a guarded place with a second account, on whose first ada runs.
func twoAccounts(t *testing.T) (s *service, g *LoginGuard, e *loginEngine, second string) {
	t.Helper()
	e = &loginEngine{}
	s, g = guardedPlace(t, e)
	g.retry = time.Millisecond
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	account, err := s.EngineAccount("ada")
	require.NoError(t, err)
	require.Equal(t, accounts.DefaultID, account.ID)
	second = e.signIns[1].account
	for _, id := range []string{accounts.DefaultID, second} {
		require.Empty(t, g.Check(t.Context(), hostworkspace.ClaudeHarness, id, ""), "the look after the sign-in has ended")
	}

	return s, g, e, second
}

func TestFolderLogin_ATaskThatFailedOnALoginTheBotChangedMovesItToNoOther(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	for name, said := range map[string]string{"at a refusal": refusedLogin, "at a limit": saidLimit} {
		t.Run(name, func(t *testing.T) {
			s, g, e, _ := twoAccounts(t)
			// With nothing of the file's state changed, and an engine that answers late.
			retry := failOn(t, s, "m1", said, func() {
				e.set(func() { e.owner, e.err = "another", errors.New("the provider is not reached") })
			})
			require.Never(t, func() bool { _, err := s.EngineAccount("ada"); return err == nil }, 50*time.Millisecond, 5*time.Millisecond, "she waits for the answer")
			s.mu.Lock()
			assert.Equal(t, accounts.DefaultID, s.using["ada"])
			s.mu.Unlock()
			assert.Equal(t, bot.RetryAsked, retry())
			e.set(func() { e.err = nil })
			require.Eventually(t, func() bool { return retry() != bot.RetryAsked }, 5*time.Second, time.Millisecond)
			assert.Equal(t, bot.RetryRun, retry(), "once the person signed in, for which her host is held")
			assert.Contains(t, g.Refused(harness), accounts.DefaultID)
			account, err := s.EngineAccount("ada")
			require.ErrorIs(t, err, ErrAuthExhausted)
			assert.Empty(t, account.ID)
			list, err := s.opts.Accounts.List(harness)
			require.NoError(t, err)
			assert.Equal(t, accounts.StateExpired, list[0].State, "nor is it a rest that ends by itself")
		})
	}
}

// A usage limit moved her to an account whose login she then changes, and the first is usable again before
// the engine answers.
func TestFolderLogin_ABotWaitsForTheAnswerThoughTheRestOfAnotherAccountEnded(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	s, g, e, second := twoAccounts(t)
	now := time.Now()
	var mu sync.Mutex
	s.opts.Accounts = accounts.Open(func() time.Time { mu.Lock(); defer mu.Unlock(); return now }).WithLogins(AccountsDir(s.opts.StateDir), filepath.Join(s.opts.StateDir, "logins"))
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	require.NoError(t, s.opts.Accounts.Rest(harness, accounts.DefaultID, now.Add(time.Hour)))
	account, err := s.EngineAccount("ada")
	require.NoError(t, err)
	require.Equal(t, second, account.ID)
	stays := func() {
		t.Helper()
		assert.NotEmpty(t, s.LoginWaits(t.Context(), "ada"))
		_, err := s.EngineAccount("ada")
		assert.ErrorIs(t, err, ErrAuthExhausted)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.moveBotsLocked(harness)
		assert.Equal(t, second, s.using["ada"])
	}
	retry := failOn(t, s, "m1", refusedLogin, func() {
		e.set(func() { e.owner, e.err = "", errors.New("the provider is not reached") })
	})
	mu.Lock()
	now = now.Add(time.Hour)
	mu.Unlock()
	list, err := s.opts.Accounts.List(harness)
	require.NoError(t, err)
	require.Equal(t, accounts.StateReady, list[0].State, "its rest ended")
	stays()
	assert.Equal(t, bot.RetryAsked, retry(), "the engine has not answered")
	e.set(func() { e.err = nil })
	require.Eventually(t, func() bool { return len(g.Refused(harness)) == 1 && retry() != bot.RetryAsked }, 5*time.Second, time.Millisecond)
	stays()
	assert.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, second, "good").State)
	account, err = s.EngineAccount("ada")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, account.ID, "the person signed in, and her order counts again")
}

// A limit moved her on, and then a task of another Bot fails on the account she left.
func TestFolderLogin_ABotIsNotGivenBackARestingAccountOnceTheEngineAnswered(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	for name, waits := range map[string]func(t *testing.T, s *service) string{
		"before her workspace starts": func(t *testing.T, s *service) string {
			account, err := s.EngineAccount("ada")
			if err != nil {
				require.ErrorIs(t, err, ErrAuthExhausted)
				return account.Message
			}
			return ""
		},
		"before her next task": func(t *testing.T, s *service) string { return s.LoginWaits(t.Context(), "ada") },
	} {
		t.Run(name, func(t *testing.T) {
			s, g, e, second := twoAccounts(t)
			require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
			e.set(func() { e.running = []string{"ada"} })
			retry := failOn(t, s, "m1", saidLimit, func() {})
			require.Eventually(t, func() bool { return retry() == bot.RetryRun }, 5*time.Second, time.Millisecond)
			account, err := s.EngineAccount("ada")
			require.NoError(t, err)
			require.Equal(t, second, account.ID)

			e.set(func() { e.err = errors.New("the provider is not reached") })
			confirm := g.Suspect(harness, accounts.DefaultID, false)
			_, err = s.EngineAccount("ada")
			require.ErrorIs(t, err, ErrAuthExhausted, "she may have changed that login")
			e.set(func() { e.err = nil })
			require.True(t, confirm())
			using := func() string { s.mu.Lock(); defer s.mu.Unlock(); return s.using["ada"] }
			require.Equal(t, accounts.DefaultID, using())
			require.Eventually(t, func() bool { return waits(t, s) == "" }, 5*time.Second, time.Millisecond)
			assert.Equal(t, second, using())
		})
	}
}

func TestFolderLogin_ATaskThatFailedOnTheOwnersLoginMovesTheBotForALimitAlone(t *testing.T) {
	for name, tt := range map[string]struct {
		said, retry string
		moves       bool
	}{
		"at a refusal": {refusedLogin, bot.RetryNot, false},
		"at a limit":   {saidLimit, bot.RetryRun, true},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, e, second := twoAccounts(t)
			require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
			e.set(func() { e.asked = 0 })
			retry := failOn(t, s, "m1", tt.said, func() {})
			require.Eventually(t, func() bool { return retry() != bot.RetryAsked }, 5*time.Second, time.Millisecond)
			assert.Equal(t, tt.retry, retry())
			e.set(func() { assert.Positive(t, e.asked) })
			account, err := s.EngineAccount("ada")
			require.NoError(t, err)
			assert.Equal(t, tt.moves, account.ID == second)
		})
	}
}

func TestSetLoginFolders_RemovesWhatASignInThatWasKilledLeftOfNoAccount(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	listed := e.signIns[0].account
	store := s.opts.Accounts
	killed, err := store.CreatePending("")
	require.NoError(t, err)
	login := filepath.Join(s.opts.StateDir, "logins", harness)
	for _, account := range []string{killed, listed} {
		require.NoError(t, os.MkdirAll(filepath.Join(login, account), 0o700))
	}
	signedIn, err := store.CreatePending("")
	require.NoError(t, err)
	run, err := g.signIn(t.Context(), harness, signedIn, "", held, func(bool) error { return errors.New("the daemon ended") })
	require.NoError(t, err)
	require.Error(t, run.Code("good"))
	e.set(func() { e.left = []string{accounts.DefaultID, listed, signedIn, killed, "gone"} })
	s.dropUnfinished(harness, g)
	assert.True(t, store.Holds(harness, signedIn), "one that could not be listed yet stays")
	require.False(t, store.Holds(harness, killed))
	killed, err = store.CreatePending("")
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(login, killed), 0o700))
	e.set(func() { e.left = append(e.left, killed, "gone") })
	require.NoError(t, g.Close())
	s.SetLoginFolders(&WorkspaceProvider{Guard: openGuard(t, s.opts.StateDir, e)})
	assert.False(t, store.Holds(harness, killed))
	assert.NoDirExists(t, filepath.Join(login, killed))
	assert.DirExists(t, filepath.Join(login, listed))
	list, err := store.List(harness)
	require.NoError(t, err)
	assert.Len(t, list, 3, "one that was signed in to is listed")
	assert.Equal(t, []string{accounts.DefaultID, listed, signedIn}, e.left)
}

func TestFolderLogin_NoBotRunsOnAnEngineThatTakesNoLoginFolder_LOGIN2(t *testing.T) {
	for state, why := range map[string]error{v1alpha1.LoginUnsupported: ErrLoginUnsupported, v1alpha1.LoginNotInstalled: ErrNoEngine} {
		t.Run(state, func(t *testing.T) {
			e := &loginEngine{}
			s, g := guardedPlace(t, e)
			looksEach(g, 10*time.Millisecond)
			e.set(func() { e.unfit = why })
			g.look(hostworkspace.ClaudeHarness, accounts.DefaultID)
			l, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, "", "")
			require.NoError(t, err)
			loginState(t, s, state)
			require.Equal(t, why.Error(), checked(t, g, "ada"))
			reason, message := conditionOf(t, s, "ada")
			assert.Equal(t, []string{reasonAuthExhausted, why.Error()}, []string{reason, message}, "the Bot says what it waits for")
			now := g.opts.Now()
			g.opts.Now = func() time.Time { return now.Add(guardDoubts + time.Hour) }
			assert.Equal(t, why.Error(), checked(t, g, "ada"))
			assert.False(t, g.Doubted(hostworkspace.ClaudeHarness, accounts.DefaultID), "a sign-in would not help")

			require.Equal(t, v1alpha1.SessionFailed, l.Session.State)
			assert.Equal(t, why.Error(), l.Session.Message)
			assert.Empty(t, e.signIns)
			made, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, v1alpha1.NewAccount, "")
			require.NoError(t, err)
			require.Equal(t, v1alpha1.SessionFailed, made.Session.State)
			all, err := s.Accounts(hostworkspace.ClaudeHarness)
			require.NoError(t, err)
			assert.Len(t, all, 1, "the account made for it is removed")

			// The person installs a version that takes it: the guard sees it by itself.
			e.set(func() { e.unfit = nil })
			loginState(t, s, v1alpha1.LoginMissing)
			require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
			assert.Empty(t, checked(t, g, "ada"))
		})
	}
}

// lockedLog is a log the test reads while the service writes it.
type lockedLog struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

func TestStartLogin_WritesWhyASignInDidNotStart(t *testing.T) {
	e := &loginEngine{}
	s, _ := guardedPlace(t, e)
	written := &lockedLog{}
	s.mu.Lock()
	s.log = slog.New(slog.NewTextHandler(written, nil))
	s.mu.Unlock()
	e.set(func() { e.unfit = fmt.Errorf("%w: codex-acp is not on the system's paths", ErrNoEngine) })

	_, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, "", "")
	require.NoError(t, err)

	require.Eventually(t, func() bool { return strings.Contains(written.String(), "a sign-in did not start") }, 5*time.Second, 5*time.Millisecond)
	assert.Contains(t, written.String(), "codex-acp is not on the system's paths")
	loginState(t, s, v1alpha1.LoginNotInstalled)
}

// An engine looked at again says the same in a new error, which is no
// news.
func TestLoginGuard_WritesOnceThatAnEngineIsNotInstalled(t *testing.T) {
	e := &loginEngine{}
	_, g := guardedPlace(t, e)
	written := &lockedLog{}
	g.opts.Logger = slog.New(slog.NewTextHandler(written, nil))
	for range 3 {
		e.set(func() { e.unfit = fmt.Errorf("%w: codex", ErrNoEngine) })
		require.ErrorIs(t, g.takes(t.Context(), hostworkspace.ClaudeHarness, ""), ErrNoEngine)
	}

	// Per engine: the place's start still asks about the other one, and that writes its own line.
	assert.Equal(t, 1, strings.Count(written.String(),
		`msg="no Bot runs on an engine's login here" harness=`+hostworkspace.ClaudeHarness+" "))
}

// The person installs the engine and reads its login: the answer says it, without the guard's next
// look.
func TestFolderLogin_AReadOfTheLoginAsksAnUnfitEngineAgain(t *testing.T) {
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	e.set(func() { e.unfit = ErrNoEngine })
	g.look(hostworkspace.ClaudeHarness, accounts.DefaultID)
	loginState(t, s, v1alpha1.LoginNotInstalled)
	e.set(func() { e.unfit = nil })

	l, err := s.Login(hostworkspace.ClaudeHarness)

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.LoginMissing, l.State)
}

// A login that was there is looked at again once the engine takes it, and is not refused meanwhile.
func TestFolderLogin_ALoginOutlastsAnEngineThatTakesNone(t *testing.T) {
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	require.Empty(t, checked(t, g, "ada"))
	looksEach(g, 10*time.Millisecond)
	e.set(func() { e.unfit = ErrLoginUnsupported })
	// The look at the place's start may be under way still, with an answer of the engine before.
	require.Eventually(t, func() bool { return checked(t, g, "ada") == ErrLoginUnsupported.Error() }, 5*time.Second, 5*time.Millisecond)
	loginState(t, s, v1alpha1.LoginUnsupported)
	e.set(func() { e.unfit = nil })
	loginState(t, s, v1alpha1.LoginLoggedIn)
	// One whose Bots were stopped would need a sign-in.
	assert.Empty(t, checked(t, g, "ada"))
}

// Two questions whether the engine takes a login folder may be under way at once.
func TestLoginGuard_TheAnswerToTheLastQuestionWhetherItTakesALoginStands(t *testing.T) {
	for name, tt := range map[string]struct{ before, after error }{
		"it takes one no more": {nil, ErrLoginUnsupported},
		"it takes one now":     {ErrLoginUnsupported, nil},
	} {
		t.Run(name, func(t *testing.T) {
			e := &loginEngine{unfit: tt.before}
			g := openGuard(t, t.TempDir(), e)
			g.looks = time.Hour
			e.onTakes = func() {
				e.set(func() { e.unfit, e.onTakes = tt.after, nil })
				require.ErrorIs(t, g.takes(t.Context(), hostworkspace.ClaudeHarness, ""), tt.after)
			}
			require.ErrorIs(t, g.takes(t.Context(), hostworkspace.ClaudeHarness, "default"), tt.after)
			assert.Equal(t, tt.after, g.unfitted(hostworkspace.ClaudeHarness))
		})
	}
}

// The person is told at the start, before a Bot asks for a login that was good.
func TestFolderLogin_AsksAtTheStartWhetherTheEngineTakesALoginFolder(t *testing.T) {
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	require.Empty(t, checked(t, g, "ada"))
	require.NoError(t, g.Close())
	e.set(func() { e.unfit = ErrLoginUnsupported })
	s.SetLoginFolders(&WorkspaceProvider{Guard: openGuard(t, s.opts.StateDir, e)})
	loginState(t, s, v1alpha1.LoginUnsupported)
}

func TestSetLoginFolders_ARefusedLoginWhoseSignInWasNotListedNeedsASignIn(t *testing.T) {
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	refusedByGuard(t, s, g, accounts.DefaultID)
	g.mu.Lock()
	g.loginLocked(hostworkspace.ClaudeHarness + "/" + accounts.DefaultID).Unlisted = true
	g.mu.Unlock()

	s.matchGuard(hostworkspace.ClaudeHarness, g)
	assert.Equal(t, v1alpha1.SignInNeeded, accountNow(t, s, accounts.DefaultID).SignIn)
	assert.Empty(t, g.unlisted(hostworkspace.ClaudeHarness))
}

// The Bots of the account wait for each question.
func TestFolderLogin_ACheckAsksForTheUsageOnceAndKeepsItWhereItAsksWhoseTheLoginIsAgain(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	e.put("owner")
	s, g := guardedPlace(t, e)
	require.Empty(t, g.Check(t.Context(), harness, accounts.DefaultID, "ada"))
	g.work.Wait()
	percent := 42.0
	e.put("owner")
	e.set(func() {
		e.asked, e.usages = 0, 0
		e.usage = []accounts.Usage{{Window: accounts.WindowWeek, Percent: &percent}}
		e.onAsk = func() { e.onAsk, e.file.Inode = nil, e.file.Inode+1 }
	})
	require.Empty(t, g.Check(t.Context(), harness, accounts.DefaultID, "ada"))
	g.work.Wait()
	e.set(func() {
		assert.Equal(t, 2, e.asked)
		assert.Equal(t, 1, e.usages)
	})
	list, err := s.Accounts(harness)
	require.NoError(t, err)
	require.Len(t, list[0].Usage, 1)
	assert.Equal(t, percent, *list[0].Usage[0].Percent)
}

func TestFolderLogin_ALimitOfOneModelMovesTheBotsOnItAloneAndHoldsTheirMessagesUntilItEnds(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	s, _, _, second := twoAccounts(t)
	var clock atomic.Int64
	clock.Store(time.Now().UnixNano())
	now := func() time.Time { return time.Unix(0, clock.Load()) }
	s.opts.Now = now
	s.opts.Accounts = accounts.Open(now).WithLogins(AccountsDir(s.opts.StateDir), filepath.Join(s.opts.StateDir, "logins"))
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	for name, model := range map[string]string{"kai": "claude-opus-5-6", "mina": "opus", "lee": "claude-sonnet-5-6"} {
		putRuns(t, s, name, harness, model)
	}
	runsOn := func(name string) string {
		t.Helper()
		account, err := s.EngineAccount(name)
		if err != nil {
			require.ErrorIs(t, err, ErrAuthExhausted)
			return account.Message
		}
		return account.ID
	}
	bots := []string{"ada", "kai", "mina", "lee"}
	all := func() map[string]string {
		on := map[string]string{}
		for _, name := range bots {
			on[name] = runsOn(name)
		}
		return on
	}
	// fails has a task of the Bot's fail over its model's limit, and answers what its host is told.
	fails := func(name, id, said string) string {
		t.Helper()
		startTask(t, s, name, id)
		require.Empty(t, s.LoginWaits(t.Context(), name))
		records := askTask(t, s, name, id, said)
		var retry string
		require.Eventually(t, func() bool {
			record, err := records.Get(id)
			require.NoError(t, err)
			retry = record.Retry
			return retry != bot.RetryAsked
		}, 5*time.Second, time.Millisecond)
		return retry
	}
	const first, said = accounts.DefaultID, "You've hit your Opus limit. Try again in 2 days."
	require.Equal(t, map[string]string{"ada": first, "kai": first, "mina": first, "lee": first}, all())

	assert.Equal(t, bot.RetryRun, fails("kai", "m1", said))
	assert.Equal(t, map[string]string{"ada": first, "kai": second, "mina": second, "lee": first}, all())
	list, err := s.Accounts(harness)
	require.NoError(t, err)
	assert.Equal(t, string(accounts.StateReady), list[0].State)

	// No account is left for the model: a message is held, and fails no more.
	assert.Equal(t, bot.RetryRun, fails("kai", "m2", said))
	startTask(t, s, "kai", "m2")
	assert.Equal(t, "the account rests", s.LoginWaits(t.Context(), "kai"))
	on := all()
	assert.Contains(t, on["kai"], "resumes")
	assert.Contains(t, on["mina"], "resumes")
	assert.Equal(t, first, on["lee"])
	assert.Empty(t, s.LoginWaits(t.Context(), "lee"))

	// ada names no model, and the engine's own is the one of the limit.
	require.Equal(t, first, on["ada"])
	assert.Equal(t, bot.RetryRun, fails("ada", "m3", said))
	assert.Equal(t, second, runsOn("ada"))

	clock.Add(int64(2*24*time.Hour + time.Minute))
	require.Equal(t, map[string]string{"ada": first, "kai": first, "mina": first, "lee": first}, all())
	assert.Eventually(t, func() bool { return s.LoginWaits(t.Context(), "kai") == "" }, 5*time.Second, time.Millisecond)
}

func TestFolderLogin_AMessageAtTheLimitOfTheLastAccountIsHeldUntilItEnds(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	s, _ := guardedPlace(t, e)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	loginState(t, s, v1alpha1.LoginLoggedIn)
	_, err := s.EngineAccount("ada")
	require.NoError(t, err)

	assert.Equal(t, bot.RetryRun, askedOf(t, s, "m1", func() {}, saidLimit))
	assert.Equal(t, http.StatusServiceUnavailable, environmentOf(t, s).Code)
}

// An account may go while a Bot works on it: its login leaves the PC at once, and the engine goes on with what it
// holds in memory until the task ends.
func TestRemoveAccount_ATaskThatRunsOnItGoesOnAndTheNextRunsOnAnother_ACCT4(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	for name, restarted := range map[string]bool{"in the daemon that began it": false, "after a restart of the daemon": true} {
		for end, c := range map[string]struct {
			said string
			want string
		}{
			"it completes":                      {},
			"it fails, as the login is no more": {said: refusedLogin, want: bot.RetryRun},
			"it fails for a reason of its own":  {said: "no such file", want: bot.RetryRun},
		} {
			t.Run(name+", "+end, func(t *testing.T) {
				s, g, e, second := twoAccounts(t)
				require.NoError(t, s.UseAccount(harness, second))
				account, err := s.EngineAccount("ada")
				require.NoError(t, err)
				require.Equal(t, second, account.ID)
				if !restarted {
					startTask(t, s, "ada", "m1")
					require.Empty(t, s.LoginWaits(t.Context(), "ada"))
				}
				stopped := e.stopped
				folder := filepath.Join(s.opts.StateDir, "logins", harness, second)
				require.NoError(t, os.MkdirAll(folder, 0o700))
				require.NoError(t, s.RemoveAccount(harness, second))
				if restarted {
					require.NoError(t, g.Close())
					g = openGuard(t, s.opts.StateDir, e)
					s.SetLoginFolders(&WorkspaceProvider{Guard: g})
					s.WorkspaceGoesOn("ada", second, true)
					asked := func() (n int) { e.set(func() { n = e.askedOf[second] }); return n }
					before := asked()
					assert.Equal(t, needsSignIn, s.LoginWaits(t.Context(), "ada"), "no other task begins on it")
					assert.Equal(t, before, asked(), "the engine is not asked of it")
					startTask(t, s, "ada", "m1")
				}
				assert.Equal(t, stopped, e.stopped, "its workspace runs on")
				assert.Equal(t, second, s.using["ada"])

				if c.said == "" {
					require.NoError(t, s.ReportTask("instance-1", "ada", "t-m1", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m1"}))
				} else {
					records := askTask(t, s, "ada", "m1", c.said)
					require.Eventually(t, func() bool {
						record, err := records.Get("m1")
						return err == nil && record.Retry == c.want
					}, 5*time.Second, time.Millisecond, "the host is answered %s", c.want)
				}
				account, err = s.EngineAccount("ada")
				require.NoError(t, err)
				assert.Equal(t, accounts.DefaultID, account.ID)
				assert.Empty(t, s.LoginWaits(t.Context(), "ada"))
				assert.NoDirExists(t, folder, "nothing brings it back")
				list, err := s.opts.Accounts.List(harness)
				require.NoError(t, err)
				assert.Len(t, list, 1)
				assert.False(t, g.SignedInOnce(harness, second))
			})
		}
	}
}

func TestSetLoginFolders_FillsInOnceWhichLoginAnAccountOfAnEarlierRecordHas(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	g.work.Wait()
	require.Equal(t, accounts.LoginSubscription, s.opts.Accounts.LoginOf(harness, accounts.DefaultID))
	restart := func(console ...string) string {
		require.NoError(t, g.Close())
		e.set(func() { e.consoles = console })
		g = openGuard(t, s.opts.StateDir, e)
		s.SetLoginFolders(&WorkspaceProvider{Guard: g})
		list, err := s.Accounts(harness)
		require.NoError(t, err)
		return list[0].Method
	}
	assert.Empty(t, restart(accounts.DefaultID), "what is kept is not read off the folder a Bot can write")
	require.NoError(t, s.opts.Accounts.SetLogin(harness, accounts.DefaultID, ""))
	assert.Equal(t, v1alpha1.MethodConsole, restart(accounts.DefaultID))
	assert.Equal(t, v1alpha1.MethodConsole, restart(), "it is filled in once")

	// A daemon that ends before the account was marked for its sign-in.
	require.NoError(t, s.opts.Accounts.SetLogin(harness, accounts.DefaultID, ""))
	g.mu.Lock()
	g.signedInLocked(harness, accounts.DefaultID, accounts.LoginConsole)
	g.mu.Unlock()
	assert.Equal(t, v1alpha1.MethodConsole, restart())
}

func TestFolderLogin_ATaskRefusedOnALoginOfAnUnknownOwnerAsksForASignInAndALimitDoesNot(t *testing.T) {
	e := &loginEngine{unnamed: ErrSignedOut, written: "one"}
	s, _ := guardedPlace(t, e)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	_, err := s.EngineAccount("ada")
	require.NoError(t, err)

	askedOf(t, s, "m1", func() {}, saidLimit)
	list, err := s.Accounts(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	require.Equal(t, string(accounts.StateResting), list[0].State)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)

	assert.Equal(t, bot.RetryRun, askedOf(t, s, "m2", func() {}, refusedLogin))
	loginState(t, s, v1alpha1.LoginExpired)
}

func TestFolderLogin_ASignInTheEngineDoesNotOfferSaysSo_LOGIN3(t *testing.T) {
	e := &loginEngine{noSignIn: errors.Join(ErrLoginUnsupported, errors.New("no Console account"))}
	s, _ := guardedPlace(t, e)
	l, err := s.StartLogin(t.Context(), hostworkspace.ClaudeHarness, "", v1alpha1.MethodConsole)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionFailed, l.Session.State)
	assert.Equal(t, v1alpha1.SessionUnsupported, l.Session.Reason)
}

func TestFolderLogin_AConsoleAccountLeftAloneIsInUseOnceThePersonSignsInToItAgain(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	s, _ := guardedPlace(t, e)
	signIn := func(account, method string) {
		l, err := s.StartLogin(t.Context(), harness, account, method)
		require.NoError(t, err)
		l, err = s.AnswerLoginCode(t.Context(), harness, l.Session.ID, "good")
		require.NoError(t, err)
		require.Equal(t, v1alpha1.SessionSucceeded, l.Session.State)
	}
	inUse := func() string {
		list, err := s.Accounts(harness)
		require.NoError(t, err)
		for _, a := range list {
			if a.InUse {
				return a.ID
			}
		}
		return ""
	}
	signIn(v1alpha1.NewAccount, "")
	subscription := inUse()
	require.NotEmpty(t, subscription)
	signIn("", v1alpha1.MethodConsole)
	require.Equal(t, subscription, inUse(), "it is signed in to beside the one in use")
	require.NoError(t, s.RemoveAccount(harness, subscription))
	assert.Empty(t, inUse())
	_, err := s.EngineAccount("ada")
	require.ErrorIs(t, err, ErrAuthExhausted, "she does not go on with it by herself")
	signIn("", v1alpha1.MethodConsole)
	assert.Equal(t, accounts.DefaultID, inUse())
	_, err = s.EngineAccount("ada")
	assert.NoError(t, err)
}
