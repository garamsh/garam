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

	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// loginEngine is a LoginEngine whose one login a test puts there.
type loginEngine struct {
	mu sync.Mutex
	// owner is whose the login is, empty for a file the engine takes no login from; file.Present is
	// false where there is none.
	owner    string
	file     hostworkspace.LoginFile
	err      error // why the engine does not answer
	stopErr  error
	running  []string
	asked    int
	stopped  int
	onAsk    func() // run while the engine is asked
	signIns  []*fakeSignIn
	noSignIn error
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

func (e *loginEngine) Owner(context.Context, string, string, bool) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked++
	if e.err != nil {
		return "", e.err
	}
	owner := e.owner
	if e.onAsk != nil {
		e.onAsk()
	}
	if owner == "" {
		return "", ErrSignedOut
	}
	return owner, nil
}

func (e *loginEngine) File(context.Context, string, string) (hostworkspace.LoginFile, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.file.Present {
		return hostworkspace.LoginFile{}, hostworkspace.ErrNoLogin
	}
	return e.file, nil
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

func (e *loginEngine) SignIn(_ context.Context, _, account string) (LoginSignIn, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.noSignIn != nil {
		return nil, e.noSignIn
	}
	run := &fakeSignIn{engine: e, account: account}
	e.signIns = append(e.signIns, run)
	return run, nil
}

// fakeSignIn takes the code "good", with which the new login is the owner's.
type fakeSignIn struct {
	engine  *loginEngine
	account string
}

func (r *fakeSignIn) URL() string { return "https://claude.example/authorize" }
func (r *fakeSignIn) End()        {}

func (r *fakeSignIn) Code(code string) error {
	if code != "good" {
		return errors.New("the engine did not take the code")
	}
	r.engine.put("owner")
	return nil
}

func openGuard(t *testing.T, state string, e *loginEngine) *LoginGuard {
	t.Helper()
	g, err := NewLoginGuard(LoginGuardOptions{
		StateDir: state, Engine: e, Held: func(string, string) string { return "" }, Logger: slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = g.Close() })
	return g
}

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

			run, err := g.signIn(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, func(bool) error { return nil })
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
	run, err := g.signIn(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, func(bool) error { return nil })
	require.NoError(t, err)
	_, err = g.signIn(t.Context(), hostworkspace.ClaudeHarness, accounts.DefaultID, func(bool) error { return nil })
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
