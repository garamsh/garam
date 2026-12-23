package daemon

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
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

func TestSetAccountAuto_ALimitMovesABotAndItsEndBringsItBack_ACCT11(t *testing.T) {
	s, _, recorder, now, second := accountPlace(t)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	failTask(t, s, "mira", "m1", "You've hit your usage limit. Try again in 2 hours.")
	assert.Empty(t, recorder.seen())
	assert.False(t, s.AccountAuto())
	_, err = s.EngineAccount("mira")
	require.True(t, errors.Is(err, ErrAuthExhausted))

	require.NoError(t, s.SetAccountAuto(true))
	assert.Equal(t, []string{"mira=" + second}, recorder.seen(), "one that waits goes on at once")
	*now = now.Add(2*time.Hour + time.Minute)
	startTask(t, s, "mira", "m2")
	assert.Equal(t, second, usingOf(s, "mira"), "a task that began ends there")
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-m2", hosting.Task{Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m2"}))
	account, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, account.ID)
}
