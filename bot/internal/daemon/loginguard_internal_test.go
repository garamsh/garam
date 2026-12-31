package daemon

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// loginEngine is a LoginEngine whose one login a test puts there.
type loginEngine struct {
	mu sync.Mutex
	// owner is whose the login is, empty for a file the engine takes no login from; file.Present is
	// false where there is none.
	owner    string
	email    string               // what the owner is known by
	plans    map[string]LoginPlan // by account
	usage    []accounts.Usage
	file     hostworkspace.LoginFile
	err      error    // why the engine does not answer
	consoles []string // the accounts whose login file is a Console account's
	stopErr  error
	// unnamed has the provider name no owner, as this error, of the login file whose digest is written.
	unnamed error
	written string
	running []string
	asked   int
	// signedOut are the logins the engine was asked to log out of, and signOutErr what it answers.
	signedOut  []string
	signOutErr error
	askedOf    map[string]int // asked, by account
	usages     int            // how often it was asked for its usage too
	renewed    int            // how often it was asked to renew first
	refusals   int            // how many answers more are that it takes no login
	stopped    int
	onAsk      func() // run while the engine is asked
	onWait     func() // run where a question waits for the account, with no lock held
	signIns    []*fakeSignIn
	noSignIn   error
	placing    chan struct{} // fakeSignIn's
	left       []string      // the accounts of the sign-ins that were killed
	unfit      error         // why it takes no login folder
	onTakes    func()        // run once it is read whether it takes one, with no lock held

	program int           // the one installed now, which an update adds to
	loose   map[int]error // by program, why it keeps no Bot confined
	saw     int           // the program that was looked at last, -1 for none
	looks   int           // how often one was looked at
	onLook  func()        // run while one is looked at, with no lock held
}

func (e *loginEngine) Confines(ctx context.Context, _ string) error {
	e.mu.Lock()
	program, then := e.program, e.onLook
	seen := e.saw == program && (e.loose[program] == nil || errors.Is(e.loose[program], ErrNotConfined))
	e.mu.Unlock()
	if !seen && then != nil {
		then()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !seen {
		e.looks++
	}
	e.saw = program
	return e.loose[program]
}

func (e *loginEngine) Confined(string) (err error, looked bool) { //nolint:revive // as LoginEngine has it
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.saw != e.program {
		return nil, false
	}
	return e.loose[e.program], true
}

func (e *loginEngine) SignOut(_ context.Context, harness, account string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.signedOut = append(e.signedOut, harness+"/"+account)
	return e.signOutErr
}

func (e *loginEngine) Takes(context.Context, string) error {
	e.mu.Lock()
	unfit, then := e.unfit, e.onTakes
	e.mu.Unlock()
	if then != nil {
		then()
	}
	return unfit
}

func (e *loginEngine) set(change func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	change()
}

// put writes a login of owner.
func (e *loginEngine) put(owner string) {
	e.set(func() { e.owner, e.file.Present, e.file.Inode = owner, true, e.file.Inode+1 })
}

func (e *loginEngine) Owner(ctx context.Context, _, account string, ask OwnerQuestion) (LoginOwner, error) {
	e.mu.Lock()
	waits := e.onWait
	e.mu.Unlock()
	if waits != nil {
		waits()
	}
	if err := ctx.Err(); err != nil {
		return LoginOwner{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked++
	if e.askedOf == nil {
		e.askedOf = map[string]int{}
	}
	e.askedOf[account]++
	if ask.Usage {
		e.usages++
	}
	if ask.Renew {
		e.renewed++
	}
	if e.refusals > 0 {
		e.refusals--
		return LoginOwner{}, ErrSignedOut
	}
	if e.err != nil {
		return LoginOwner{}, e.err
	}
	owner := e.owner
	if e.onAsk != nil {
		e.onAsk()
	}
	if e.unnamed != nil {
		return LoginOwner{Written: e.written}, e.unnamed
	}
	if owner == "" {
		return LoginOwner{}, ErrSignedOut
	}
	said := LoginOwner{ID: owner, Written: e.written, Email: e.email, Plan: e.plans[account]}
	if ask.Usage {
		said.Usage = slices.Clone(e.usage)
	}
	return said, nil
}

func (e *loginEngine) File(context.Context, string, string) (hostworkspace.LoginFile, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.file.Present {
		return hostworkspace.LoginFile{}, hostworkspace.ErrNoLogin
	}
	return e.file, nil
}

func (e *loginEngine) Console(_, account string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Contains(e.consoles, account)
}

func (e *loginEngine) Running(context.Context, string, string) ([]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.running), nil
}

func (e *loginEngine) Stop(context.Context, string, string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopped++
	return e.stopErr
}

func (e *loginEngine) DropSignIns(_ context.Context, harness string, held func(string) bool) error {
	if harness != hostworkspace.ClaudeHarness {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.left = slices.DeleteFunc(e.left, func(account string) bool { return !held(account) })
	return nil
}

func (e *loginEngine) SignIn(_ context.Context, _, account, method string, hooks LoginSignInHooks) (LoginSignIn, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.noSignIn != nil {
		return nil, errors.Join(e.noSignIn, hooks.Ended(false))
	}
	run := &fakeSignIn{engine: e, account: account, method: method, hooks: hooks, placing: e.placing}
	e.signIns = append(e.signIns, run)
	return run, nil
}

// fakeSignIn takes the code "good", with which the new login is the owner's.
type fakeSignIn struct {
	engine  *loginEngine
	account string
	method  string
	hooks   LoginSignInHooks
	once    sync.Once
	placing chan struct{} // where set, the login gets its place once it is closed
	err     error
}

func (r *fakeSignIn) URL() string { return "https://claude.example/authorize" }
func (r *fakeSignIn) End()        { _ = r.finish(errors.New("it was ended")) }

func (r *fakeSignIn) Code(code string) error {
	if code != "good" {
		return r.finish(ErrCodeRefused)
	}
	return r.finish(nil)
}

// finish ends the run once, whoever ends it first, and answers its result to all.
func (r *fakeSignIn) finish(err error) error {
	r.once.Do(func() {
		if err == nil {
			err = r.hooks.Place(func() error {
				r.engine.put("owner")
				return nil
			})
			if r.placing != nil {
				<-r.placing
			}
		}
		r.err = errors.Join(err, r.hooks.Ended(err == nil))
	})
	return r.err
}

func openGuard(t *testing.T, state string, e *loginEngine) *LoginGuard {
	t.Helper()
	g, err := NewLoginGuard(LoginGuardOptions{
		StateDir: state, Engine: e, Held: func(string, string) string { return "" }, Logger: slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = g.Close() })
	g.again = 0
	return g
}

func held() bool { return true }

func checked(t *testing.T, g *LoginGuard, bot string) string {
	t.Helper()
	return g.Check(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, bot)
}

func TestLoginGuard_AsksTheEngineOnlyOnceTheLoginFileChanged(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	for range 3 {
		require.Empty(t, checked(t, g, "ada"))
	}
	assert.Equal(t, 1, e.asked)
	e.put("owner")
	require.Empty(t, checked(t, g, "ada"))
	assert.Equal(t, 2, e.asked)
	require.Len(t, g.Changes(), 1)
	assert.Equal(t, LoginRenewed, g.Changes()[0].Kind)
}

func TestLoginGuard_ALoginThatIsGoneOrAnothersStopsEveryBotUntilASignIn(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(e *loginEngine)
		kind   LoginChangeKind
	}{
		"another account's":        {func(e *loginEngine) { e.put("another") }, LoginReplaced},
		"removed":                  {func(e *loginEngine) { e.set(func() { e.file.Present = false }) }, LoginGone},
		"one the engine takes not": {func(e *loginEngine) { e.put("") }, LoginGone},
	} {
		t.Run(name, func(t *testing.T) {
			state := t.TempDir()
			e := &loginEngine{}
			e.put("owner")
			g := openGuard(t, state, e)
			require.Empty(t, checked(t, g, "ada"))
			require.Empty(t, checked(t, g, "kai"))
			e.set(func() { e.running = []string{"lee"} })
			tt.change(e)
			assert.Equal(t, needsSignIn, checked(t, g, "ada"))
			assert.Equal(t, 1, e.stopped)
			changes := g.Changes()
			require.Len(t, changes, 1)
			assert.Equal(t, tt.kind, changes[0].Kind)
			assert.Equal(t, []string{"ada", "kai", "lee"}, changes[0].Bots, "every Bot that could have done it is named")
			assert.False(t, changes[0].Since.IsZero())

			// Neither the owner's login put back nor a daemon started anew lets a Bot run.
			e.put("owner")
			assert.Equal(t, needsSignIn, checked(t, g, "ada"))
			require.NoError(t, g.Close())
			g = openGuard(t, state, e)
			assert.Equal(t, needsSignIn, checked(t, g, "ada"))

			run, err := g.signIn(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, "", held, func(bool) error { return nil })
			require.NoError(t, err)
			require.NoError(t, run.Code("good"))
			assert.Empty(t, checked(t, g, "ada"))
			assert.Equal(t, LoginSignedIn, g.Changes()[1].Kind)
		})
	}
}

func TestLoginGuard_ASignInMayBeToAnotherAccountThanBefore(t *testing.T) {
	e := &loginEngine{}
	e.put("one before")
	g := openGuard(t, t.TempDir(), e)
	require.Empty(t, checked(t, g, "ada"))
	run, err := g.signIn(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, "", held, func(bool) error { return nil })
	require.NoError(t, err)
	_, err = g.signIn(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, "", held, func(bool) error { return nil })
	require.Error(t, err, "one at a time")
	require.NoError(t, run.Code("good"))
	assert.Empty(t, checked(t, g, "ada"))
	e.put("one before")
	assert.Equal(t, needsSignIn, checked(t, g, "ada"), "the account before is another's now")
}

func TestLoginGuard_ABotWaitsWhereTheEngineDoesNotAnswerAndNothingIsStopped(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	now := time.Now()
	var mu sync.Mutex
	g := openGuard(t, t.TempDir(), e)
	g.opts.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	require.Empty(t, checked(t, g, "ada"))
	e.put("owner")
	e.set(func() { e.err = errors.New("the provider is not reached") })
	for range 2 {
		assert.Equal(t, "the engine did not answer whose login it is", checked(t, g, "ada"))
	}
	assert.Equal(t, 2, e.asked, "it is not asked again at once")
	assert.Zero(t, e.stopped)
	assert.Empty(t, g.Changes())
	e.set(func() { e.err = nil })
	mu.Lock()
	now = now.Add(guardRetry)
	mu.Unlock()
	assert.Empty(t, checked(t, g, "ada"))
}

// A Bot could put a login there after the engine answered of the one before.
func TestLoginGuard_ALoginThatChangesWhileTheEngineAnswersIsAskedOfAgain(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	require.Empty(t, checked(t, g, "ada"))
	e.put("owner")
	e.set(func() {
		e.onAsk = func() { e.owner, e.file.Inode, e.onAsk = "another", e.file.Inode+1, nil }
	})
	assert.Equal(t, needsSignIn, checked(t, g, "ada"))
	assert.Equal(t, LoginReplaced, g.Changes()[0].Kind)
}

// clocked gives the guard a clock that the function it answers moves on.
func clocked(g *LoginGuard) func(time.Duration) {
	var mu sync.Mutex
	now := time.Now()
	g.opts.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	return func(d time.Duration) { mu.Lock(); defer mu.Unlock(); now = now.Add(d) }
}

func TestLoginGuard_ALoginRefusedWhileAnotherRunRenewsItIsAskedOfAgain(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	require.Empty(t, checked(t, g, "ada"))
	e.put("owner")
	e.set(func() { e.refusals, e.renewed = 1, 0 })
	assert.Empty(t, checked(t, g, "ada"))
	assert.Zero(t, e.stopped)
	assert.Equal(t, 2, e.renewed, "the same question, or a login that cannot be renewed would be taken")
	e.put("owner")
	e.set(func() { e.refusals = 2 })
	assert.Equal(t, needsSignIn, checked(t, g, "ada"))
	assert.Equal(t, 1, e.stopped)
}

// A Bot that keeps the login file mapped can change it with nothing of its state changed.
func TestLoginGuard_AFileThatLooksAsItWasIsAskedOfAgainAfterAWhile(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	on := clocked(g)
	require.Empty(t, checked(t, g, "ada"))
	on(guardTrusts)
	require.Empty(t, checked(t, g, "ada"))
	assert.Equal(t, 2, e.asked)
	assert.Equal(t, 1, e.renewed, "an engine that is asked often renews nothing for it")
	assert.Empty(t, g.Changes())
	e.set(func() { e.owner = "another" })
	on(guardTrusts - time.Second)
	require.Empty(t, checked(t, g, "kai"))
	on(time.Second)
	assert.Equal(t, needsSignIn, checked(t, g, "ada"))
	require.Len(t, g.Changes(), 1)
	assert.Equal(t, LoginReplaced, g.Changes()[0].Kind)
	assert.Contains(t, g.Changes()[0].Bots, "kai")
}

func TestLoginGuard_AnEngineThatGivesNoAnswerForLongPutsTheLoginInDoubtUntilItDoes(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	on := clocked(g)
	require.Empty(t, checked(t, g, "ada"))
	news := make(chan string, 4)
	g.told = func(harness string) { news <- harness }
	g.expire = func(string, string) { t.Error("nobody refused the login") }
	doubted := func() bool { return g.Doubted(hostworkspace.ClaudeHarness, accounts.DefaultID) }
	e.put("owner")
	e.set(func() { e.err = errors.New("it says neither") })
	require.NotEmpty(t, checked(t, g, "ada"))
	on(9 * time.Hour)
	for range int(guardDoubts / guardLooks) {
		require.NotContains(t, checked(t, g, "ada"), notConfirmed, "an answer missed long before is not counted")
		assert.False(t, doubted())
		on(guardLooks)
	}
	assert.Contains(t, checked(t, g, "ada"), notConfirmed)
	assert.True(t, doubted())
	assert.NotEmpty(t, <-news)
	assert.Zero(t, e.stopped, "it is refused by nobody")
	e.set(func() { e.err = nil })
	on(guardRetry)
	assert.Empty(t, checked(t, g, "ada"))
	assert.False(t, doubted())
	assert.NotEmpty(t, <-news)
	assert.Empty(t, news)
}

// The first look at an account may end after the person signed in to it.
func TestLoginGuard_AsksByItselfOfALoginItHadNoAnswerOf(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	g.retry, g.looks, g.doubts = 0, time.Millisecond, time.Millisecond
	on := clocked(g)
	doubted := func() bool { return g.Doubted(hostworkspace.ClaudeHarness, accounts.DefaultID) }
	e.set(func() { e.err = errors.New("it says neither") })
	require.NotEmpty(t, checked(t, g, "ada"))
	require.Eventually(t, func() bool { on(guardLooks / 10); return doubted() }, 5*time.Second, time.Millisecond, "with no work of a Bot")
	e.set(func() { e.err = nil })
	require.Eventually(t, func() bool { return !doubted() }, 5*time.Second, time.Millisecond)
	asked := func() int { e.mu.Lock(); defer e.mu.Unlock(); return e.asked }
	before := asked()
	require.Never(t, func() bool { return asked() != before }, 50*time.Millisecond, 5*time.Millisecond, "and no more once it was told")
}

// A check of the login before may end well after a sign-in gave the account another.
func TestLoginGuard_AnAnswerOfTheLoginBeforeASignInLetsNoBotRunOnTheNew(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	e.put("one before")
	g := openGuard(t, t.TempDir(), e)
	require.Empty(t, checked(t, g, "ada"))
	require.NoError(t, g.Admit(harness, accounts.DefaultID, "kai"))
	key := harness + "/" + accounts.DefaultID
	was := g.kept.Logins[key]
	assert.Equal(t, []string{"ada", "kai"}, was.Bots)
	stale := &loginCheck{end: func() {}, done: make(chan struct{})}
	g.mu.Lock()
	g.checks[key] = stale
	g.mu.Unlock()
	run, err := g.signIn(t.Context(), harness, accounts.DefaultID, "", held, func(bool) error { return nil })
	require.NoError(t, err)
	said := make(chan string, 1)
	go func() { said <- g.Check(context.Background(), harness, accounts.DefaultID, "ada") }()
	require.Never(t, func() bool { return len(said) > 0 }, 50*time.Millisecond, 5*time.Millisecond)
	// The sign-in has the engine asked at once, which answers here only when it is told to.
	told := make(chan struct{})
	answer := sync.OnceFunc(func() { close(told) })
	t.Cleanup(answer)
	e.set(func() { e.asked, e.onWait = 0, func() { <-told } })
	require.NoError(t, run.Code("good"))
	require.Error(t, g.Admit(harness, accounts.DefaultID, "ada"), "whose it is, is not known")
	g.answered(harness, accounts.DefaultID, stale, was, "", false)
	require.Never(t, func() bool { return len(said) > 0 }, 50*time.Millisecond, 5*time.Millisecond, "the answer is of the login before")
	answer()
	assert.Empty(t, <-said)
	assert.Equal(t, 1, e.asked, "she runs once the engine said whose the new one is")
	assert.NotEmpty(t, g.kept.Logins[key].Owner)
	require.NoError(t, g.Admit(harness, accounts.DefaultID, "ada"))
	e.put("one before")
	assert.Equal(t, needsSignIn, checked(t, g, "ada"))
	assert.Error(t, g.Admit(harness, accounts.DefaultID, "ada"))
}

func TestLoginGuard_ASuspectedLoginIsAskedOfThoughTheFileLooksAsItWasAndUntilTheEngineAnswers(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	g.retry = time.Millisecond
	require.Empty(t, checked(t, g, "ada"))
	assert.True(t, g.Suspect(harness, accounts.DefaultID, false)())
	assert.Equal(t, 2, e.asked)
	e.set(func() { e.err = errors.New("the provider is not reached") })
	// A check that took the file for the same just before says nothing of it either.
	key := harness + "/" + accounts.DefaultID
	stale := &loginCheck{end: func() {}, done: make(chan struct{})}
	g.mu.Lock()
	was := g.kept.Logins[key]
	g.checks[key] = stale
	g.mu.Unlock()
	said := make(chan string, 1)
	go func() { said <- g.Check(context.Background(), harness, accounts.DefaultID, "ada") }()
	require.Never(t, func() bool { return len(said) > 0 }, 20*time.Millisecond, 5*time.Millisecond)
	confirmed := make(chan bool, 1)
	confirm := g.Suspect(harness, accounts.DefaultID, false)
	go func() { confirmed <- confirm() }()
	g.answered(harness, accounts.DefaultID, stale, was, "", false)
	assert.NotEmpty(t, <-said, "no Bot runs on it meanwhile")
	assert.NotEmpty(t, checked(t, g, "ada"))
	require.Never(t, func() bool { return len(confirmed) > 0 }, 50*time.Millisecond, 5*time.Millisecond)
	run, err := g.signIn(t.Context(), harness, accounts.DefaultID, "", held, func(bool) error { return nil })
	require.NoError(t, err)
	require.NoError(t, run.Code("good"))
	e.set(func() { e.err = nil })
	assert.False(t, <-confirmed, "the failure was not the new login's")
	require.Eventually(t, func() bool { return checked(t, g, "ada") == "" }, 5*time.Second, time.Millisecond)
	news, _ := g.answered(harness, accounts.DefaultID, &loginCheck{done: make(chan struct{})}, was, "no answer", true)
	assert.False(t, news)
	assert.Empty(t, g.unanswered, "an answer missed of the login before is none of this one's")
	e.set(func() { e.owner = "another" })
	assert.False(t, g.Suspect(harness, accounts.DefaultID, false)())
	assert.Equal(t, needsSignIn, checked(t, g, "ada"))
}

func TestLoginGuard_ALoginSuspectedJustAfterAMissedAnswerIsAskedOfAtOnce(t *testing.T) {
	e := &loginEngine{}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	require.Empty(t, checked(t, g, "ada"))
	e.put("owner")
	e.set(func() { e.err = errors.New("the provider is not reached") })
	require.NotEmpty(t, checked(t, g, "ada"))
	g.Suspect(hostworkspace.ClaudeHarness, accounts.DefaultID, false)
	e.set(func() { e.err = nil })
	start := time.Now()
	assert.Empty(t, checked(t, g, "ada"), "the answer missed before is not of the suspicion")
	assert.Less(t, time.Since(start), guardHeld)
}

func TestLoginGuard_ARefusalOfTheLoginBeforeASignInMarksNothingAfterIt(t *testing.T) {
	e := &loginEngine{}
	e.put("")
	g := openGuard(t, t.TempDir(), e)
	expired := 0
	g.expire = func(string, string) { expired++ }
	was := seenLogin{kept: g.loginLocked(hostworkspace.ClaudeHarness + "/" + accounts.DefaultID)}
	refuse := func(was seenLogin) string {
		why, _ := g.refuse(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, LoginGone, was)
		return why
	}
	require.Equal(t, needsSignIn, refuse(was))
	require.Equal(t, 1, expired)
	run, err := g.signIn(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, "", held, func(bool) error { return nil })
	require.NoError(t, err)
	require.NotEqual(t, needsSignIn, refuse(was), "nor while it is under way")
	require.NoError(t, run.Code("good"))
	require.NotEqual(t, needsSignIn, refuse(was))
	assert.Equal(t, 1, expired)
}

func TestLoginGuard_KeepsWhatABotDidOverTheRenewalsItCanMake(t *testing.T) {
	g := openGuard(t, t.TempDir(), &loginEngine{})
	add := func(kind LoginChangeKind) {
		g.changedLocked(hostworkspace.ClaudeHarness, accounts.DefaultID, kind, guardedLogin{}, nil)
	}
	add(LoginReplaced)
	add(LoginGone)
	for range maxLoginChanges + 10 {
		add(LoginRenewed)
	}
	changes := g.Changes()
	require.Len(t, changes, maxLoginChanges)
	assert.Equal(t, LoginReplaced, changes[0].Kind)
	assert.Equal(t, LoginGone, changes[1].Kind)
	assert.Equal(t, LoginRenewed, changes[2].Kind)
}

func TestLoginGuard_StopsAgainWhereAWorkspaceDidNotEnd(t *testing.T) {
	e := &loginEngine{stopErr: errors.New("it goes on")}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	require.Empty(t, checked(t, g, "ada"))
	e.put("another")
	require.Equal(t, needsSignIn, checked(t, g, "ada"))
	e.set(func() { e.stopErr = nil })
	require.Equal(t, needsSignIn, checked(t, g, "ada"))
	require.Equal(t, needsSignIn, checked(t, g, "ada"))
	assert.Equal(t, 2, e.stopped, "and no more once it did")
}

func TestLoginGuard_KeepsNothingThatTellsWhoseALoginIs(t *testing.T) {
	state := t.TempDir()
	e := &loginEngine{}
	e.put("me@example.invalid")
	g := openGuard(t, state, e)
	require.Empty(t, checked(t, g, "ada"))
	e.put("you@example.invalid")
	require.NotEmpty(t, checked(t, g, "ada"))
	file := filepath.Join(AccountsDir(state), guardFile)
	raw, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(raw), string(LoginReplaced))
	assert.NotContains(t, string(raw), "example.invalid")
	info, err := os.Stat(file)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestNewLoginGuard_DoesNotBeginAnewOverAFileItCannotRead(t *testing.T) {
	state := t.TempDir()
	require.NoError(t, os.MkdirAll(AccountsDir(state), 0o700))
	for _, raw := range []string{"{", "{}"} {
		require.NoError(t, os.WriteFile(filepath.Join(AccountsDir(state), guardFile), []byte(raw), 0o600))
		_, err := NewLoginGuard(LoginGuardOptions{StateDir: state, Engine: &loginEngine{}})
		assert.Error(t, err, "a refused login would run again")
	}
}

func TestLoginGuard_LooksAtTheAccountsOnceTheEngineTakesALoginFolder(t *testing.T) {
	e := &loginEngine{unfit: ErrLoginUnsupported}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	g.looks = 5 * time.Millisecond
	require.Equal(t, ErrLoginUnsupported.Error(), checked(t, g, "ada"))
	e.set(func() { e.unfit = nil })
	require.Eventually(t, func() bool { return g.SignedInOnce(hostworkspace.ClaudeHarness, accounts.DefaultID) }, 5*time.Second, 5*time.Millisecond,
		"no Bot asked again")
}

func TestLoginGuard_ACheckKeepsWhatWasNotedWhileItAsked(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	e := &loginEngine{}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	require.Empty(t, checked(t, g, "ada"))
	key := harness + "/" + accounts.DefaultID
	g.mu.Lock()
	g.kept.Logins[key].Unlisted = true
	g.mu.Unlock()
	e.put("owner")
	e.set(func() {
		e.running = []string{"zoe"}
		e.onAsk = func() {
			assert.NoError(t, g.listed(harness, accounts.DefaultID))
			assert.NoError(t, g.Admit(harness, accounts.DefaultID, "mira"))
		}
	})
	require.Empty(t, checked(t, g, ""))
	assert.Empty(t, g.unlisted(harness), "it was listed")
	g.mu.Lock()
	defer g.mu.Unlock()
	assert.ElementsMatch(t, []string{"zoe", "mira"}, g.kept.Logins[key].Bots, "ada runs no more")
}

// unnamedLogin is a guard and an engine just signed in to, whose provider names no owner.
func unnamedLogin(t *testing.T, refusal error) (*LoginGuard, *loginEngine) {
	t.Helper()
	e := &loginEngine{unnamed: refusal, written: "one"}
	g := openGuard(t, t.TempDir(), e)
	run, err := g.signIn(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, v1alpha1.MethodConsole, held, func(bool) error { return nil })
	require.NoError(t, err)
	require.NoError(t, run.Code("good"))
	require.Eventually(t, func() bool { return checked(t, g, "ada") == "" }, 5*time.Second, time.Millisecond, "the sign-in that just succeeded is used")
	return g, e
}

func TestLoginGuard_ALoginWhoseOwnerTheProviderDoesNotNameRunsAsLongAsItsFileIsTheSignInsOwn(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	for name, refusal := range map[string]error{"refused": ErrSignedOut, "not named": errors.New("not for this token")} {
		t.Run(name, func(t *testing.T) {
			g, e := unnamedLogin(t, refusal)
			e.put("owner")
			require.Empty(t, checked(t, g, "ada"), "the same login in another file")
			require.True(t, g.Suspect(harness, accounts.DefaultID, false)(), "a limit is the login's own")

			e.put("another")
			e.set(func() { e.written = "two" })
			assert.Equal(t, needsSignIn, checked(t, g, "ada"), "nobody can tell a renewal from another's login")
			assert.Equal(t, LoginGone, g.Changes()[len(g.Changes())-1].Kind)
			e.set(func() { e.written = "one" })
			assert.Equal(t, needsSignIn, checked(t, g, "ada"))
		})
	}
}

func TestLoginGuard_ALoginOfAnUnknownOwnerThatATaskWasRefusedOnNeedsASignIn(t *testing.T) {
	g, _ := unnamedLogin(t, ErrSignedOut)
	assert.False(t, g.Suspect(hostworkspace.ClaudeHarness, accounts.DefaultID, true)())
	assert.Equal(t, needsSignIn, checked(t, g, "ada"))
}

func TestLoginGuard_AnOwnerNamedLaterIsTheOneOfTheUnchangedFileAlone(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	g, e := unnamedLogin(t, ErrSignedOut)
	e.set(func() { e.unnamed = nil })
	require.True(t, g.Suspect(harness, accounts.DefaultID, false)())
	e.put("owner")
	e.set(func() { e.written = "two" })
	require.Empty(t, checked(t, g, "ada"), "a renewal is the owner's, now that they are known")
	e.set(func() { e.unnamed = ErrSignedOut })
	assert.False(t, g.Suspect(harness, accounts.DefaultID, false)(), "and what the provider refuses is refused")

	g, e = unnamedLogin(t, ErrSignedOut)
	e.put("another")
	e.set(func() { e.unnamed, e.written = nil, "two" })
	assert.Equal(t, needsSignIn, checked(t, g, "ada"))
	assert.Equal(t, LoginReplaced, g.Changes()[len(g.Changes())-1].Kind)
}

func TestLoginGuard_ALoginOfAnUnknownOwnerThatWasNotSignedInToHereRunsNothing(t *testing.T) {
	e := &loginEngine{unnamed: ErrSignedOut, written: "one"}
	e.put("owner")
	g := openGuard(t, t.TempDir(), e)
	assert.Equal(t, needsSignIn, checked(t, g, "ada"))
}
