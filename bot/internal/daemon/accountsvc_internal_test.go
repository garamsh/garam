package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// switchRecorder is a workspace provider that records the seedings it was asked for.
type switchRecorder struct {
	mu    sync.Mutex
	moved []string
}

func (r *switchRecorder) SwitchAccount(_ context.Context, name, id string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.moved = append(r.moved, name+"="+id)
	return 1, nil
}

func (r *switchRecorder) seen() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.moved...)
}

// accountPlace is a place whose Claude accounts are the default and one more,
// "second", with a Bot "mira" on claude-code and its running host.
func accountPlace(t *testing.T) (*service, *accounts.Store, *switchRecorder, *time.Time, string) {
	t.Helper()
	dir := t.TempDir()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	store := accounts.Open(clock).WithLogins(filepath.Join(dir, "accounts"), filepath.Join(dir, "logins"))
	second, err := store.Create("Second")
	require.NoError(t, err)

	recorder := &switchRecorder{}
	opts := Options{
		StateDir:        filepath.Join(dir, "state"),
		DeclarationsDir: filepath.Join(dir, "declarations"),
		BindingsDir:     filepath.Join(dir, "bindings"),
		Now:             clock,
		Accounts:        store,
		LoginOwners:     []int{1000},
	}
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	require.NoError(t, os.MkdirAll(opts.BindingsDir, 0o700))
	svc, err := NewService(opts)
	require.NoError(t, err)
	s := svc.(*service)
	s.SetAccountSwitchers([]AccountSwitcher{recorder})
	_, _, err = s.PutObject(v1alpha1.KindBot, "mira", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"mira"},"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"}}}`), Precondition{})
	require.NoError(t, err)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	return s, store, recorder, &now, second.ID
}

// startTask has the Bot's task start, as its host reports it.
func startTask(t *testing.T, s *service, name, id string) {
	t.Helper()
	require.NoError(t, s.ReportTask("instance-1", name, "t-"+id, hosting.Task{Summary: "review", Message: id}))
}

// endTask has the task end failed with the engine's words as its record's result.
func endTask(t *testing.T, s *service, name, id, result string) {
	t.Helper()
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), name))
	require.NoError(t, records.Create(id, s.opts.Now()))
	require.NoError(t, records.Finish(id, "failed", result, s.opts.Now()))
	require.NoError(t, s.ReportTask("instance-1", name, "t-"+id, hosting.Task{
		Summary: "review", Outcome: v1alpha1.OutcomeFailed, Message: id,
	}))
}

// failTask runs a task that starts and then fails with the engine's words.
func failTask(t *testing.T, s *service, name, id, result string) {
	t.Helper()
	startTask(t, s, name, id)
	endTask(t, s, name, id, result)
}

// conditionOf is the Bot's Available condition's reason and message.
func conditionOf(t *testing.T, s *service, name string) (reason, message string) {
	t.Helper()
	e, err := s.Object(v1alpha1.KindBot, name)
	require.NoError(t, err)
	var o struct {
		Status struct {
			Conditions []struct{ Type, Reason, Message string }
		}
	}
	require.NoError(t, json.Unmarshal(e.Object, &o))
	for _, c := range o.Status.Conditions {
		if c.Type == v1alpha1.ConditionAvailable {
			return c.Reason, c.Message
		}
	}
	require.Fail(t, "no Available condition")
	return "", ""
}

func TestEngineAccount_ChoosesTheFirstUsableAccountAndNoneForAnEngineThatIsNotKeptAsAccounts(t *testing.T) {
	s, _, _, _, _ := accountPlace(t)
	got, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, got.ID)

	_, _, err = s.PutObject(v1alpha1.KindBot, "kai", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"kai"},"spec":{"persona":{"role":"Dev"},"agent":{"harness":"antigravity"}}}`), Precondition{})
	require.NoError(t, err)
	got, err = s.EngineAccount("kai")
	require.NoError(t, err)
	assert.Empty(t, got.ID, "an engine the place keeps no accounts of has no account to choose")

	_, err = s.EngineAccount("nobody")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestAccountFailed_AUsageLimitRestsTheAccountAndTheBotMovesToTheNext(t *testing.T) {
	s, store, recorder, now, second := accountPlace(t)
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)

	failTask(t, s, "mira", "m1", "You've hit your usage limit. Try again in 2 hours.")

	list, err := store.List("claude-code")
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, accounts.StateResting, list[0].State)
	require.NotNil(t, list[0].RestUntil)
	assert.Equal(t, now.Add(2*time.Hour), *list[0].RestUntil)
	assert.Equal(t, []string{"mira=" + second}, recorder.seen(), "the running workspaces are seeded from the next account")
	got, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, second, got.ID)
}

func TestAccountFailed_AFailureThatIsNoLimitLeavesTheAccountsAlone(t *testing.T) {
	s, store, recorder, _, _ := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)

	failTask(t, s, "mira", "m1", "the tests failed: 3 of 40")

	list, err := store.List("claude-code")
	require.NoError(t, err)
	for _, a := range list {
		assert.Equal(t, accounts.StateReady, a.State)
	}
	assert.Empty(t, recorder.seen())
}

func TestAccountFailed_ARefusedLoginExpiresTheAccountAndTheBotStaysUntilThePersonChoosesAnother(t *testing.T) {
	s, store, recorder, _, second := accountPlace(t)
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)

	failTask(t, s, "mira", "m1", "OAuth token has expired. Please run /login")

	list, err := store.List("claude-code")
	require.NoError(t, err)
	assert.Equal(t, accounts.StateExpired, list[0].State)
	assert.Empty(t, recorder.seen(), "a limit alone has a Bot go on with another account")
	_, err = s.EngineAccount("mira")
	require.ErrorIs(t, err, ErrAuthExhausted)
	require.NoError(t, s.UseAccount("claude-code", second))
	got, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, second, got.ID)
}

func TestAccountFailed_ATaskIsChargedToTheAccountItStartedOnAndNotTheOneTheBotUsesNow(t *testing.T) {
	s, store, _, _, second := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	startTask(t, s, "mira", "m1")

	// The owner puts the second account first while the task runs: the Bot moves to it.
	require.NoError(t, s.SetAccountOrder("claude-code", []string{second, accounts.DefaultID}))
	got, err := s.EngineAccount("mira")
	require.NoError(t, err)
	require.Equal(t, second, got.ID)

	endTask(t, s, "mira", "m1", "You've hit your usage limit. Try again in 2 hours.")

	list, err := store.List("claude-code")
	require.NoError(t, err)
	byID := map[string]accounts.State{}
	for _, a := range list {
		byID[a.ID] = a.State
	}
	assert.Equal(t, accounts.StateResting, byID[accounts.DefaultID], "the account the task ran on rests")
	assert.Equal(t, accounts.StateReady, byID[second], "the account the Bot has moved to does not")
}

func TestAccountFailed_AFailureOfATaskThatNeverStartedHereChargesNothing(t *testing.T) {
	s, store, _, _, _ := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)

	endTask(t, s, "mira", "m1", "You've hit your usage limit. Try again in 2 hours.")

	list, err := store.List("claude-code")
	require.NoError(t, err)
	assert.Equal(t, accounts.StateReady, list[0].State, "no start was seen, so the daemon does not guess an account")
}

func TestAccountFailed_AFailureOfABotThatHasChosenNoAccountRestsNothing(t *testing.T) {
	s, store, _, _, _ := accountPlace(t)

	failTask(t, s, "mira", "m1", "You've hit your usage limit. Try again in 2 hours.")

	list, err := store.List("claude-code")
	require.NoError(t, err)
	assert.Equal(t, accounts.StateReady, list[0].State, "a limit is charged to the account the Bot ran on, and it ran on none")
}

func TestAvailable_AllAccountsRestingSaysWhenTheFirstResumesAndAcquireWaits(t *testing.T) {
	s, store, _, now, second := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	require.NoError(t, store.Rest("claude-code", second, now.Add(5*time.Hour)))

	failTask(t, s, "mira", "m1", "You've hit your usage limit. Try again in 2 hours.")

	reason, message := conditionOf(t, s, "mira")
	assert.Equal(t, reasonAuthExhausted, reason)
	assert.Equal(t, "auth exhausted, resumes 2026-12-12T14:00:00Z", message)
	got, err := s.EngineAccount("mira")
	assert.ErrorIs(t, err, ErrAuthExhausted)
	assert.Equal(t, "auth exhausted, resumes 2026-12-12T14:00:00Z", got.Message)

	*now = now.Add(2 * time.Hour)
	s.mu.Lock()
	s.refreshAccountBotsLocked()
	s.mu.Unlock()
	got, err = s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, got.ID, "the account is used again at its reset")
}

func TestAccountsAPI_ListsOrdersRenamesAndRemovesAndRefusesTheDefaultAndAnUnknownEngine(t *testing.T) {
	s, _, _, _, second := accountPlace(t)

	list, err := s.Accounts("claude-code")
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, accounts.DefaultID, list[0].ID)

	require.NoError(t, s.SetAccountOrder("claude-code", []string{second, accounts.DefaultID}))
	list, err = s.Accounts("claude-code")
	require.NoError(t, err)
	assert.Equal(t, second, list[0].ID)
	got, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, second, got.ID, "the new order is the one the Bot follows")

	require.NoError(t, s.SetAccountLabel("claude-code", second, "Work"))
	list, err = s.Accounts("claude-code")
	require.NoError(t, err)
	assert.Equal(t, "Work", list[0].Label)

	assert.ErrorIs(t, s.RemoveAccount("claude-code", accounts.DefaultID), ErrInvalidRequest)
	assert.ErrorIs(t, s.RemoveAccount("claude-code", "nope"), ErrNotFound)
	assert.ErrorIs(t, s.SetAccountOrder("claude-code", []string{second}), ErrInvalidRequest, "an order names every account")
	require.NoError(t, s.RemoveAccount("claude-code", second))
	_, err = s.Accounts("antigravity")
	assert.ErrorIs(t, err, ErrNotFound)
}

// askTask has the host ask whether the failed task runs again, as it does before it ends one: the
// record keeps the engine's words and stays waiting, and the host reports the failure.
func askTask(t *testing.T, s *service, name, id, said string) *bot.MessageRecords {
	t.Helper()
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), name))
	if _, err := records.Get(id); err != nil {
		require.NoError(t, records.Create(id, s.opts.Now()))
	}
	require.NoError(t, records.Ask(id, said))
	require.NoError(t, s.ReportTask("instance-1", name, "t-"+id, hosting.Task{
		Summary: "review", Outcome: v1alpha1.OutcomeFailed, Message: id,
	}))
	return records
}

func TestAccountFailed_AHostAskingAboutAUsageLimitIsToldToRunTheMessageAgainOnTheNextAccountOnce(t *testing.T) {
	s, _, _, _, second := accountPlace(t)
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	limit := "You've hit your usage limit. Try again in 2 hours."

	startTask(t, s, "mira", "m1")
	records := askTask(t, s, "mira", "m1", limit)
	record, err := records.Get("m1")
	require.NoError(t, err)
	assert.Equal(t, bot.RetryRun, record.Retry)
	assert.Equal(t, []string{accounts.DefaultID}, record.Tried)
	assert.Empty(t, record.Outcome, "the message still waits: its record shows one result")
	got, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, second, got.ID)

	// The run again fails at the second account too, with no account left: it is not run a third time.
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-m1b", hosting.Task{Summary: "review", Message: "m1"}))
	require.NoError(t, records.Ask("m1", limit))
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-m1b", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeFailed, Message: "m1"}))
	record, err = records.Get("m1")
	require.NoError(t, err)
	assert.Equal(t, bot.RetryNot, record.Retry)
	assert.Equal(t, []string{accounts.DefaultID, second}, record.Tried)
}

func TestAccountFailed_AHostAskingAboutAFailureThatIsNoAccountsIsToldNotToRun(t *testing.T) {
	s, _, recorder, _, _ := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)

	startTask(t, s, "mira", "m1")
	records := askTask(t, s, "mira", "m1", "the tests failed: 3 of 40")
	record, err := records.Get("m1")
	require.NoError(t, err)
	assert.Equal(t, bot.RetryNot, record.Retry)
	assert.Empty(t, recorder.seen())
}

// claudePlace is a place that keeps Claude accounts, the default and one more, with a Bot "kai" on claude-code and its running host.
func claudePlace(t *testing.T) (*service, *accounts.Store, *switchRecorder, string) {
	t.Helper()
	dir := t.TempDir()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	store := accounts.Open(func() time.Time { return now }).WithLogins(filepath.Join(dir, "accounts"), filepath.Join(dir, "logins"))
	second, err := store.Create("Second")
	require.NoError(t, err)

	recorder := &switchRecorder{}
	opts := Options{
		StateDir:        filepath.Join(dir, "state"),
		DeclarationsDir: filepath.Join(dir, "declarations"),
		BindingsDir:     filepath.Join(dir, "bindings"),
		Now:             func() time.Time { return now },
		Accounts:        store,
		LoginOwners:     []int{1000},
	}
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	require.NoError(t, os.MkdirAll(opts.BindingsDir, 0o700))
	svc, err := NewService(opts)
	require.NoError(t, err)
	s := svc.(*service)
	s.SetAccountSwitchers([]AccountSwitcher{recorder})
	_, _, err = s.PutObject(v1alpha1.KindBot, "kai", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"kai"},"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"}}}`), Precondition{})
	require.NoError(t, err)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")

	return s, store, recorder, second.ID
}

func TestAccountFailed_AnExhaustedClaudeFolderEndsTheRunAndTheRetryStartsOnTheNextEnabledFolder(t *testing.T) {
	s, store, recorder, second := claudePlace(t)
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	first, err := s.EngineAccount("kai")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, first.ID, "the PC's own folder is first")

	failTask(t, s, "kai", "m1", "Claude AI usage limit reached|1760000000")

	list, err := store.List("claude-code")
	require.NoError(t, err)
	require.NotEmpty(t, list)
	assert.Equal(t, accounts.StateResting, list[0].State, "the exhausted folder rests")
	assert.Equal(t, []string{"kai=" + second}, recorder.seen(), "the provider is asked to end the run and move the workspace to the next folder")
	got, err := s.EngineAccount("kai")
	require.NoError(t, err)
	assert.Equal(t, second, got.ID, "the next start runs on the next enabled folder")
}

func TestWorkspaceGoesOn_NoAccountChosenMeanwhileCutsItsTaskShort(t *testing.T) {
	const harness = "claude-code"
	for name, c := range map[string]struct {
		works, reported bool
		after           time.Duration
		moves           bool
	}{
		"before its host reports the task":     {works: true},
		"once its host reported it":            {works: true, reported: true},
		"where it runs none":                   {moves: true},
		"where its message came to no host":    {works: true, after: awaitedMost, moves: true},
		"where a task that waits was reported": {reported: true, moves: true},
	} {
		t.Run(name, func(t *testing.T) {
			s, store, recorder, now, second := accountPlace(t)
			s.guard = &LoginGuard{}
			require.NoError(t, store.Use(harness, second))
			account, err := s.engineAccount("mira")
			require.NoError(t, err)
			require.Equal(t, second, account.ID)
			// The workspace that runs is of the account of before.
			s.WorkspaceGoesOn("mira", accounts.DefaultID, c.works)
			if c.reported {
				startTask(t, s, "mira", "m1")
				assert.Equal(t, accounts.DefaultID, s.ranOn["mira"].account, "a limit it meets is that account's")
			}
			*now = now.Add(c.after)
			move := func() []string {
				s.mu.Lock()
				defer s.mu.Unlock()
				s.moveBotsLocked(harness)
				return recorder.seen()
			}
			if c.moves {
				assert.NotEmpty(t, move())
				return
			}
			assert.Empty(t, move())
			if !c.reported {
				startTask(t, s, "mira", "m1")
			}
			require.NoError(t, s.ReportTask("instance-1", "mira", "t-m1", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m1"}))
			assert.NotEmpty(t, move(), "it moves once the task has ended")
		})
	}
	t.Run("where its next workspace was refused as it runs", func(t *testing.T) {
		s, _, _, _, _ := accountPlace(t)
		s.guard = &LoginGuard{}
		s.WorkspaceGoesOn("mira", accounts.DefaultID, true)
		startTask(t, s, "mira", "m1")
		s.mu.Lock()
		s.heldLocked("mira", true)
		s.mu.Unlock()
		require.False(t, s.worksLocked("mira"))
		s.WorkspaceGoesOn("mira", accounts.DefaultID, true)
		assert.True(t, s.worksLocked("mira"))
	})
}
