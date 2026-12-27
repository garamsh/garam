package hostworkspace_test

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	daemonv1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/internal/daemon/loginrun"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// These hold the daemon's engine commands (loginrun.Engines) and its guard to the engines themselves.
// They are here for the stand-in of the engines' providers, which no other package has.

func guardOf(t *testing.T, p hostworkspace.EnginePlace) *daemon.LoginGuard {
	t.Helper()
	g, err := daemon.NewLoginGuard(daemon.LoginGuardOptions{
		StateDir: p.State, Engine: &loginrun.Engines{Provider: p.Provider}, Held: func(string, string) string { return "" },
		Logger: slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = g.Close() })

	return g
}

// settled asks until the engine has answered.
func settled(t *testing.T, g *daemon.LoginGuard, harness string) string {
	t.Helper()
	var why string
	require.Eventually(t, func() bool {
		why = g.Check(t.Context(), harness, hostworkspace.DefaultAccount, "ada")
		return why == "" || why == "the account needs a sign-in"
	}, 50*time.Second, 50*time.Millisecond, "the engine answers")

	return why
}

func TestEngines_AGuardedLoginThatIsNotTheOwnersRunsNothing(t *testing.T) {
	type swap struct {
		tokens hostworkspace.Tokens
		kind   daemon.LoginChangeKind
	}
	const other = "two"
	for harness, swaps := range map[string]map[string]swap{
		hostworkspace.ClaudeHarness: {
			"another account's":              {hostworkspace.Tokens{Access: other}, daemon.LoginReplaced},
			"one whose renewal is refused":   {hostworkspace.Tokens{Dead: true}, daemon.LoginGone},
			"one the provider does not know": {hostworkspace.Tokens{Made: true}, daemon.LoginGone},
		},
		"codex": {
			"another account's, all of it":                     {hostworkspace.Tokens{Identity: other, Access: other, Account: other}, daemon.LoginReplaced},
			"another account's but for the identity":           {hostworkspace.Tokens{Access: other, Account: other}, daemon.LoginReplaced},
			"another account's but for identity and workspace": {hostworkspace.Tokens{Access: other}, daemon.LoginGone},
			"the owner's, whose renewal is refused":            {hostworkspace.Tokens{Dead: true}, daemon.LoginGone},
			"one whose renewal is refused":                     {hostworkspace.Tokens{Access: other, Account: other, Dead: true}, daemon.LoginGone},
		},
	} {
		for name, tt := range swaps {
			t.Run(harness+": "+name, func(t *testing.T) {
				t.Parallel()
				p := hostworkspace.NewEnginePlace(t, harness)
				g := guardOf(t, p)
				p.PutLogin(t, hostworkspace.Tokens{})
				require.Empty(t, settled(t, g, harness), "the owner's login runs")
				p.PutLogin(t, hostworkspace.Tokens{})
				require.Empty(t, settled(t, g, harness), "and so does one the owner's engine renewed")
				require.Equal(t, daemon.LoginRenewed, g.Changes()[0].Kind)

				p.PutLogin(t, tt.tokens)
				assert.NotEmpty(t, settled(t, g, harness))
				changes := g.Changes()
				assert.Equal(t, tt.kind, changes[len(changes)-1].Kind)
				assert.Equal(t, []string{"ada"}, changes[len(changes)-1].Bots)
				p.PutLogin(t, hostworkspace.Tokens{})
				assert.NotEmpty(t, settled(t, g, harness), "only a sign-in ends it")
			})
		}
	}
}

// Claude Code ends `auth status` before its provider told it whose the login is, which one that answers at
// once does not show.
func TestEngines_NamesTheOwnerHoweverLongTheProviderTakesAndAsksNoModel(t *testing.T) {
	for _, slow := range []time.Duration{0, 100 * time.Millisecond, 2 * time.Second} {
		t.Run(slow.String(), func(t *testing.T) {
			t.Parallel()
			p := hostworkspace.NewEnginePlace(t, hostworkspace.ClaudeHarness)
			p.PutLogin(t, hostworkspace.Tokens{})
			p.SetSlow(slow)
			owner, err := (&loginrun.Engines{Provider: p.Provider}).Owner(t.Context(), hostworkspace.ClaudeHarness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Usage: true})
			require.NoError(t, err)
			assert.Equal(t, daemon.LoginOwner{ID: "fake@example.invalid\x00o", Email: "fake@example.invalid", Plan: daemon.LoginPersonal}, owner)
			assert.Zero(t, p.ModelCalls())
		})
	}
}

// A person who switched statistics off in their own engine has none sent by the daemon's questions either,
// which name the owner all the same.
func TestEngines_AQuestionSendsNoStatisticsThePersonSwitchedOff(t *testing.T) {
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "DISABLE_TELEMETRY", "DO_NOT_TRACK", "DISABLE_ERROR_REPORTING", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC"} {
		t.Setenv(name, "")
	}
	for harness, off := range map[string]map[string]string{
		hostworkspace.ClaudeHarness: {".claude/settings.json": `{"env": {"DISABLE_TELEMETRY": "1", "DISABLE_ERROR_REPORTING": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1"}}`},
		"codex":                     {".codex/config.toml": "[analytics]\nenabled = false\n"},
	} {
		t.Run(harness, func(t *testing.T) {
			p := hostworkspace.NewEnginePlace(t, harness)
			home := t.TempDir()
			p.SetPerson(home)
			engines := &loginrun.Engines{Provider: p.Provider}
			p.PutLogin(t, hostworkspace.Tokens{})
			before, err := engines.Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{})
			require.NoError(t, err)
			sent := p.Reports()
			if harness == hostworkspace.ClaudeHarness {
				require.Positive(t, sent)
			}
			for name, content := range off {
				file := filepath.Join(home, name)
				require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
				require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
			}

			owner, err := engines.Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{})
			require.NoError(t, err)
			assert.Equal(t, before, owner)
			assert.Equal(t, sent, p.Reports())
			if harness == hostworkspace.ClaudeHarness {
				renewed := p.EndLogin(t)
				_, err = engines.Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true})
				require.NoError(t, err)
				now, refused, kept := p.Renewals(t)
				assert.Equal(t, renewed+1, now, "and a login that ended is renewed as before")
				assert.Zero(t, refused)
				assert.True(t, kept)
			}
		})
	}
}

// TestEngines_AQuestionBesideRunsThatRenewSendsNoToken asks at each moment of a renewal by the runs of
// four workspaces.
func TestEngines_AQuestionBesideRunsThatRenewSendsNoToken(t *testing.T) {
	p := hostworkspace.NewEnginePlace(t, hostworkspace.ClaudeHarness)
	p.PutLogin(t, hostworkspace.Tokens{})
	engines := &loginrun.Engines{Provider: p.Provider}
	runs := map[string]func() error{}
	for _, name := range []string{"one", "two", "three", "four"} {
		runs[name] = p.Start(t, workspace.Name(name))
	}
	for round := range 8 {
		p.EndLogin(t)
		var wg sync.WaitGroup
		for name, run := range runs {
			wg.Go(func() { assert.NoError(t, run(), name) })
		}
		time.Sleep(time.Duration(round) * 60 * time.Millisecond)
		_, err := engines.Owner(t.Context(), hostworkspace.ClaudeHarness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true, Usage: true})
		assert.NoError(t, err)
		wg.Wait()
	}
	_, refused, _ := p.Renewals(t)
	assert.Zero(t, refused)
}

// TestEngines_AQuestionKeepsTheLoginItRenewsHoweverLongTheProviderTakes has a provider take almost as long
// to renew the login as Claude Code (2.1.354) waits, half a minute, and then its time to name the owner.
func TestEngines_AQuestionKeepsTheLoginItRenewsHoweverLongTheProviderTakes(t *testing.T) {
	t.Parallel()
	p := hostworkspace.NewEnginePlace(t, hostworkspace.ClaudeHarness)
	p.PutLogin(t, hostworkspace.Tokens{})
	before := p.EndLogin(t)
	p.SetRenews(28 * time.Second)
	p.SetSlow(5 * time.Second)
	of, err := (&loginrun.Engines{Provider: p.Provider}).Owner(t.Context(), hostworkspace.ClaudeHarness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true, Usage: true})
	require.NoError(t, err)
	assert.NotEmpty(t, of)
	renewed, refused, kept := p.Renewals(t)
	assert.Equal(t, before+1, renewed)
	assert.Zero(t, refused)
	assert.True(t, kept)
}

// TestEngines_AQuestionWaitsForNoLockThatWasLeftBehind has a lock of a renewal in the login's folder that
// nobody holds, as a workspace that was killed leaves it while another of the account goes on.
func TestEngines_AQuestionWaitsForNoLockThatWasLeftBehind(t *testing.T) {
	t.Parallel()
	p := hostworkspace.NewEnginePlace(t, hostworkspace.ClaudeHarness)
	p.PutLogin(t, hostworkspace.Tokens{})
	p.Start(t, "beside")
	p.LeaveLock(t, time.Now().Add(-13*time.Second))
	began := time.Now()
	_, err := (&loginrun.Engines{Provider: p.Provider}).Owner(t.Context(), hostworkspace.ClaudeHarness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true, Usage: true})
	require.NoError(t, err)
	assert.Less(t, time.Since(began), 30*time.Second)
}

// TestEngines_TheGuardsQuestionLosesNoRenewalOfTheRunsBesideIt has the access token of a login end, and
// the guard's checks for four Bots start with a task of each and soon after, against a stand-in that takes
// each renewal token once: one of the runs renews, and the question sends no token of a run's.
func TestEngines_TheGuardsQuestionLosesNoRenewalOfTheRunsBesideIt(t *testing.T) {
	const harness = hostworkspace.ClaudeHarness
	p := hostworkspace.NewEnginePlace(t, harness)
	p.PutLogin(t, hostworkspace.Tokens{})
	g := guardOf(t, p)
	require.Empty(t, settled(t, g, harness))
	runs := map[string]func() error{}
	for _, name := range []string{"one", "two", "three", "four"} {
		runs[name] = p.Start(t, workspace.Name(name))
	}
	for round := range 3 {
		before := p.EndLogin(t)
		var wg sync.WaitGroup
		for name, run := range runs {
			wg.Go(func() { assert.NoError(t, run(), name) })
			wg.Go(func() {
				time.Sleep(time.Duration(round) * 200 * time.Millisecond)
				g.Check(t.Context(), harness, hostworkspace.DefaultAccount, name)
			})
		}
		wg.Wait()
		renewed, refused, kept := p.Renewals(t)
		assert.Equal(t, before+1, renewed, "one of them renews the login")
		assert.Zero(t, refused, "no token is sent again")
		assert.True(t, kept, "the login kept is the last renewed")
		assert.Empty(t, settled(t, g, harness))
	}
	for _, change := range g.Changes() {
		assert.Equal(t, daemon.LoginRenewed, change.Kind)
	}
}

func TestEngines_AProviderThatIsNotReachedChangesNoLogin(t *testing.T) {
	for _, harness := range []string{hostworkspace.ClaudeHarness, "codex"} {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			p := hostworkspace.NewEnginePlace(t, harness)
			engines := &loginrun.Engines{Provider: p.Provider}
			p.PutLogin(t, hostworkspace.Tokens{})
			p.SetDown(true)
			_, err := engines.Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true, Usage: true})
			require.Error(t, err)
			require.NotErrorIs(t, err, daemon.ErrSignedOut)
			p.SetDown(false)
			_, err = engines.Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true, Usage: true})
			require.NoError(t, err)
			p.DropLogin(t)
			_, err = engines.Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true, Usage: true})
			assert.ErrorIs(t, err, daemon.ErrSignedOut)
		})
	}
}

// The guard's second question renews nothing, and is answered from the identity token as it is.
func TestEngines_CodexNamesTheWorkspaceItsRunsReachBeforeItRenews(t *testing.T) {
	p := hostworkspace.NewEnginePlace(t, "codex")
	engines := &loginrun.Engines{Provider: p.Provider}
	p.PutLogin(t, hostworkspace.Tokens{})
	owner, err := engines.Owner(t.Context(), "codex", hostworkspace.DefaultAccount, daemon.OwnerQuestion{Usage: true})
	require.NoError(t, err)
	p.PutLogin(t, hostworkspace.Tokens{Access: "two", Account: "two"})
	other, err := engines.Owner(t.Context(), "codex", hostworkspace.DefaultAccount, daemon.OwnerQuestion{Usage: true})
	require.NoError(t, err)
	assert.NotEqual(t, owner, other)
}

// TestEngines_CodexSaysItsUsageBesideWhoseTheLoginIsAndLosesNoLoginToIt has the login need a renewal, and
// a provider that says the usage at once or too late.
func TestEngines_CodexSaysItsUsageBesideWhoseTheLoginIsAndLosesNoLoginToIt(t *testing.T) {
	const harness = "codex"
	five, week, resets := 42.0, 100.0, time.Unix(hostworkspace.UsageResets, 0).UTC()
	said := []accounts.Usage{
		{Window: accounts.WindowFiveHour, Percent: &five, ResetsAt: &resets},
		{Window: accounts.WindowWeek, Percent: &week, Limited: true, ResetsAt: &resets},
	}
	for name, takes := range map[string]time.Duration{"at once": 0, "too late": 20 * time.Second} {
		for _, renew := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, renewed first %t", name, renew), func(t *testing.T) {
				t.Parallel()
				p := hostworkspace.NewEnginePlace(t, harness)
				p.PutLogin(t, hostworkspace.Tokens{})
				before := p.EndLogin(t)
				p.SetUsage(takes)
				p.SetRenews(3 * time.Second)
				began := time.Now()
				owner, err := (&loginrun.Engines{Provider: p.Provider}).Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: renew, Usage: true})
				require.NoError(t, err)
				assert.NotEmpty(t, owner.ID)
				if takes == 0 {
					assert.Equal(t, said, owner.Usage)
				} else {
					assert.Empty(t, owner.Usage)
				}
				assert.Less(t, time.Since(began), 20*time.Second)
				renewed, refused, kept := p.Renewals(t)
				// Codex renews a login that ended by itself, and again where it is asked to.
				want := before + 1
				if renew {
					want++
				}
				assert.Equal(t, want, renewed, "the usage takes no renewal")
				assert.Zero(t, refused)
				assert.True(t, kept)
				assert.Zero(t, p.ModelCalls())
			})
		}
	}
}

// TestEngines_CodexIsNotEndedWhileItRenewsForItsUsage has the renewals for the first question fail in passing.
// Codex (0.179.0) says whose the login is all the same, and renews it for the second, here for longer than
// the usage is waited for. It tries as often as fails says before that.
func TestEngines_CodexIsNotEndedWhileItRenewsForItsUsage(t *testing.T) {
	const harness = "codex"
	for renew, fails := range map[bool]int{true: 6, false: 2} {
		t.Run(fmt.Sprintf("renewed first %t", renew), func(t *testing.T) {
			t.Parallel()
			p := hostworkspace.NewEnginePlace(t, harness)
			p.PutLogin(t, hostworkspace.Tokens{})
			before := p.EndLogin(t)
			p.SetFails(fails)
			p.SetRenews(15 * time.Second)
			began := time.Now()
			owner, err := (&loginrun.Engines{Provider: p.Provider}).Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: renew, Usage: true})
			require.NoError(t, err)
			assert.NotEmpty(t, owner.ID)
			assert.Less(t, time.Since(began), 30*time.Second)
			require.Zero(t, p.Fails(), "the renewals for the first question failed")
			// A renewal the stand-in took goes on there where the engine was ended.
			time.Sleep(16 * time.Second)
			renewed, refused, kept := p.Renewals(t)
			require.Equal(t, before+1, renewed, "it was renewed for the second")
			assert.Zero(t, refused)
			assert.True(t, kept, "the login is the one of the last renewal")
		})
	}
}

// TestEngines_AQuestionThatTakesTooLongIsNotEndedWhileItRenews has the time of a question be over while the
// engine renews the login.
func TestEngines_AQuestionThatTakesTooLongIsNotEndedWhileItRenews(t *testing.T) {
	for _, harness := range []string{hostworkspace.ClaudeHarness, "codex"} {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			const takes, limit = 12 * time.Second, 5 * time.Second
			p := hostworkspace.NewEnginePlace(t, harness)
			p.PutLogin(t, hostworkspace.Tokens{})
			before := p.EndLogin(t)
			p.SetRenews(takes)
			began := time.Now()
			_, _ = (&loginrun.Engines{Provider: p.Provider, OwnerTimeout: limit}).Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{})
			assert.Greater(t, time.Since(began), limit)
			// A renewal the stand-in took goes on there where the engine was ended.
			time.Sleep(time.Until(began.Add(takes + limit + time.Second)))
			renewed, refused, kept := p.Renewals(t)
			require.Equal(t, before+1, renewed)
			assert.Zero(t, refused)
			assert.True(t, kept, "the login is the one of the renewal")
		})
	}
}

// hooks are those of a guard that keeps nothing.
var hooks = daemon.LoginSignInHooks{Place: func(put func() error) error { return put() }, Ended: func(bool) error { return nil }}

var signInState = regexp.MustCompile(`[?&]state=([A-Za-z0-9_-]+)`)

func TestEngines_SignsInThroughTheEnginesOwnPage(t *testing.T) {
	t.Run("claude-code", func(t *testing.T) {
		t.Parallel()
		const harness = hostworkspace.ClaudeHarness
		p := hostworkspace.NewEnginePlace(t, harness)
		p.PutLogin(t, hostworkspace.Tokens{Access: "two"})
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
			run, err := engines.SignIn(t.Context(), harness, hostworkspace.DefaultAccount, "", hooks)
			require.NoError(t, err, name)
			end(run)
			after, err := engines.File(t.Context(), harness, hostworkspace.DefaultAccount)
			require.NoError(t, err)
			assert.Equal(t, before, after, "%s leaves the login there was", name)
		}

		run, err := engines.SignIn(t.Context(), harness, hostworkspace.DefaultAccount, "", hooks)
		require.NoError(t, err)
		assert.NotImplements(t, (*daemon.LoginDeviceSignIn)(nil), run)
		state := signInState.FindStringSubmatch(run.URL())
		require.NotNil(t, state, run.URL())
		require.NoError(t, run.Code("code#"+state[1]))
		_, err = engines.Owner(t.Context(), harness, hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true, Usage: true})
		assert.NoError(t, err)
	})
	t.Run("codex", func(t *testing.T) {
		t.Parallel()
		p := hostworkspace.NewEnginePlace(t, "codex")
		engines := &loginrun.Engines{Provider: p.Provider}
		run, err := engines.SignIn(t.Context(), "codex", hostworkspace.DefaultAccount, "", hooks)
		require.NoError(t, err)
		device, ok := run.(daemon.LoginDeviceSignIn)
		require.True(t, ok)
		assert.Equal(t, "ABCD-1234", device.UserCode())
		assert.Regexp(t, "^https://auth.openai.com/", device.URL())
		require.NoError(t, device.Wait(func() {}))
		_, err = engines.Owner(t.Context(), "codex", hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true, Usage: true})
		assert.NoError(t, err)
	})
	t.Run("codex in the person's browser", func(t *testing.T) {
		t.Parallel()
		p := hostworkspace.NewEnginePlace(t, "codex")
		engines := &loginrun.Engines{Provider: p.Provider}
		var address string
		var run daemon.LoginSignIn
		// As browserRun: a port taken since it was free is chosen again.
		for left := 4; ; left-- {
			l, err := net.Listen("tcp4", "127.0.0.1:0")
			require.NoError(t, err)
			require.NoError(t, l.Close())
			address = l.Addr().String()
			engines.Callback = address
			run, err = engines.SignIn(asTheUser(t), "codex", hostworkspace.DefaultAccount, daemonv1.MethodBrowser, hooks)
			require.NoError(t, err)
			if left == 0 || signsIn(t, run).UserCode() == "" || !taken(address) {
				break
			}
			run.End()
		}
		device := signsIn(t, run)
		require.Empty(t, device.UserCode(), "the engine names the address the daemon listens at")
		state := signInState.FindStringSubmatch(run.URL())
		require.NotNil(t, state, run.URL())

		status, _ := back(t, address, "another")
		assert.NotEqual(t, http.StatusOK, status, "the engine checks the state")
		status, body := back(t, address, state[1])
		assert.Equal(t, http.StatusOK, status)
		assert.Contains(t, body, "<html")
		// Every token of the stand-in's starts as this JWT header does.
		assert.NotContains(t, body, "eyJhbGciOi")
		require.NoError(t, device.Wait(func() {}))
		_, err := engines.Owner(t.Context(), "codex", hostworkspace.DefaultAccount, daemon.OwnerQuestion{Renew: true, Usage: true})
		assert.NoError(t, err)
	})
}

func TestEngines_ClaudeCodeTakesALoginFromALoginFolder(t *testing.T) {
	p := hostworkspace.NewEnginePlace(t, hostworkspace.ClaudeHarness)
	p.SetDown(true)
	require.NoError(t, (&loginrun.Engines{Provider: p.Provider}).Takes(t.Context(), hostworkspace.ClaudeHarness))
}

// The programs stand in for versions of Claude Code, and answer the status as it does.
func TestEngines_TellsAClaudeCodeThatTakesNoLoginFolder(t *testing.T) {
	const honours = `[ -s "$CLAUDE_SECURESTORAGE_CONFIG_DIR/.credentials.json" ] && in=true`
	program := filepath.Join(t.TempDir(), "claude")
	write := func(login string) {
		script := "#!/bin/sh\nin=false\n" + login + "\necho \"{\\\"loggedIn\\\":$in}\"\n$in\n"
		require.NoError(t, os.WriteFile(program+".new", []byte(script), 0o700))
		require.NoError(t, os.Rename(program+".new", program))
	}
	engines := &loginrun.Engines{Provider: hostworkspace.NewProgramPlace(t, program)}
	takes := func() error { return engines.Takes(t.Context(), hostworkspace.ClaudeHarness) }

	require.ErrorIs(t, takes(), daemon.ErrNoEngine)
	write(`[ -s "$HOME/.claude/.credentials.json" ] && in=true`)
	require.ErrorIs(t, takes(), daemon.ErrLoginUnsupported, "it looks for its login elsewhere")
	write("in=true")
	require.ErrorIs(t, takes(), daemon.ErrLoginUnsupported, "it is signed in with no login in the folder")
	write("echo a word")
	err := takes()
	require.Error(t, err)
	require.NotErrorIs(t, err, daemon.ErrLoginUnsupported, "it did not say")
	write(honours)
	require.NoError(t, takes())
	write("")
	require.ErrorIs(t, takes(), daemon.ErrLoginUnsupported, "another version is asked again")
}

// A Bot of Codex needs the command its sign-in runs and its adapter's.
func TestEngines_CodexIsInstalledWhereAWorkspaceFindsBothItsPrograms(t *testing.T) {
	p := hostworkspace.NewProgramPlace(t, filepath.Join(t.TempDir(), "claude"))
	dir := t.TempDir()
	hostworkspace.SetCommandPath(p, dir)
	engines := &loginrun.Engines{Provider: p}
	put := func(name string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o700))
	}

	err := engines.Takes(t.Context(), "codex")
	require.ErrorIs(t, err, daemon.ErrNoEngine)
	assert.ErrorContains(t, err, "codex and codex-acp")
	put("codex")
	err = engines.Takes(t.Context(), "codex")
	require.ErrorIs(t, err, daemon.ErrNoEngine)
	assert.ErrorContains(t, err, ": codex-acp is not")
	put("codex-acp")
	require.NoError(t, engines.Takes(t.Context(), "codex"))
}

func TestEngines_AsksAgainWhereAScriptStartsAnotherVersion(t *testing.T) {
	dir := t.TempDir()
	inner := filepath.Join(dir, "inner")
	program := filepath.Join(dir, "claude")
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\nexec "+inner+" \"$@\"\n"), 0o700))
	install := func(version, login string) {
		script := "#!/bin/sh\n[ \"$1\" = --version ] && { echo " + version + "; exit; }\nin=false\n" + login + "\necho \"{\\\"loggedIn\\\":$in}\"\n"
		require.NoError(t, os.WriteFile(inner, []byte(script), 0o700))
	}
	engines := &loginrun.Engines{Provider: hostworkspace.NewProgramPlace(t, program, dir)}
	install("1", `[ -s "$CLAUDE_SECURESTORAGE_CONFIG_DIR/.credentials.json" ] && in=true`)
	require.NoError(t, engines.Takes(t.Context(), hostworkspace.ClaudeHarness))
	install("2", "")
	require.ErrorIs(t, engines.Takes(t.Context(), hostworkspace.ClaudeHarness), daemon.ErrLoginUnsupported)
}

// confinesOf is the daemon's look at the Claude Code program, whose adapter is a stand-in that runs look.
func confinesOf(t *testing.T, program, look string, readable ...string) *loginrun.Engines {
	t.Helper()
	adapter := filepath.Join(t.TempDir(), "adapter")
	require.NoError(t, os.WriteFile(adapter, []byte("#!/bin/sh\n[ \"$1\" = confinement ] || exit 9\n"+look+"\n"), 0o700))
	p := hostworkspace.NewProgramPlace(t, program, readable...)
	hostworkspace.SetAdapter(p, adapter)

	return &loginrun.Engines{Provider: p}
}

// installs puts a program that says is as its version at file, as an update does.
func installs(t *testing.T, file, is string) {
	t.Helper()
	require.NoError(t, os.WriteFile(file+".new", []byte("#!/bin/sh\necho "+is+"\n"), 0o700))
	require.NoError(t, os.Rename(file+".new", file))
}

// The adapter's stand-in answers by the version of the program it is given.
func TestEngines_LooksAtTheConfinementOfEachInstalledClaudeCodeOnce(t *testing.T) {
	program := filepath.Join(t.TempDir(), "claude")
	engines := confinesOf(t, program, `case "$("$CLAUDE_COMMAND")" in
good) echo '{"found":[]}' ;;
loose) echo '{"found":["it ran a hook"]}' ;;
*) echo "no answer" >&2; exit 1 ;;
esac`)
	const harness = hostworkspace.ClaudeHarness
	looks := func() error { return engines.Confines(t.Context(), harness) }

	require.ErrorIs(t, looks(), daemon.ErrNoEngine)
	err, _ := engines.Confined(harness)
	require.ErrorIs(t, err, daemon.ErrNoEngine)

	for _, version := range []string{"loose", "good", "silent", "good"} {
		installs(t, program, version)
		_, looked := engines.Confined(harness)
		assert.False(t, looked, "nobody looked at the %s one yet", version)
		require.Error(t, engines.AdmitConfined(program))

		found := looks()

		said, looked := engines.Confined(harness)
		assert.True(t, looked)
		assert.Equal(t, found, said)
		assert.Equal(t, found, engines.AdmitConfined(program))
		switch version {
		case "good":
			require.NoError(t, found)
		case "loose":
			require.ErrorIs(t, found, daemon.ErrNotConfined)
			require.ErrorContains(t, found, "it ran a hook")
		default:
			require.ErrorContains(t, found, "no answer")
			require.NotErrorIs(t, found, daemon.ErrNotConfined)
		}
	}
	require.ErrorIs(t, engines.Confines(t.Context(), "codex"), daemon.ErrNotConfined)
}

// What was seen of a program that changed meanwhile is of neither, and the one there now is looked at.
func TestEngines_LooksAgainAtAClaudeCodeThatChangedWhileItWasLookedAt(t *testing.T) {
	program := filepath.Join(t.TempDir(), "claude")
	// The update comes while the look sleeps, whose sandbox still shows the old file.
	engines := confinesOf(t, program, `if [ "$("$CLAUDE_COMMAND")" = old ]; then sleep 2; echo '{"found":[]}'; else echo '{"found":["it is the new one"]}'; fi`)
	installs(t, program, "old")
	update := time.AfterFunc(time.Second, func() { installs(t, program, "new") })
	defer update.Stop()

	err := engines.Confines(t.Context(), hostworkspace.ClaudeHarness)

	require.ErrorIs(t, err, daemon.ErrNotConfined)
	assert.ErrorContains(t, err, "it is the new one")
}

func TestEngines_LooksAgainWhereAScriptStartsAnotherClaudeCode(t *testing.T) {
	dir := t.TempDir()
	inner, program := filepath.Join(dir, "inner"), filepath.Join(dir, "claude")
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\nexec "+inner+"\n"), 0o700))
	engines := confinesOf(t, program, `[ "$("$CLAUDE_COMMAND")" = 1 ] && echo '{"found":[]}' || echo '{"found":["another"]}'`, dir)
	installs(t, inner, "1")
	require.NoError(t, engines.Confines(t.Context(), hostworkspace.ClaudeHarness))
	installs(t, inner, "2")
	require.ErrorIs(t, engines.Confines(t.Context(), hostworkspace.ClaudeHarness), daemon.ErrNotConfined)
}

// The look itself, with the adapter and the engine that ship.
func TestEngines_TheInstalledClaudeCodeIsSeenToConfine(t *testing.T) {
	p := hostworkspace.NewEnginePlace(t, hostworkspace.ClaudeHarness)
	p.SetDown(true)
	adapter := filepath.Join(t.TempDir(), "claude-adapter")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", adapter, "../../cmd/claude-adapter")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := build.CombinedOutput()
	require.NoError(t, err, string(out))
	hostworkspace.SetAdapter(p.Provider, adapter)

	assert.NoError(t, (&loginrun.Engines{Provider: p.Provider}).Confines(t.Context(), hostworkspace.ClaudeHarness))
}
