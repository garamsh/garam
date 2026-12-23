package daemon

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func wakeOf(t *testing.T, s *service, name string) int64 {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.wakes[name]
}

func TestAssignment_ASignInWakesTheBotsThatWaitForIt_ASSIGN4(t *testing.T) {
	s, _ := guardedPlace(t, &loginEngine{})
	putClaudeBot(t, s, "zoe", "")
	putClaudeBot(t, s, "elsewhere", "")
	for _, name := range []string{"ada", "zoe", "elsewhere"} {
		_, err := s.EngineAccount(name)
		require.ErrorIs(t, err, ErrAuthExhausted)
	}
	// Its workspace is refused for another reason the next time.
	s.WorkspaceAsked("elsewhere")
	assert.Zero(t, wakeOf(t, s, "ada"))
	held, changed := s.Assignment()

	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, "", "good").State)

	select {
	case <-changed:
	default:
		assert.Fail(t, "a held read of the assignment is not ended")
	}
	now, _ := s.Assignment()
	assert.NotEqual(t, held.Cursor, now.Cursor)
	wakes := make([]int64, 0, len(now.Bots))
	for _, b := range now.Bots {
		wakes = append(wakes, b.Wake)
	}
	assert.Equal(t, []int64{1, 0, 1}, wakes, "ada, elsewhere and zoe")

	require.NoError(t, s.SetAccountLabel(hostworkspace.ClaudeHarness, accounts.DefaultID, "mine"))
	assert.Equal(t, int64(1), wakeOf(t, s, "ada"), "it waits no more")
}

func TestAssignment_ALoginConfirmedAgainWakesTheBotThatWaitedForIt_ASSIGN4(t *testing.T) {
	e := &loginEngine{}
	e.put("ada@example.invalid")
	s, g := guardedPlace(t, e)
	e.set(func() { e.err = assert.AnError })
	e.put("ada@example.invalid") // the engine renewed the login, and is asked whose it is
	looksEach(g, time.Millisecond)
	g.mu.Lock()
	g.retry = time.Millisecond
	g.mu.Unlock()
	_, err := s.EngineAccount("ada")
	require.ErrorIs(t, err, ErrAuthExhausted)

	e.set(func() { e.err = nil })

	require.Eventually(t, func() bool { return wakeOf(t, s, "ada") == 1 }, 5*time.Second, time.Millisecond)
}

func TestAssignment_AnAccountThatRestsWakesNoBot_ASSIGN4(t *testing.T) {
	e := &loginEngine{}
	e.put("ada@example.invalid")
	s, _ := guardedPlace(t, e)
	require.NoError(t, s.opts.Accounts.Rest(hostworkspace.ClaudeHarness, accounts.DefaultID, time.Time{}))
	_, err := s.EngineAccount("ada")
	require.ErrorIs(t, err, ErrAuthExhausted)

	s.afterAccountChange(hostworkspace.ClaudeHarness)

	assert.Zero(t, wakeOf(t, s, "ada"))
}

func TestAssignment_ASignInWakesABotWhoseOtherAccountRests_ASSIGN4(t *testing.T) {
	s, _, _, second := twoAccounts(t)
	require.NoError(t, s.opts.Accounts.Rest(hostworkspace.ClaudeHarness, second, time.Time{}))
	require.NoError(t, s.opts.Accounts.Expire(hostworkspace.ClaudeHarness, accounts.DefaultID))
	_, err := s.EngineAccount("ada")
	require.ErrorIs(t, err, ErrAuthExhausted)

	require.Equal(t, v1alpha1.SessionSucceeded, answerCode(t, s, accounts.DefaultID, "good").State)

	assert.Equal(t, int64(1), wakeOf(t, s, "ada"))
}
