package daemon

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func putClaudeBot(t *testing.T, s *service, name, agent string) {
	t.Helper()
	_, _, err := s.PutObject(v1alpha1.KindBot, name, []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"`+name+`"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"`+agent+`},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{})
	require.NoError(t, err)
}

// accountNow is the harness's account id as the place answers it.
func accountNow(t *testing.T, s *service, id string) v1alpha1.Account {
	t.Helper()
	list, err := s.Accounts(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	for _, a := range list {
		if a.ID == id {
			return a
		}
	}
	require.Fail(t, "no account "+id)
	return v1alpha1.Account{}
}

func reasonOf(t *testing.T, s *service, name, id string) string {
	t.Helper()
	m, err := s.Message(name, id)
	require.NoError(t, err)
	return m.Reason
}

func TestAccounts_NamesTheBotsThatWaitForASignIn_ACCT6(t *testing.T) {
	e := &loginEngine{}
	keys := t.TempDir()
	s, _ := guardedPlaceOf(t, e, WorkspaceProvider{EgressGateway: keys})
	putClaudeBot(t, s, "zoe", "")
	putClaudeBot(t, s, "declares-a-key", `,"auth":"apiKey"`)
	putClaudeBot(t, s, "has-a-key", "")
	putClaudeBot(t, s, "declares-a-login", `,"auth":"subscription"`)
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(keys), 0o700))
	key := []egresssocket.Model{{Provider: "anthropic", Secret: "gkey", Placeholder: "garam-secret-k"}}
	require.NoError(t, egresssocket.WriteModels(keys, "has-a-key", key))
	require.NoError(t, egresssocket.WriteModels(keys, "declares-a-login", key))
	putClaudeBot(t, s, "stopped", "")
	_, err := s.SetStopped("stopped", true)
	require.NoError(t, err)
	for _, name := range []string{"ada", "has-a-key", "stopped"} {
		_, err = s.GiveMessage(name, "m", v1alpha1.NewMessage{Content: "hello"})
		require.NoError(t, err)
	}

	assert.Equal(t, []string{"declares-a-login"}, accountNow(t, s, accounts.DefaultID).WaitingBots,
		"the others may have a key the desktop has not listed")
	require.NoError(t, egresssocket.MarkModelsListed(keys))
	a := accountNow(t, s, accounts.DefaultID)
	assert.Equal(t, v1alpha1.SignInNeeded, a.SignIn)
	assert.Equal(t, []string{"ada", "declares-a-login", "zoe"}, a.WaitingBots)
	assert.Equal(t, v1alpha1.ReasonSignInNeeded, reasonOf(t, s, "ada", "m"))
	assert.Empty(t, reasonOf(t, s, "has-a-key", "m"))
	assert.Empty(t, reasonOf(t, s, "stopped", "m"))

	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	a = accountNow(t, s, accounts.DefaultID)
	assert.Empty(t, a.SignIn)
	assert.Empty(t, a.WaitingBots)
	assert.Empty(t, reasonOf(t, s, "ada", "m"))
}

func TestMessage_SaysWhyItsBotWaitsForItsModelKey_MSG12(t *testing.T) {
	const listed, unlisted = true, false
	missing := func(why string) []egresssocket.Model {
		return []egresssocket.Model{{Provider: "anthropic", Missing: why}}
	}
	for name, tt := range map[string]struct {
		agent  string
		listed bool
		models []egresssocket.Model
		want   string
	}{
		"no key is listed yet":              {"", unlisted, nil, v1alpha1.ReasonModelKeysUnlisted},
		"its key has no value":              {"", listed, missing(egresssocket.MissingValue), v1alpha1.ReasonModelKeyMissing},
		"its key has no use":                {"", listed, missing(egresssocket.MissingRefused), v1alpha1.ReasonModelKeyRefused},
		"it declares a key and has none":    {`,"auth":"apiKey"`, listed, nil, v1alpha1.ReasonNoModelKey},
		"it declares a login":               {`,"auth":"subscription"`, unlisted, missing(egresssocket.MissingValue), v1alpha1.ReasonSignInNeeded},
		"another provider's key is missing": {"", listed, []egresssocket.Model{{Provider: "openai", Missing: egresssocket.MissingValue}}, v1alpha1.ReasonSignInNeeded},
		"it has a key":                      {"", unlisted, []egresssocket.Model{{Provider: "anthropic", Secret: "g", Placeholder: "p"}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			keys := t.TempDir()
			s, _ := guardedPlaceOf(t, &loginEngine{}, WorkspaceProvider{EgressGateway: keys})
			require.NoError(t, os.MkdirAll(egresssocket.Sockets(keys), 0o700))
			require.NoError(t, egresssocket.WriteModels(keys, "zoe", tt.models))
			if tt.listed {
				require.NoError(t, egresssocket.MarkModelsListed(keys))
			}
			putClaudeBot(t, s, "zoe", tt.agent)
			_, err := s.GiveMessage("zoe", "m", v1alpha1.NewMessage{Content: "hello"})
			require.NoError(t, err)
			assert.Equal(t, tt.want, reasonOf(t, s, "zoe", "m"))

			_, err = s.SetStopped("zoe", true)
			require.NoError(t, err)
			assert.Empty(t, reasonOf(t, s, "zoe", "m"), "a stopped Bot waits for its start")
		})
	}
}

// A list read before a key was given, and a mark read after, would say that the Bot has none. The list
// is a pipe here, so that its reader waits until it is written.
func TestModelKeyOf_AKeyGivenWhileItReadsIsNoReasonToRunOnTheLogin(t *testing.T) {
	keys := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(keys), 0o700))
	list := egresssocket.ModelsFile(keys, "ada")
	require.NoError(t, syscall.Mkfifo(list, 0o600))
	read := make(chan error, 1)
	go func() {
		_, _, err := modelKeyOf(keys, "ada", hostworkspace.ClaudeHarness, "")
		read <- err
	}()
	// It opens once the list is being read.
	old, err := os.OpenFile(list, os.O_WRONLY, 0)
	require.NoError(t, err)
	require.NoError(t, egresssocket.MarkModelsListed(keys))
	_, err = old.WriteString("[]")
	require.NoError(t, err)
	require.NoError(t, old.Close())
	var wait keyWait
	require.ErrorAs(t, <-read, &wait)
	assert.Equal(t, keyWait(v1alpha1.ReasonModelKeysUnlisted), wait)
}

func TestAccounts_NamesABotAtTheAccountItWaitsForAlone_ACCT6(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	s, _ := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	second := e.signIns[1].account
	putClaudeBot(t, s, "zoe", `,"accounts":["`+second+`"]`)

	// The first account's login is refused: ada, who may use both, waits there and zoe does not wait.
	require.NoError(t, s.opts.Accounts.Expire(harness, second))
	assert.Empty(t, accountNow(t, s, accounts.DefaultID).WaitingBots, "ada runs there")
	assert.Equal(t, []string{"zoe"}, accountNow(t, s, second).WaitingBots)
	require.NoError(t, s.opts.Accounts.Expire(harness, accounts.DefaultID))
	assert.Equal(t, []string{"ada"}, accountNow(t, s, accounts.DefaultID).WaitingBots)
	assert.Equal(t, []string{"zoe"}, accountNow(t, s, second).WaitingBots)

	require.NoError(t, s.opts.Accounts.Rest(harness, accounts.DefaultID, time.Now().Add(time.Hour)))
	assert.Empty(t, accountNow(t, s, accounts.DefaultID).WaitingBots, "she waits for the rest to end")
}

func TestMessage_SaysThatItWaitsForAUsageLimit_MSG12(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	s, _ := guardedPlace(t, &loginEngine{})
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	_, err := s.GiveMessage("ada", "m", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)
	assert.Empty(t, reasonOf(t, s, "ada", "m"))

	until := time.Now().Add(time.Hour)
	require.NoError(t, s.opts.Accounts.Rest(harness, accounts.DefaultID, until))
	assert.Equal(t, v1alpha1.ReasonUsageLimit, reasonOf(t, s, "ada", "m"))
	s.mu.Lock()
	ada, ok := s.botLocked("ada")
	require.True(t, ok)
	says := s.availableLocked(ada).Message
	s.mu.Unlock()
	assert.Equal(t, "auth exhausted, resumes "+until.UTC().Format(time.RFC3339), says)

	require.NoError(t, s.opts.Accounts.Expire(harness, accounts.DefaultID))
	assert.Equal(t, v1alpha1.ReasonSignInNeeded, reasonOf(t, s, "ada", "m"), "a sign-in is the person's to do")
	require.NoError(t, s.opts.Accounts.SignedIn(harness, accounts.DefaultID))
	assert.Empty(t, reasonOf(t, s, "ada", "m"))
}

// inDoubt has the engine give no answer from now on, and the guard hold the account's login in doubt as it
// does after guardDoubts of that. The check that follows a sign-in may be under way with an answer, which
// is of the login before the suspicion and so counts no more.
func inDoubt(g *LoginGuard, e *loginEngine, account string, bots ...string) {
	e.set(func() { e.err = errors.New("the provider was not reached") })
	key := hostworkspace.ClaudeHarness + "/" + account
	g.mu.Lock()
	defer g.mu.Unlock()
	l := *g.loginLocked(key)
	l.Suspect, l.Bots = true, bots
	g.kept.Logins[key], g.doubted[key] = &l, true
}

func TestAccounts_SaysThatASignInMayBeNeeded_ACCT6(t *testing.T) {
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	inDoubt(g, e, accounts.DefaultID)

	a := accountNow(t, s, accounts.DefaultID)
	assert.Equal(t, v1alpha1.SignInMayBeNeeded, a.SignIn)
	assert.Equal(t, string(accounts.StateReady), a.State, "only a confirmed answer says that a login ended")
	assert.Empty(t, a.WaitingBots, "the daemon asks the engine again, and the person nothing")
	s.refreshFolderLogin(hostworkspace.ClaudeHarness)
	loginState(t, s, v1alpha1.LoginLoggedIn)
	_, err := s.GiveMessage("ada", "m", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.ReasonEngineUnanswered, reasonOf(t, s, "ada", "m"))
}

func TestMessage_SaysThatItsBotsEngineGivesNoAnswerForLong_MSG12(t *testing.T) {
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	// The look after the sign-in is over, which would clear what the test has the guard hold.
	lookedAt(t, s, g)
	_, err := s.GiveMessage("ada", "m", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)
	missedFor := func(d time.Duration) {
		g.mu.Lock()
		defer g.mu.Unlock()
		now := g.opts.Now()
		g.unanswered[hostworkspace.ClaudeHarness+"/"+accounts.DefaultID] = missedAnswers{since: now.Add(-d), last: now}
	}
	askedFor := func(d time.Duration) {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.checks[hostworkspace.ClaudeHarness+"/"+accounts.DefaultID] = &loginCheck{began: g.opts.Now().Add(-d), end: func() {}, done: make(chan struct{})}
	}
	askedFor(guardSlow - 10*time.Second)
	assert.Empty(t, reasonOf(t, s, "ada", "m"), "the first question has not been answered yet")
	askedFor(guardSlow)
	assert.Equal(t, v1alpha1.ReasonEngineUnanswered, reasonOf(t, s, "ada", "m"), "nor for long, though none was missed")
	g.mu.Lock()
	delete(g.checks, hostworkspace.ClaudeHarness+"/"+accounts.DefaultID)
	g.mu.Unlock()
	missedFor(guardSlow - 10*time.Second)
	assert.Empty(t, reasonOf(t, s, "ada", "m"), "it may answer any moment")
	missedFor(guardSlow)
	assert.Equal(t, v1alpha1.ReasonEngineUnanswered, reasonOf(t, s, "ada", "m"))
	_, err = s.SetStopped("ada", true)
	require.NoError(t, err)
	assert.Empty(t, reasonOf(t, s, "ada", "m"), "a stopped Bot waits for its start")
	_, err = s.SetStopped("ada", false)
	require.NoError(t, err)

	require.Empty(t, checked(t, g, "ada"))
	assert.Empty(t, reasonOf(t, s, "ada", "m"), "the engine answered")
}

// refusedByGuard has the guard hold the account's login refused, as after it found ada could have changed it.
func refusedByGuard(t *testing.T, s *service, g *LoginGuard, account string) {
	t.Helper()
	key := hostworkspace.ClaudeHarness + "/" + account
	g.mu.Lock()
	// A new one, so that a check under way since the sign-in does not answer for it.
	l := *g.loginLocked(key)
	l.Refused, l.Bots = LoginReplaced, []string{"ada"}
	g.kept.Logins[key] = &l
	g.mu.Unlock()
	require.NoError(t, s.opts.Accounts.Expire(hostworkspace.ClaudeHarness, account))
}

func TestAccounts_ABotThatMovedOnBeforeWaitsForNoSignIn_ACCT6(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	available := func(s *service) string {
		s.mu.Lock()
		defer s.mu.Unlock()
		bot, ok := s.botLocked("ada")
		require.True(t, ok)
		return s.availableLocked(bot).Message
	}
	for name, tt := range map[string]struct {
		change func(t *testing.T, s *service, g *LoginGuard, e *loginEngine)
		says   string
		// waiting are the Bots that then wait for a sign-in, and reason what their messages say.
		waiting []string
		reason  string
	}{
		"refused": {func(t *testing.T, s *service, g *LoginGuard, e *loginEngine) {
			e.set(func() { e.err = errors.New("the provider is not reached") })
			refusedByGuard(t, s, g, accounts.DefaultID)
		}, "needs a new sign-in", []string{"ada"}, v1alpha1.ReasonSignInNeeded},
		"in doubt": {func(_ *testing.T, _ *service, g *LoginGuard, e *loginEngine) {
			inDoubt(g, e, accounts.DefaultID, "ada")
		}, notConfirmed, nil, v1alpha1.ReasonEngineUnanswered},
	} {
		t.Run(name, func(t *testing.T) {
			e := &loginEngine{}
			s, g := guardedPlace(t, e)
			require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
			require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
			second := e.signIns[1].account
			_, err := s.GiveMessage("ada", "m", v1alpha1.NewMessage{Content: "hello"})
			require.NoError(t, err)
			_, err = s.EngineAccount("ada")
			require.NoError(t, err)
			require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
			require.NoError(t, s.opts.Accounts.Rest(harness, accounts.DefaultID, time.Now().Add(time.Hour)))
			account, err := s.EngineAccount("ada")
			require.NoError(t, err)
			require.Equal(t, second, account.ID)

			tt.change(t, s, g, e)
			assert.Empty(t, accountNow(t, s, accounts.DefaultID).WaitingBots)
			assert.Empty(t, reasonOf(t, s, "ada", "m"))
			assert.NotContains(t, available(s), "sign-in")

			// Her workspace is asked for again: she may be what changed the first login, and waits there.
			_, err = s.EngineAccount("ada")
			require.ErrorIs(t, err, ErrAuthExhausted)
			assert.Equal(t, tt.waiting, accountNow(t, s, accounts.DefaultID).WaitingBots)
			assert.Empty(t, accountNow(t, s, second).WaitingBots)
			assert.Equal(t, tt.reason, reasonOf(t, s, "ada", "m"))
			assert.Contains(t, available(s), tt.says)
		})
	}
}

func TestMessage_ATaskThatRunsWaitsForNoSignInUntilItIsHeldAgain_MSG12(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	s, g := guardedPlace(t, &loginEngine{})
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	_, err := s.EngineAccount("ada")
	require.NoError(t, err)
	for _, id := range []string{"runs", "next"} {
		_, err := s.GiveMessage("ada", id, v1alpha1.NewMessage{Content: "hello"})
		require.NoError(t, err)
	}
	startTask(t, s, "ada", "runs")
	require.NoError(t, s.opts.Accounts.Expire(harness, accounts.DefaultID))
	assert.Equal(t, v1alpha1.ReasonSignInNeeded, reasonOf(t, s, "ada", "runs"), "it is taken and not let run yet")
	require.NoError(t, s.opts.Accounts.Renewed(harness, accounts.DefaultID))
	require.Equal(t, http.StatusOK, environmentOf(t, s).Code)
	require.NoError(t, s.opts.Accounts.Expire(harness, accounts.DefaultID))
	assert.Empty(t, reasonOf(t, s, "ada", "runs"))
	assert.Equal(t, v1alpha1.ReasonSignInNeeded, reasonOf(t, s, "ada", "next"))

	// The workspace is stopped over the login: the task runs again in the next one.
	require.NoError(t, LoginStops(s.opts.StateDir, "ada"))
	assert.Equal(t, v1alpha1.ReasonSignInNeeded, reasonOf(t, s, "ada", "runs"))
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), "ada"))
	require.NoError(t, records.LoginStopSeen())
	require.Empty(t, reasonOf(t, s, "ada", "runs"))
	refusedByGuard(t, s, g, accounts.DefaultID)
	require.Equal(t, http.StatusServiceUnavailable, environmentOf(t, s).Code)
	assert.Equal(t, v1alpha1.ReasonSignInNeeded, reasonOf(t, s, "ada", "runs"), "its host was told to wait")
}

func TestLoginValues_AreTheSameOnceTheDaemonStartedAgain(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	s, g := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	_, err := s.EngineAccount("ada")
	require.NoError(t, err)
	_, err = s.GiveMessage("ada", "m", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, environmentOf(t, s).Code, "the engine said whose the login is")
	e.put("another")
	require.Equal(t, http.StatusServiceUnavailable, environmentOf(t, s).Code)
	changes, err := s.LoginChanges(harness)
	require.NoError(t, err)
	require.NotEmpty(t, changes)
	require.NoError(t, g.Close())

	made, err := NewService(s.opts)
	require.NoError(t, err)
	again, ok := made.(*service)
	require.True(t, ok)
	again.SetLoginFolders(&WorkspaceProvider{Guard: openGuard(t, s.opts.StateDir, e)})
	a := accountNow(t, again, accounts.DefaultID)
	assert.Equal(t, v1alpha1.SignInNeeded, a.SignIn)
	assert.Equal(t, []string{"ada"}, a.WaitingBots)
	assert.Equal(t, v1alpha1.ReasonSignInNeeded, reasonOf(t, again, "ada", "m"))
	kept, err := again.LoginChanges(harness)
	require.NoError(t, err)
	assert.Equal(t, encoded(changes), encoded(kept))
}

func TestMessage_SaysThatTheEndOfItsLoginStoppedIt_MSG12(t *testing.T) {
	s, _ := guardedPlace(t, &loginEngine{})
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), "ada"))
	for _, id := range []string{"cut", "failed", "done"} {
		_, err := s.GiveMessage("ada", id, v1alpha1.NewMessage{Content: "hello"})
		require.NoError(t, err)
	}
	require.NoError(t, records.EndedByLogin("cut"))
	require.NoError(t, records.EndedByLogin("done"))
	require.NoError(t, records.Finish("done", "completed", "so far", time.Now()))
	for _, id := range []string{"cut", "failed"} {
		require.NoError(t, records.Finish(id, "failed", "so far", time.Now()))
	}
	assert.Equal(t, v1alpha1.ReasonSignInLost, reasonOf(t, s, "ada", "cut"))
	assert.Empty(t, reasonOf(t, s, "ada", "failed"))
	assert.Empty(t, reasonOf(t, s, "ada", "done"), "nothing of it was lost")
}

func TestLoginChanges_NameEveryBotThatRan_ACCT7(t *testing.T) {
	e := &loginEngine{}
	s, _ := guardedPlace(t, e)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)
	_, err := s.EngineAccount("ada")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, environmentOf(t, s).Code)
	e.put("another")
	require.Equal(t, http.StatusServiceUnavailable, environmentOf(t, s).Code)

	changes, err := s.LoginChanges(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	require.NotEmpty(t, changes)
	last := changes[len(changes)-1]
	assert.Equal(t, v1alpha1.LoginChangeReplaced, last.Change)
	assert.Equal(t, accounts.DefaultID, last.Account)
	assert.Equal(t, []string{"ada"}, last.Bots)
	require.NotNil(t, last.Since)
	other, err := s.LoginChanges("codex")
	require.NoError(t, err)
	assert.NotContains(t, other, last, "another engine's are its own")
	_, err = s.LoginChanges("opencode")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestLeftRecords_NamesTheFoldersThatHoldSomethingAndTellsAWatcher_ACCT8(t *testing.T) {
	p := newMovePlace(t)
	m := p.open(t)
	s, g := guardedPlaceOf(t, &loginEngine{}, WorkspaceProvider{Logins: m})
	loginState(t, s, v1alpha1.LoginMissing)
	require.NoError(t, g.Close(), "so that no news of the guard's is taken for the folders'")
	before := s.State(true).Cursor
	ready(t, m, "gb-ada", "ada", accounts.DefaultID)

	left, err := s.LeftRecords(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	assert.Equal(t, []v1alpha1.LeftRecords{{Folder: p.own, Unknown: 3}}, left)
	require.Eventually(t, func() bool { return s.State(true).Cursor != before }, 5*time.Second, time.Millisecond)
	none, err := s.LeftRecords("codex")
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestHandler_ServesTheLoginsNewsToTheOwnerAlone(t *testing.T) {
	s, _ := guardedPlace(t, &loginEngine{})
	for _, path := range []string{"/changes", "/records"} {
		for _, tt := range []struct {
			owners []int
			code   int
		}{{[]int{os.Geteuid()}, http.StatusOK}, {nil, http.StatusForbidden}} {
			h := NewHandler(s, func() []int { return []int{os.Geteuid()} }, tt.owners, slog.New(slog.DiscardHandler))
			r := httptest.NewRequestWithContext(screenPeer(t), http.MethodGet, "/daemon/v1alpha1/accounts/claude-code"+path, http.NoBody)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			assert.Equal(t, tt.code, w.Code, path)
		}
	}
}

// A place without login folders says why a message waits: nothing given is told from a value that is gone.
func TestMessage_SaysWhyItWaitsAtAPlaceWithNoLogin_MSG12(t *testing.T) {
	const key = `[{"provider":"anthropic","secret":"s","placeholder":"p"}]`
	for name, tt := range map[string]struct{ provider, agent, models, want string }{
		"it was given no key":                 {"host-sandbox", `"harness":"claude-code"`, "", v1alpha1.ReasonNoModelKey},
		"it declares a key":                   {"host-sandbox", `"harness":"claude-code","auth":"apiKey"`, "", v1alpha1.ReasonNoModelKey},
		"it declares a login":                 {"host-sandbox", `"harness":"claude-code","auth":"subscription"`, key, v1alpha1.ReasonNoModelKey},
		"its key has no value":                {"host-sandbox", `"harness":"claude-code"`, `[{"provider":"anthropic","missing":"value"}]`, v1alpha1.ReasonModelKeyMissing},
		"it has a key":                        {"host-sandbox", `"harness":"claude-code"`, key, ""},
		"opencode, of a provider of keys":     {"host-sandbox", `"harness":"opencode","model":"anthropic/x"`, "", v1alpha1.ReasonNoModelKey},
		"opencode, of a provider on the PC":   {"host-sandbox", `"harness":"opencode","model":"ollama/x"`, "", ""},
		"opencode, of its own provider":       {"host-sandbox", `"harness":"opencode","model":"opencode/x"`, "", ""},
		"opencode, of the model it chooses":   {"host-sandbox", `"harness":"opencode"`, "", v1alpha1.ReasonNoModelKey},
		"its workspace is another provider's": {"container", `"harness":"claude-code"`, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := loginFoldersPlace(t)
			dir := t.TempDir()
			require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
			require.NoError(t, egresssocket.MarkModelsListed(dir))
			if tt.models != "" {
				require.NoError(t, os.WriteFile(egresssocket.ModelsFile(dir, "ada"), []byte(tt.models), 0o600))
			}
			_, _, err := s.PutObject(v1alpha1.KindWorkspaceClass, "standard", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
				`"metadata":{"name":"standard"},"spec":{"provider":"`+tt.provider+`","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`), Precondition{})
			require.NoError(t, err)
			_, _, err = s.PutObject(v1alpha1.KindBot, "ada", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"},`+
				`"spec":{"persona":{"role":"Helper"},"agent":{`+tt.agent+`},`+
				`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{})
			require.NoError(t, err)
			s.SetLoginless(&WorkspaceProvider{Name: "host-sandbox", EgressGateway: dir, Loginless: true})
			_, err = s.GiveMessage("ada", "m", v1alpha1.NewMessage{Content: "hello"})
			require.NoError(t, err)
			assert.Equal(t, tt.want, reasonOf(t, s, "ada", "m"))
		})
	}
}
