package daemon

import (
	"sync"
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

// slowAnswer has the engine answer whose the login is only once let is called, and the guard's callers
// wait for it 10 milliseconds, as they wait 5 seconds of one that takes 7. asked is closed as it is asked.
func slowAnswer(e *loginEngine, g *LoginGuard) (asked <-chan struct{}, let func()) {
	begun, answers := make(chan struct{}), make(chan struct{})
	var once sync.Once
	g.mu.Lock()
	g.held = 10 * time.Millisecond
	g.mu.Unlock()
	e.set(func() {
		e.onWait = func() {
			once.Do(func() { close(begun) })
			<-answers
		}
	})
	e.put("ada@example.invalid") // the engine renewed the login, and is asked whose it is

	return begun, func() { close(answers) }
}

func TestAssignment_ACheckThatTookLongerThanTheBotWaitedWakesIt_ASSIGN4(t *testing.T) {
	e := &loginEngine{}
	e.put("ada@example.invalid")
	s, g := guardedPlace(t, e)
	g.work.Wait() // the look at the start reads what is changed here
	_, let := slowAnswer(e, g)
	account, err := s.EngineAccount("ada")
	require.ErrorIs(t, err, ErrAuthExhausted)
	require.Equal(t, beingAsked, account.Message)
	assert.Zero(t, wakeOf(t, s, "ada"))

	let()

	require.Eventually(t, func() bool { return wakeOf(t, s, "ada") == 1 }, 5*time.Second, time.Millisecond)
	_, err = s.EngineAccount("ada")
	require.NoError(t, err)
}

func TestAssignment_ACheckThatEndsAsTheBotIsRefusedWakesIt_ASSIGN4(t *testing.T) {
	e := &loginEngine{}
	e.put("ada@example.invalid")
	s, g := guardedPlace(t, e)
	g.work.Wait()            // the look at the start reads what is changed here
	g.back = func(string) {} // its word came before the Bot was noted, and found none that waits
	asked, let := slowAnswer(e, g)
	refused := make(chan error, 1)
	go func() {
		_, err := s.EngineAccount("ada")
		refused <- err
	}()
	<-asked
	// The Bot gives up its wait, and cannot be noted before the answer is there.
	s.mu.Lock()
	time.Sleep(100 * time.Millisecond)
	goods := g.goodsOf(hostworkspace.ClaudeHarness, accounts.DefaultID)
	let()
	require.Eventually(t, func() bool { return g.goodsOf(hostworkspace.ClaudeHarness, accounts.DefaultID) > goods }, 5*time.Second, time.Millisecond)
	s.mu.Unlock()

	require.ErrorIs(t, <-refused, ErrAuthExhausted)
	assert.Equal(t, int64(1), wakeOf(t, s, "ada"))
}

func TestAssignment_ABotRefusedForNoLoginIsNotNotedForOne_ASSIGN4(t *testing.T) {
	for name, refuse := range map[string]func(g *LoginGuard, e *loginEngine){
		"its records are being moved": func(g *LoginGuard, _ *loginEngine) {
			g.opts.Held = func(string, string) string { return "its earlier folder is being set aside" }
		},
		"the engine is not installed": func(_ *LoginGuard, e *loginEngine) { e.set(func() { e.unfit = ErrNoEngine }) },
		"the engine is too old":       func(_ *LoginGuard, e *loginEngine) { e.set(func() { e.unfit = ErrLoginUnsupported }) },
	} {
		t.Run(name, func(t *testing.T) {
			e := &loginEngine{}
			e.put("ada@example.invalid")
			s, g := guardedPlace(t, e)
			g.work.Wait() // the look at the start reads what is changed here
			refuse(g, e)
			_, err := s.EngineAccount("ada")
			require.ErrorIs(t, err, ErrAuthExhausted)

			s.afterAccountChange(hostworkspace.ClaudeHarness)
			assert.Zero(t, wakeOf(t, s, "ada"))
		})
	}
}

func TestUseAccount_WakesABotThatWaitedForTheLoginItLeaves_ASSIGN4(t *testing.T) {
	s, _, _, second := twoAccounts(t)
	require.NoError(t, s.opts.Accounts.Expire(hostworkspace.ClaudeHarness, accounts.DefaultID))
	_, err := s.EngineAccount("ada")
	require.ErrorIs(t, err, ErrAuthExhausted)

	require.NoError(t, s.UseAccount(hostworkspace.ClaudeHarness, second))

	assert.Equal(t, int64(1), wakeOf(t, s, "ada"))
	account, err := s.EngineAccount("ada")
	require.NoError(t, err)
	assert.Equal(t, second, account.ID)
}

func TestUseAccount_WakesABotWhoseOldAccountWasBeingAskedAbout_ASSIGN4(t *testing.T) {
	s, g, e, second := twoAccounts(t)
	g.work.Wait() // the look at the start reads what is changed here
	asked, let := slowAnswer(e, g)
	defer let()
	g.mu.Lock()
	g.held = 300 * time.Millisecond
	g.mu.Unlock()
	refused := make(chan error, 1)
	go func() {
		_, err := s.EngineAccount("ada")
		refused <- err
	}()
	<-asked

	require.NoError(t, s.UseAccount(hostworkspace.ClaudeHarness, second))
	assert.Zero(t, wakeOf(t, s, "ada"), "it is not refused yet")

	require.ErrorIs(t, <-refused, ErrAuthExhausted)
	assert.Equal(t, int64(1), wakeOf(t, s, "ada"))
}
