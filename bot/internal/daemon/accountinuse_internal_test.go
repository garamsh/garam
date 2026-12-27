package daemon

import (
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func usingOf(s *service, name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.using[name]
}

func TestUseAccount_ABotEndsItsTaskFirstAndMovesBeforeTheNext_ACCT10(t *testing.T) {
	s, _, recorder, _, second := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	startTask(t, s, "mira", "m1")

	require.NoError(t, s.UseAccount("claude-code", second))
	assert.Empty(t, recorder.seen(), "her task runs on")
	assert.Equal(t, accounts.DefaultID, usingOf(s, "mira"))

	require.NoError(t, s.ReportTask("instance-1", "mira", "t-m1", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m1"}))
	assert.Equal(t, []string{"mira=" + second}, recorder.seen())
	assert.Equal(t, second, usingOf(s, "mira"))
}

func TestUseAccount_ABotWhoseListLeavesTheAccountOutStays_ACCT10(t *testing.T) {
	s, _, recorder, _, second := accountPlace(t)
	_, _, err := s.PutObject(v1alpha1.KindBot, "mira", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira"},`+
		`"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code","accounts":["default"]}}}`), Precondition{})
	require.NoError(t, err)
	_, err = s.EngineAccount("mira")
	require.NoError(t, err)

	require.NoError(t, s.UseAccount("claude-code", second))
	assert.Empty(t, recorder.seen())
	account, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, account.ID)
	list, err := s.Accounts("claude-code")
	require.NoError(t, err)
	assert.False(t, list[0].InUse)
	assert.True(t, list[1].InUse)
	assert.Equal(t, []string{"mira"}, list[0].Bots)
	assert.Empty(t, list[1].Bots)
}

func TestUseAccount_ABotThatWaitsForASignInGoesOnWhereThePersonSays_ACCT10(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	for name, change := range map[string]func(t *testing.T, s *service, g *LoginGuard, e *loginEngine){
		"refused": func(t *testing.T, s *service, g *LoginGuard, _ *loginEngine) {
			refusedByGuard(t, s, g, accounts.DefaultID)
		},
		"in doubt": func(_ *testing.T, _ *service, g *LoginGuard, e *loginEngine) {
			inDoubt(g, e, accounts.DefaultID, "ada")
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, g, e, second := twoAccounts(t)
			change(t, s, g, e)
			_, err := s.EngineAccount("ada")
			require.ErrorIs(t, err, ErrAuthExhausted, "no Bot leaves a login by itself")

			e.set(func() { e.err = nil })
			require.Eventually(t, func() bool { return s.UseAccount(harness, second) == nil }, 5*time.Second, time.Millisecond)
			require.Eventually(t, func() bool {
				account, err := s.EngineAccount("ada")
				return err == nil && account.ID == second
			}, 5*time.Second, time.Millisecond)
			assert.Empty(t, accountNow(t, s, accounts.DefaultID).WaitingBots)
		})
	}
}

// The person has the Bots leave an account whose login is refused only as ada ends her task on it: nothing
// was wrong with it when they chose, and the account they chose has no button to choose it again.
func TestUseAccount_ABotWhoseLoginIsRefusedAsItLeavesGoesWhereThePersonSaid_ACCT10(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	s, g, _, second := twoAccounts(t)
	startTask(t, s, "ada", "m1")
	require.Empty(t, s.LoginWaits(t.Context(), "ada"))
	require.NoError(t, s.UseAccount(harness, second))
	require.Equal(t, accounts.DefaultID, usingOf(s, "ada"))

	refusedByGuard(t, s, g, accounts.DefaultID)
	require.NoError(t, s.ReportTask("instance-1", "ada", "t-m1", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m1"}))
	account, err := s.EngineAccount("ada")
	require.NoError(t, err)
	assert.Equal(t, second, account.ID)
	assert.Empty(t, accountNow(t, s, accounts.DefaultID).WaitingBots)
	assert.Equal(t, []string{"ada"}, accountNow(t, s, second).Bots)
}

// A limit brought ada back to the account she had left, and it is there that its login is refused.
func TestSetAccountAuto_ABotBackOnAnAccountItLeftWaitsForItsSignIn_ACCT11(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	s, g, _, second := twoAccounts(t)
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	require.NoError(t, s.UseAccount(harness, second))
	require.NoError(t, s.opts.Accounts.Rest(harness, second, time.Now().Add(time.Hour)))
	account, err := s.EngineAccount("ada")
	require.NoError(t, err)
	require.Equal(t, accounts.DefaultID, account.ID)
	startTask(t, s, "ada", "m1")
	require.Empty(t, s.LoginWaits(t.Context(), "ada"))

	refusedByGuard(t, s, g, accounts.DefaultID)
	require.NoError(t, s.opts.Accounts.Rest(harness, second, time.Now().Add(20*time.Millisecond)))
	require.Eventually(t, func() bool { return accountNow(t, s, second).State == string(accounts.StateReady) }, 5*time.Second, time.Millisecond)
	require.NoError(t, s.ReportTask("instance-1", "ada", "t-m1", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m1"}))
	_, err = s.EngineAccount("ada")
	require.ErrorIs(t, err, ErrAuthExhausted, "she may have been what changed it")
	assert.Equal(t, []string{"ada"}, accountNow(t, s, accounts.DefaultID).WaitingBots)
}

func TestSetAccountAuto_ALimitPassesOverAnAccountThatLostItsLogin_ACCT11(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	s, _, e, second := twoAccounts(t)
	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	third := e.signIns[2].account
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	g := s.guard
	g.mu.Lock()
	l := *g.loginLocked(harness + "/" + second)
	l.Refused = LoginGone
	g.kept.Logins[harness+"/"+second] = &l
	g.mu.Unlock()
	require.NoError(t, s.opts.Accounts.Expire(harness, second))

	require.NoError(t, s.opts.Accounts.Rest(harness, accounts.DefaultID, time.Now().Add(time.Hour)))
	account, err := s.EngineAccount("ada")
	require.NoError(t, err)
	assert.Equal(t, third, account.ID)
	assert.Empty(t, accountNow(t, s, second).WaitingBots, "she never ran there")
}

func TestSetAccountAuto_ALimitMovesABotAndItsEndBringsItBack_ACCT11(t *testing.T) {
	s, _, recorder, now, second := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Claude: new(false)}))
	failTask(t, s, "mira", "m1", "You've hit your usage limit. Try again in 2 hours.")
	assert.Empty(t, recorder.seen())
	_, err = s.EngineAccount("mira")
	require.True(t, errors.Is(err, ErrAuthExhausted))

	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	assert.Equal(t, []string{"mira=" + second}, recorder.seen(), "one that waits goes on at once")
	*now = now.Add(2*time.Hour + time.Minute)
	startTask(t, s, "mira", "m2")
	assert.Equal(t, second, usingOf(s, "mira"), "a task that began ends there")
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-m2", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m2"}))
	account, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, account.ID)
}

func TestMessage_NamesTheAccountTheBotWentOnToByItselfOnce_MSG13(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	s, _, _, second := twoAccounts(t)
	var clock atomic.Int64
	clock.Store(time.Now().UnixNano())
	now := func() time.Time { return time.Unix(0, clock.Load()) }
	s.opts.Now = now
	s.opts.Accounts = accounts.Open(now).WithLogins(AccountsDir(s.opts.StateDir), filepath.Join(s.opts.StateDir, "logins"))
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	require.NoError(t, s.SetAccountLabel(harness, second, "team"))
	list, err := s.Accounts(harness)
	require.NoError(t, err)
	home := list[0].Label
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), "ada"))
	// run has the message run as the task, which is another where the message runs again.
	run := func(id, task string) {
		t.Helper()
		_, err := s.EngineAccount("ada")
		require.NoError(t, err)
		require.NoError(t, s.ReportTask("instance-1", "ada", task, hosting.Task{Summary: "review", Message: id}))
		require.Eventually(t, func() bool { return s.LoginWaits(t.Context(), "ada") == "" }, 5*time.Second, time.Millisecond)
	}
	movedTo := func(id string) string {
		t.Helper()
		m, err := s.Message("ada", id)
		require.NoError(t, err)
		return m.MovedTo
	}
	gives := func(id string) string {
		t.Helper()
		require.NoError(t, records.Create(id, now()))
		run(id, "t-"+id)
		require.NoError(t, records.Finish(id, agent.OutcomeCompleted, "", now()))
		require.NoError(t, s.ReportTask("instance-1", "ada", "t-"+id, hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: id}))
		return movedTo(id)
	}

	assert.Empty(t, gives("m1"))
	require.NoError(t, records.Create("m2", now()))
	run("m2", "t-m2")
	askTask(t, s, "ada", "m2", "You've hit your usage limit. Try again in 2 hours.")
	require.Eventually(t, func() bool {
		record, err := records.Get("m2")
		require.NoError(t, err)
		return record.Retry == bot.RetryRun
	}, 5*time.Second, time.Millisecond)
	assert.Empty(t, movedTo("m2"), "it has not run there yet")
	run("m2", "again")
	assert.Equal(t, "team", movedTo("m2"), "the message that met the limit ran again there")
	require.NoError(t, s.ReportTask("instance-1", "ada", "again", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m2"}))
	assert.Empty(t, gives("m3"), "it is said once")

	clock.Add(int64(2*time.Hour + time.Minute))
	assert.Equal(t, home, gives("m4"), "and once on the way back")
	assert.Empty(t, gives("m5"))

	require.NoError(t, s.opts.Accounts.Rest(harness, accounts.DefaultID, now().Add(time.Hour)))
	assert.Equal(t, "team", gives("m5b"))
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(false)}))
	clock.Add(int64(2 * time.Hour))
	assert.Empty(t, gives("m5c"), "the person who turned it off brought the Bot back")

	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	require.NoError(t, s.opts.Accounts.Rest(harness, accounts.DefaultID, now().Add(time.Hour)))
	assert.Equal(t, "team", gives("m5d"))
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(false)}))
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	clock.Add(int64(2 * time.Hour))
	assert.Empty(t, gives("m5e"), "though they turned it on again before the next message")

	require.NoError(t, s.UseAccount(harness, second))
	assert.Empty(t, gives("m6"), "a move the person made is not said")
	assert.Equal(t, "team", movedTo("m2"))
}

// No switch moved ada, whose own list leaves the account in use out: a refused login has her wait, as it does
// a Bot of a place where nobody switched.
func TestSetAccountAuto_ABotWithAListOfItsOwnWaitsWhereItsLoginIsRefused_ACCT11(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	s, g, e, second := twoAccounts(t)
	for range 2 {
		require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, v1alpha1.NewAccount, "good").State)
	}
	third, inUse := e.signIns[2].account, e.signIns[3].account
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	require.NoError(t, s.UseAccount(harness, inUse))
	putClaudeBot(t, s, "ada", `,"accounts":["default","`+second+`","`+third+`"]`)
	require.NoError(t, s.opts.Accounts.Rest(harness, accounts.DefaultID, time.Now().Add(time.Hour)))
	account, err := s.EngineAccount("ada")
	require.NoError(t, err)
	require.Equal(t, second, account.ID)

	refusedByGuard(t, s, g, second)

	_, err = s.EngineAccount("ada")
	require.ErrorIs(t, err, ErrAuthExhausted, "a refused login moves no Bot")
	assert.Equal(t, []string{"ada"}, accountNow(t, s, second).WaitingBots)
	assert.Empty(t, accountNow(t, s, third).Bots)
}

// A way back to the Bot's own account is said when a task was done there, so that trying a limit of no named
// end again says nothing each time it is met still.
func TestMessage_SaysNothingWhereTheWayBackMeetsTheLimitStill_MSG13(t *testing.T) {
	s, _, _, second := twoAccounts(t)
	var clock atomic.Int64
	clock.Store(time.Now().UnixNano())
	now := func() time.Time { return time.Unix(0, clock.Load()) }
	s.opts.Now = now
	s.opts.Accounts = accounts.Open(now).WithLogins(AccountsDir(s.opts.StateDir), filepath.Join(s.opts.StateDir, "logins"))
	require.NoError(t, s.SetAccountAuto(v1alpha1.AccountSwitchingWrite{Auto: new(true)}))
	require.NoError(t, s.SetAccountLabel(hostworkspace.ClaudeHarness, second, "team"))
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), "ada"))
	run := func(id, task string) {
		t.Helper()
		_, err := s.EngineAccount("ada")
		require.NoError(t, err)
		require.NoError(t, s.ReportTask("instance-1", "ada", task, hosting.Task{Summary: "review", Message: id}))
		require.Eventually(t, func() bool { return s.LoginWaits(t.Context(), "ada") == "" }, 5*time.Second, time.Millisecond)
	}
	done := func(id, task string) {
		t.Helper()
		require.NoError(t, records.Finish(id, agent.OutcomeCompleted, "", now()))
		require.NoError(t, s.ReportTask("instance-1", "ada", task, hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: id}))
	}
	movedTo := func(id string) string {
		t.Helper()
		m, err := s.Message("ada", id)
		require.NoError(t, err)
		return m.MovedTo
	}
	// limited has the task in hand meet a limit of no named end, and runs the message again.
	limited := func(id string) {
		t.Helper()
		askTask(t, s, "ada", id, "You've hit your usage limit.")
		require.Eventually(t, func() bool {
			record, err := records.Get(id)
			require.NoError(t, err)
			return record.Retry == bot.RetryRun
		}, 5*time.Second, time.Millisecond)
		run(id, "again-"+id)
	}
	restOf := func() time.Duration {
		t.Helper()
		a := accountNow(t, s, accounts.DefaultID)
		require.True(t, a.RestGuessed)
		return a.RestUntil.Sub(now())
	}

	require.NoError(t, records.Create("m1", now()))
	run("m1", "t-m1")
	limited("m1")
	assert.Equal(t, "team", movedTo("m1"))
	done("m1", "again-m1")
	assert.Equal(t, time.Hour, restOf())

	for i, id := range []string{"m2", "m3"} {
		clock.Add(int64(restOf() + time.Minute))
		require.NoError(t, records.Create(id, now()))
		run(id, "t-"+id)
		assert.Empty(t, movedTo(id), "it is not back before it answered")
		limited(id)
		done(id, "again-"+id)
		assert.Empty(t, movedTo(id))
		assert.Equal(t, time.Duration(2<<i)*time.Hour, restOf(), "twice as long each time")
	}

	clock.Add(int64(restOf() + time.Minute))
	require.NoError(t, records.Create("m4", now()))
	run("m4", "t-m4")
	done("m4", "t-m4")
	assert.NotEmpty(t, movedTo("m4"), "it answered on its own account again")
	require.NoError(t, records.Create("m5", now()))
	run("m5", "t-m5")
	limited("m5")
	assert.Equal(t, time.Hour, restOf(), "from the start again after it answered")
}

// The daemon that ends a task need not be the one that saw it begin: the account is kept with the message.
func TestReportTask_ATaskDoneAfterARestartEndsTheDoublingOfItsAccountsRest(t *testing.T) {
	s, _, _, now, _ := accountPlace(t)
	// met has the account meet a limit of no named end, and answers how long it rests.
	met := func(s *service) time.Duration {
		require.NoError(t, s.opts.Accounts.Rest("claude-code", accounts.DefaultID, time.Time{}))
		list, err := s.Accounts("claude-code")
		require.NoError(t, err)
		return list[0].RestUntil.Sub(*now)
	}
	// restarted is the daemon started anew on what the one before it kept.
	restarted := func() *service {
		opts := s.opts
		opts.Accounts = accounts.Open(opts.Now).WithLogins(filepath.Join(filepath.Dir(s.opts.StateDir), "accounts"), filepath.Join(filepath.Dir(s.opts.StateDir), "logins"))
		svc, err := NewService(opts)
		require.NoError(t, err)
		svc.SetHost(v1alpha1.HostRunning, "instance-1", "")
		return svc.(*service)
	}
	require.Equal(t, time.Hour, met(s))
	*now = now.Add(time.Hour + time.Minute)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	startTask(t, s, "mira", "m1")

	after := restarted()
	require.Equal(t, 2*time.Hour, met(after), "the doubling is kept over the restart")
	require.NoError(t, after.ReportTask("instance-1", "mira", "t-m1", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m1"}))
	*now = now.Add(2*time.Hour + time.Minute)

	assert.Equal(t, time.Hour, met(after), "the task was done on it")
}

func TestMessage_SaysWhyItFailedWhereTheEngineSaysTheBalanceIsSpent_MSG12(t *testing.T) {
	s, _, _, _, _ := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	failTask(t, s, "mira", "m1", "Credit balance is too low")
	failTask(t, s, "mira", "m2", "the build failed")

	spent, err := s.Message("mira", "m1")
	require.NoError(t, err)
	other, err := s.Message("mira", "m2")
	require.NoError(t, err)

	assert.Equal(t, v1alpha1.ReasonBalanceEmpty, spent.Reason)
	assert.Empty(t, other.Reason)
}

func TestMessage_SaysWhyItFailedWhereTheProviderRefusesTheCredential_MSG12(t *testing.T) {
	s, _, _, _, _ := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), "mira"))
	startTask(t, s, "mira", "m1")
	require.NoError(t, records.Create("m1", s.opts.Now()))
	require.NoError(t, records.RefusedCredential("m1"))
	require.NoError(t, records.Finish("m1", "failed", "Not logged in", s.opts.Now()))

	m, err := s.Message("mira", "m1")
	require.NoError(t, err)

	assert.Equal(t, v1alpha1.ReasonCredentialRefused, m.Reason)
}

// A limit of one model doubles that model's rest, which a task done on it ends though the Bot names another by
// then.
func TestReportTask_ADoneTaskEndsTheDoublingOfTheModelItStartedOn(t *testing.T) {
	s, _, _, now, _ := accountPlace(t)
	putModel := func(model string) {
		_, _, err := s.PutObject(v1alpha1.KindBot, "mira", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira"},`+
			`"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code","model":"`+model+`"}}}`), Precondition{})
		require.NoError(t, err)
	}
	// met has the account meet a limit of Opus of no named end, and answers how long opus rests.
	met := func() time.Duration {
		require.NoError(t, s.opts.Accounts.RestModel("claude-code", accounts.DefaultID, "opus", "claude-opus", time.Time{}))
		list, err := s.opts.Accounts.List("claude-code")
		require.NoError(t, err)
		return list[0].For("claude-opus").RestUntil.Sub(*now)
	}
	require.Equal(t, time.Hour, met())
	*now = now.Add(time.Hour + time.Minute)
	putModel("claude-opus")
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	startTask(t, s, "mira", "m1")

	putModel("claude-sonnet")
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-m1", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m1"}))

	assert.Equal(t, time.Hour, met())
}
