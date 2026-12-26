package hostworkspace_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/loginrun"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// TestEngines_AConsoleSignInKeepsALoginAndMakesNoKey signs an account with a subscription's login in to a
// Console account, and runs on it.
func TestEngines_AConsoleSignInKeepsALoginAndMakesNoKey(t *testing.T) {
	t.Parallel()
	const harness = hostworkspace.ClaudeHarness
	subscribed := hostworkspace.NewEnginePlace(t, harness)
	subscribed.PutLogin(t, hostworkspace.Tokens{})
	p := subscribed.OnConsole()
	engines := &loginrun.Engines{Provider: p.Provider}
	before, err := engines.File(t.Context(), harness, hostworkspace.DefaultAccount)
	require.NoError(t, err)
	for name, end := range map[string]func(run daemon.LoginSignIn){
		"a code it does not take": func(run daemon.LoginSignIn) {
			assert.ErrorIs(t, run.Code("half-a-code"), daemon.ErrCodeRefused)
		},
		"a code the provider refuses": func(run daemon.LoginSignIn) {
			assert.ErrorIs(t, run.Code("refused#"+signInState.FindStringSubmatch(run.URL())[1]), daemon.ErrCodeRefused)
		},
		"an end": func(run daemon.LoginSignIn) { run.End() },
	} {
		run, err := engines.SignIn(t.Context(), harness, hostworkspace.DefaultAccount, v1alpha1.MethodConsole, hooks)
		require.NoError(t, err, name)
		end(run)
		after, err := engines.File(t.Context(), harness, hostworkspace.DefaultAccount)
		require.NoError(t, err)
		assert.Equal(t, before, after, "%s leaves the login there was", name)
	}

	run, err := engines.SignIn(t.Context(), harness, hostworkspace.DefaultAccount, v1alpha1.MethodConsole, hooks)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(run.URL(), "https://platform.claude.com/"), run.URL())
	assert.NotContains(t, run.URL(), "create_api_key")
	require.NoError(t, run.Code("code#"+signInState.FindStringSubmatch(run.URL())[1]))
	owner, err := engines.Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true, Usage: true})
	require.NoError(t, err)
	assert.Len(t, owner.Written, 64, "and of which file it is the answer")
	owner.Written = ""
	assert.Equal(t, daemon.LoginOwner{ID: "fake@example.invalid\x00o", Email: "fake@example.invalid", Plan: daemon.LoginShared}, owner)
	assert.NoError(t, p.Start(t, "one")())
	assert.Zero(t, p.Keys())
}

func TestEngines_AGuardedConsoleLoginThatIsNotTheOwnersRunsNothing(t *testing.T) {
	for name, tt := range map[string]struct {
		swap func(t *testing.T, p hostworkspace.EnginePlace)
		kind daemon.LoginChangeKind
	}{
		"another account's that says it is the owner's": {func(t *testing.T, p hostworkspace.EnginePlace) {
			p.PutLogin(t, hostworkspace.Tokens{Access: "two"})
		}, daemon.LoginReplaced},
		"one whose renewal is refused": {func(t *testing.T, p hostworkspace.EnginePlace) {
			p.PutLogin(t, hostworkspace.Tokens{Dead: true})
		}, daemon.LoginGone},
		"one the provider does not know": {func(t *testing.T, p hostworkspace.EnginePlace) {
			p.PutLogin(t, hostworkspace.Tokens{Made: true})
		}, daemon.LoginGone},
		"one that names two tokens": {func(t *testing.T, p hostworkspace.EnginePlace) {
			p.PutRaw(t, func(login string) string { return strings.TrimSuffix(login, "}") + `, "access_token": "another"}` })
		}, ""},
		"one that names another token by an escape": {func(t *testing.T, p hostworkspace.EnginePlace) {
			p.PutRaw(t, func(login string) string { return strings.TrimSuffix(login, "}") + `, "access\u005ftoken": "another"}` })
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			const harness = hostworkspace.ClaudeHarness
			p := hostworkspace.NewConsolePlace(t)
			g := guardOf(t, p)
			p.PutLogin(t, hostworkspace.Tokens{})
			require.Empty(t, settled(t, g, harness), "the owner's login runs")
			p.PutLogin(t, hostworkspace.Tokens{})
			require.Empty(t, settled(t, g, harness), "and so does one the owner's engine renewed")

			tt.swap(t, p)
			if tt.kind == "" {
				before := len(g.Changes())
				assert.NotEmpty(t, g.Check(t.Context(), harness, hostworkspace.DefaultAccount, "ada"))
				require.Eventually(t, func() bool {
					why := g.Check(t.Context(), harness, hostworkspace.DefaultAccount, "ada")
					return why == "the engine did not answer whose login it is"
				}, 50*time.Second, 50*time.Millisecond)
				assert.Len(t, g.Changes(), before, "what cannot be read is no login that is gone")
				return
			}
			assert.NotEmpty(t, settled(t, g, harness))
			changes := g.Changes()
			assert.Equal(t, tt.kind, changes[len(changes)-1].Kind)
		})
	}
}

// TestEngines_ConsoleRunsRenewOneLoginTogether has four workspaces of an account run on a login that ended,
// beside a question of whose it is, and holds that none of them changes what configures the engine.
func TestEngines_ConsoleRunsRenewOneLoginTogether(t *testing.T) {
	t.Parallel()
	p := hostworkspace.NewConsolePlace(t)
	p.PutLogin(t, hostworkspace.Tokens{})
	engines := &loginrun.Engines{Provider: p.Provider}
	runs := map[string]func() error{}
	for _, name := range []string{"one", "two", "three", "four"} {
		runs[name] = p.Start(t, workspace.Name(name))
	}
	for _, change := range []string{"echo x > configs/default.json", "echo x > configs/other.json", "mv configs mine", "rm -r configs"} {
		assert.NotZero(t, p.Shell(t, "one", "cd /run/garam-login && "+change), change)
	}
	assert.Zero(t, p.Shell(t, "one", "grep -q user_oauth /run/garam-login/configs/default.json"), "control: it is there")
	for round := range 3 {
		before := p.EndLogin(t)
		var wg sync.WaitGroup
		for name, run := range runs {
			wg.Go(func() { assert.NoError(t, run(), name) })
		}
		time.Sleep(time.Duration(round) * 100 * time.Millisecond)
		_, err := engines.Owner(t.Context(), hostworkspace.ClaudeHarness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true})
		assert.NoError(t, err)
		wg.Wait()
		renewed, refused, kept := p.Renewals(t)
		assert.Equal(t, before+1, renewed, fmt.Sprintf("round %d", round))
		assert.Zero(t, refused)
		assert.True(t, kept)
	}
}

// TestEngines_AConsoleQuestionThatTakesTooLongIsNotEndedWhileItRenews has the time of a question be over
// while the engine renews the login.
func TestEngines_AConsoleQuestionThatTakesTooLongIsNotEndedWhileItRenews(t *testing.T) {
	t.Parallel()
	const takes, limit = 9 * time.Second, 3 * time.Second
	p := hostworkspace.NewConsolePlace(t)
	p.PutLogin(t, hostworkspace.Tokens{})
	before := p.EndLogin(t)
	p.SetRenews(takes)
	began := time.Now()
	_, _ = (&loginrun.Engines{Provider: p.Provider, OwnerTimeout: limit}).Owner(t.Context(), hostworkspace.ClaudeHarness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{})
	assert.Greater(t, time.Since(began), limit)
	time.Sleep(time.Until(began.Add(takes + limit + time.Second)))
	renewed, refused, kept := p.Renewals(t)
	require.Equal(t, before+1, renewed)
	assert.Zero(t, refused)
	assert.True(t, kept, "the login is the one of the renewal")
}

func TestEngines_AProviderThatIsNotReachedChangesNoConsoleLogin(t *testing.T) {
	for name, ended := range map[string]bool{"a login that ended": true, "one that has not": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := hostworkspace.NewConsolePlace(t)
			engines := &loginrun.Engines{Provider: p.Provider}
			p.PutLogin(t, hostworkspace.Tokens{})
			if ended {
				p.EndLogin(t)
			}
			p.SetDown(true)
			_, err := engines.Owner(t.Context(), hostworkspace.ClaudeHarness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true})
			require.Error(t, err)
			require.NotErrorIs(t, err, daemon.ErrSignedOut)
			p.SetDown(false)
			_, err = engines.Owner(t.Context(), hostworkspace.ClaudeHarness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true})
			assert.NoError(t, err)
		})
	}
}

// TestEngines_AConsoleLoginOfAnUnknownOwnerRunsAsLongAsItIsWhatTheSignInLeft has the provider not name the
// owner of a Console account's token.
func TestEngines_AConsoleLoginOfAnUnknownOwnerRunsAsLongAsItIsWhatTheSignInLeft(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	for _, status := range []int{401, 403} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			t.Parallel()
			p := hostworkspace.NewConsolePlace(t)
			p.SetUnnamed(status)
			p.PutLogin(t, hostworkspace.Tokens{})
			engines := &loginrun.Engines{Provider: p.Provider}
			_, err := engines.Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{})
			require.Error(t, err)
			run, err := engines.SignIn(t.Context(), harness, hostworkspace.DefaultAccount, v1alpha1.MethodConsole, hooks)
			require.NoError(t, err)
			require.NoError(t, run.Code("code#"+signInState.FindStringSubmatch(run.URL())[1]))
			// What the guard keeps as a sign-in ends.
			kept := daemon.AccountsDir(p.State)
			require.NoError(t, os.MkdirAll(kept, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(kept, "logins.json"), []byte(`{"key":"made-up","logins":{"claude-code/default":{"seen":"2026-01-01T00:00:00Z","fresh":true}}}`), 0o600))
			g := guardOf(t, p)
			require.Empty(t, settled(t, g, harness), "the sign-in that just succeeded is used")
			assert.NoError(t, p.Start(t, "one")())

			p.PutRaw(t, func(login string) string { return login })
			require.Empty(t, settled(t, g, harness), "the same login in another file")
			p.PutLogin(t, hostworkspace.Tokens{Access: "two"})
			assert.Equal(t, "the account needs a sign-in", settled(t, g, harness), "nobody can tell whose the new one is")
		})
	}
}

func TestEngines_AConsoleLoginWithABackslashIsOneAndOnlyItsTokenIsRead(t *testing.T) {
	t.Parallel()
	const harness = hostworkspace.ClaudeHarness
	p := hostworkspace.NewConsolePlace(t)
	p.PutLogin(t, hostworkspace.Tokens{})
	p.PutRaw(t, func(login string) string { return strings.TrimSuffix(login, "}") + `, "note": "a \\ and a \"quote\""}` })
	owner, err := (&loginrun.Engines{Provider: p.Provider}).Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{})
	require.NoError(t, err)
	assert.Equal(t, "fake@example.invalid", owner.Email)
}
