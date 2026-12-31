package daemon

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// ownPlace is a guarded place, signed in to the place's own login, whose PC can turn a Bot's isolation
// off. open is whether ada's is.
func ownPlace(t *testing.T) (s *service, e *loginEngine, open *bool) {
	t.Helper()
	e = &loginEngine{}
	s, _ = guardedPlace(t, e)
	open = new(bool)
	s.mu.Lock()
	s.opts.Unisolates = func(uid string) bool { return *open && uid == s.botUIDs["ada"] }
	s.mu.Unlock()
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)

	return s, e, open
}

// signInOwn signs the own login of the Bot in, with the code the stand-in takes or refuses.
func signInOwn(t *testing.T, s *service, name, code string) *v1alpha1.LoginSession {
	t.Helper()
	l, err := s.StartOwnLogin(t.Context(), hostworkspace.ClaudeHarness, name, "")
	require.NoError(t, err)
	require.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State, l.Session.Message)
	l, err = s.AnswerLoginCode(t.Context(), hostworkspace.ClaudeHarness, l.Session.ID, code)
	require.NoError(t, err)

	return l.Session
}

// turn writes the PC's entry for ada.
func turn(s *service, open *bool, to bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	*open = to
}

func engineOf(t *testing.T, s *service, name string) (EngineAccount, error) {
	t.Helper()
	var account EngineAccount
	var err error
	require.Eventually(t, func() bool {
		account, err = s.EngineAccount(name)
		return err == nil || errors.Is(err, ErrAuthExhausted)
	}, 5*time.Second, 5*time.Millisecond)

	return account, err
}

func ownAccounts(t *testing.T, s *service) []v1alpha1.Account {
	t.Helper()
	list, err := s.Accounts(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	var own []v1alpha1.Account
	for _, a := range list {
		if a.BotIdentity != "" {
			own = append(own, a)
		}
	}

	return own
}

func TestOwnLogin_AnUnisolatedBotWaitsForItsOwnSignInAndRunsOnItAlone_LOGIN15(t *testing.T) {
	s, _, open := ownPlace(t)
	account, err := engineOf(t, s, "ada")
	require.NoError(t, err)
	require.Equal(t, accounts.DefaultID, account.ID, "control: isolated, it runs on the place's")
	putRuns(t, s, "bo", hostworkspace.ClaudeHarness, "")
	require.Equal(t, v1alpha1.SessionFailed, signInOwn(t, s, "ada", "bad").State)
	assert.Empty(t, ownAccounts(t, s), "a sign-in that failed leaves no account")

	turn(s, open, true)

	account, err = engineOf(t, s, "ada")
	require.ErrorIs(t, err, ErrAuthExhausted, "the login it was on is not its own")
	assert.Equal(t, ownLoginNeeded, account.Message)
	s.mu.Lock()
	ada := s.objects[v1alpha1.KindBot+"/ada"].value.(*declaration.Bot)
	assert.Equal(t, v1alpha1.ReasonSignInNeeded, s.waitReasonLocked(ada))
	woken := s.wakes["ada"]
	s.mu.Unlock()

	require.Equal(t, v1alpha1.SessionSucceeded, signInOwn(t, s, "ada", "good").State)

	own := ownAccounts(t, s)
	require.Len(t, own, 1)
	s.mu.Lock()
	assert.Equal(t, s.botUIDs["ada"], own[0].BotIdentity)
	assert.Greater(t, s.wakes["ada"], woken, "the sign-in wakes the Bot that waits for it")
	s.mu.Unlock()
	assert.False(t, own[0].InUse)
	account, err = engineOf(t, s, "ada")
	require.NoError(t, err)
	assert.Equal(t, own[0].ID, account.ID)
	other, err := engineOf(t, s, "bo")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, other.ID)

	require.Equal(t, v1alpha1.SessionSucceeded, signInOwn(t, s, "ada", "good").State)
	assert.Len(t, ownAccounts(t, s), 1, "signed in again, not once more")

	turn(s, open, false)
	account, err = engineOf(t, s, "ada")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, account.ID, "isolated again, it is back on the login it had")
}

func TestOwnLogin_NoBotThatNamesItRunsOnIt_LOGIN15(t *testing.T) {
	s, _, _ := ownPlace(t)
	require.Equal(t, v1alpha1.SessionSucceeded, signInOwn(t, s, "ada", "good").State)
	own := ownAccounts(t, s)
	require.Len(t, own, 1)

	putBot(t, s, "bo", "", `"harness":"claude-code","accounts":["`+own[0].ID+`"]`, "")
	account, err := engineOf(t, s, "bo")
	require.ErrorIs(t, err, ErrAuthExhausted)
	assert.Empty(t, account.ID)
	assert.ErrorIs(t, s.UseAccount(hostworkspace.ClaudeHarness, own[0].ID), ErrInvalidRequest)
	// What names a Bot's own login to the store is nothing a declaration says.
	s.mu.Lock()
	mark := accounts.OwnLogin(s.botUIDs["ada"])[0]
	s.mu.Unlock()
	said, err := json.Marshal([]string{mark})
	require.NoError(t, err)
	_, _, err = s.PutObject(v1alpha1.KindBot, "cy", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"cy"},"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code","accounts":`+string(said)+`}}}`), Precondition{})
	assert.ErrorContains(t, err, "spec.agent.accounts")
}

func TestOwnLogin_IsNoLoginOfThePlaces_LOGIN15(t *testing.T) {
	e := &loginEngine{}
	s, _ := guardedPlace(t, e)
	loginState(t, s, v1alpha1.LoginMissing)
	s.mu.Lock()
	s.opts.Unisolates = func(string) bool { return false }
	s.mu.Unlock()

	require.Equal(t, v1alpha1.SessionSucceeded, signInOwn(t, s, "ada", "good").State)

	loginState(t, s, v1alpha1.LoginMissing)
}

func TestStartOwnLogin_IsRefusedForABotThatTakesNone_LOGIN15(t *testing.T) {
	cases := map[string]func(t *testing.T, s *service){
		"a place that turns no Bot's isolation off": func(_ *testing.T, s *service) { s.opts.Unisolates = nil },
		"developer mode": func(_ *testing.T, s *service) { s.opts.UnsandboxedProvider = "other" },
		"a confined Bot": func(t *testing.T, s *service) {
			putBot(t, s, "dee", "", `"harness":"claude-code","confined":true`, "")
		},
		"a Bot that requires a sandbox": func(t *testing.T, s *service) {
			putBot(t, s, "bo", `,"annotations":{"`+v1alpha1.SandboxAnnotation+`":"true"}`, `"harness":"claude-code"`, "")
		},
		"a Bot on a key": func(t *testing.T, s *service) {
			putBot(t, s, "bo", "", `"harness":"claude-code","auth":"apiKey"`, "")
		},
		"another harness":                 func(t *testing.T, s *service) { putBot(t, s, "bo", "", `"harness":"codex"`, "") },
		"a workspace at another provider": func(_ *testing.T, s *service) { s.opts.HostProvider = "host" },
	}
	for why, change := range cases {
		t.Run(why, func(t *testing.T) {
			s, e, _ := ownPlace(t)
			putRuns(t, s, "bo", hostworkspace.ClaudeHarness, "")
			signIns, name := len(e.signIns), "bo"
			if strings.HasPrefix(why, "a confined") {
				// A Bot is made confined or not.
				name = "dee"
			}
			change(t, s)

			_, err := s.StartOwnLogin(t.Context(), hostworkspace.ClaudeHarness, name, "")

			assert.ErrorIs(t, err, ErrInvalidRequest)
			assert.Len(t, e.signIns, signIns)
		})
	}
	s, _, _ := ownPlace(t)
	_, err := s.StartOwnLogin(t.Context(), hostworkspace.ClaudeHarness, "nobody", "")
	assert.ErrorIs(t, err, ErrNotFound)
}

func ownFolder(s *service, account string) string {
	return filepath.Join(s.opts.StateDir, "logins", hostworkspace.ClaudeHarness, account)
}

// The engine is asked to log out while the login is still there, and of a Bot's own login alone.
func TestRemoveAccount_HasTheEngineLogOutOfABotsOwnLogin_LOGIN15(t *testing.T) {
	for name, fails := range map[string]error{"the engine logs out": nil, "the logout fails": assert.AnError} {
		t.Run(name, func(t *testing.T) {
			s, engine, _ := ownPlace(t)
			require.Equal(t, v1alpha1.SessionSucceeded, signInOwn(t, s, "ada", "good").State)
			id := ownAccounts(t, s)[0].ID
			engine.set(func() { engine.signOutErr = fails })

			require.NoError(t, s.RemoveAccount(hostworkspace.ClaudeHarness, id))

			engine.set(func() {
				assert.Equal(t, []string{hostworkspace.ClaudeHarness + "/" + id}, engine.signedOut)
			})
			assert.Empty(t, ownAccounts(t, s))
		})
	}
}

func TestOwnLogin_GoesWhenItsBotIsDeleted_LOGIN15(t *testing.T) {
	s, _, _ := ownPlace(t)
	require.Equal(t, v1alpha1.SessionSucceeded, signInOwn(t, s, "ada", "good").State)
	id := ownAccounts(t, s)[0].ID
	require.NoError(t, os.MkdirAll(ownFolder(s, id), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(ownFolder(s, id), "login"), []byte("x"), 0o600))

	// The folder cannot be removed at first.
	require.NoError(t, os.Chmod(filepath.Dir(ownFolder(s, id)), 0o500))
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(ownFolder(s, id)), 0o700) })
	require.NoError(t, s.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}))

	assert.Empty(t, ownAccounts(t, s), "no Bot's from the deletion on")
	gone, err := s.opts.Accounts.Gone(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	assert.Equal(t, []string{id}, gone)

	require.NoError(t, os.Chmod(filepath.Dir(ownFolder(s, id)), 0o700))
	s.sweepOwnLogins()

	gone, err = s.opts.Accounts.Gone(hostworkspace.ClaudeHarness)
	require.NoError(t, err)
	assert.Empty(t, gone)
	assert.NoDirExists(t, ownFolder(s, id))
}

func TestOwnLogin_IsThrownAwayWhereItsBotTakesNoneWhenTheSignInEnds_LOGIN15(t *testing.T) {
	cases := map[string]func(t *testing.T, s *service){
		"deleted": func(t *testing.T, s *service) {
			require.NoError(t, s.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}))
		},
		"a sandbox required": func(t *testing.T, s *service) {
			putBot(t, s, "ada", `,"annotations":{"`+v1alpha1.SandboxAnnotation+`":"true"}`, `"harness":"claude-code"`, "")
		},
	}
	for why, change := range cases {
		t.Run(why, func(t *testing.T) {
			s, _, _ := ownPlace(t)
			l, err := s.StartOwnLogin(t.Context(), hostworkspace.ClaudeHarness, "ada", "")
			require.NoError(t, err)
			require.Equal(t, v1alpha1.SessionWaitingForCode, l.Session.State, l.Session.Message)
			change(t, s)

			l, err = s.AnswerLoginCode(t.Context(), hostworkspace.ClaudeHarness, l.Session.ID, "good")

			require.NoError(t, err)
			assert.Equal(t, v1alpha1.SessionFailed, l.Session.State)
			assert.Empty(t, ownAccounts(t, s))
			held, pending, err := s.opts.Accounts.Known(hostworkspace.ClaudeHarness)
			require.NoError(t, err)
			assert.Equal(t, []string{accounts.DefaultID}, held)
			assert.Empty(t, pending)
		})
	}
}

func TestOwnLogin_ThatExpiredIsNoOtherBotsReason_LOGIN15(t *testing.T) {
	s, _, open := ownPlace(t)
	require.Equal(t, v1alpha1.SessionSucceeded, signInOwn(t, s, "ada", "good").State)
	id := ownAccounts(t, s)[0].ID
	// bo runs on none of the place's accounts, for a reason that is no expired login.
	putBot(t, s, "bo", "", `"harness":"claude-code","accounts":["ffffffffffff"]`, "")
	turn(s, open, true)
	require.NoError(t, s.opts.Accounts.Expire(hostworkspace.ClaudeHarness, id))

	s.mu.Lock()
	defer s.mu.Unlock()
	bo, _ := s.botLocked("bo")
	ada, _ := s.botLocked("ada")
	why, exhausted := s.authExhaustedLocked(bo)
	own, _ := s.authExhaustedLocked(ada)

	assert.False(t, exhausted, why)
	assert.NotEmpty(t, own, "control: it is ada's reason")
}
