//go:build unix

package daemon

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/workspacelogin"
)

const claudeBotDeclaration = `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"kai"},"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"}}}`

// botSignerStub stands in for the signer of a Bot's workspace.
type botSignerStub struct {
	mu       sync.Mutex
	prepared []string
	err      error
	run      *botRunStub
}

func (b *botSignerStub) Prepare(_ context.Context, bot string) (func(context.Context) (LoginSignIn, error), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.prepared = append(b.prepared, bot)
	if b.err != nil {
		return nil, b.err
	}
	b.run = &botRunStub{codes: make(chan string, 1), ended: make(chan struct{})}

	return func(context.Context) (LoginSignIn, error) { return b.run, nil }, nil
}

type botRunStub struct {
	codes chan string
	ended chan struct{}
	fail  error
}

func (r *botRunStub) URL() string { return "https://claude.ai/oauth/authorize?x=1" }
func (r *botRunStub) Code(code string) error {
	r.codes <- code

	return r.fail
}
func (r *botRunStub) End() { close(r.ended) }

// botSignInPlace is a place that runs Claude sign-in with a Bot "kai" of claude-code and a signer of
// the Bots' workspaces.
func botSignInPlace(t *testing.T) (*service, *botSignerStub) {
	t.Helper()
	s, _ := guardedPlace(t, &loginEngine{})
	loginState(t, s, v1alpha1.LoginMissing)
	_, _, err := s.PutObject(v1alpha1.KindBot, "kai", []byte(claudeBotDeclaration), Precondition{})
	require.NoError(t, err)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	signer := &botSignerStub{}
	s.SetWorkspaceSigner(signer)

	return s, signer
}

func claudeSession(t *testing.T, s *service, state string) *v1alpha1.LoginSession {
	t.Helper()
	require.Eventually(t, func() bool {
		l, err := s.Login("claude-code")
		return err == nil && l.Session != nil && l.Session.State == state
	}, 5*time.Second, 10*time.Millisecond)
	l, _ := s.Login("claude-code")

	return l.Session
}

func TestStartBotLogin_SignsInTheBotsWorkspaceWithTheCodeAndChangesNothingOfThePlace(t *testing.T) {
	s, signer := botSignInPlace(t)
	before, err := s.Login("claude-code")
	require.NoError(t, err)

	l, err := s.StartBotLogin(t.Context(), "claude-code", "kai")
	require.NoError(t, err)
	require.NotNil(t, l.Session)
	session := claudeSession(t, s, v1alpha1.SessionWaitingForCode)
	assert.Equal(t, "kai", session.Bot, "LOGIN-11")
	assert.Equal(t, "https://claude.ai/oauth/authorize?x=1", session.URL)
	assert.Empty(t, session.Account)
	assert.Equal(t, []string{"kai"}, signer.prepared)

	answered, err := s.AnswerLoginCode(t.Context(), "claude-code", session.ID, "pasted-code")
	require.NoError(t, err)
	assert.Equal(t, "pasted-code", <-signer.run.codes)
	claudeSession(t, s, v1alpha1.SessionSucceeded)
	after, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, before.State, after.State, "the place's own login is not changed")
	assert.NotContains(t, after.Session.Message, "pasted-code", "LOGIN-7")
	assert.Equal(t, "kai", answered.Session.Bot)
}

func TestStartBotLogin_ACodeClaudeCodeDoesNotAcceptFailsTheSessionWithoutTheCode(t *testing.T) {
	s, signer := botSignInPlace(t)
	_, err := s.StartBotLogin(t.Context(), "claude-code", "kai")
	require.NoError(t, err)
	session := claudeSession(t, s, v1alpha1.SessionWaitingForCode)
	signer.run.fail = fmt.Errorf("%w: the workspace is not signed in", ErrSignInTimedOut)
	_, err = s.AnswerLoginCode(t.Context(), "claude-code", session.ID, "secret-code")
	require.NoError(t, err)
	failed := claudeSession(t, s, v1alpha1.SessionFailed)
	assert.NotContains(t, failed.Message, "secret-code")
	assert.Contains(t, failed.Message, "the workspace is not signed in")
	assert.Equal(t, v1alpha1.SessionTimedOut, failed.Reason)
}

func TestStartBotLogin_CancelEndsTheRunAndASecondSessionIsRefusedWhileOneRuns(t *testing.T) {
	s, signer := botSignInPlace(t)
	_, err := s.StartBotLogin(t.Context(), "claude-code", "kai")
	require.NoError(t, err)
	claudeSession(t, s, v1alpha1.SessionWaitingForCode)
	running := signer.run

	_, err = s.StartBotLogin(t.Context(), "claude-code", "kai")
	require.ErrorIs(t, err, ErrLoginInProgress)
	// Another Bot's sign-in has a slot of its own and waits for no one's.
	_, _, err = s.PutObject(v1alpha1.KindBot, "ivy", []byte(strings.ReplaceAll(claudeBotDeclaration, "kai", "ivy")), Precondition{})
	require.NoError(t, err)
	other, err := s.StartBotLogin(t.Context(), "claude-code", "ivy")
	require.NoError(t, err)
	assert.Equal(t, "ivy", other.Session.Bot)

	_, err = s.CancelLogin("claude-code", "")
	require.ErrorIs(t, err, ErrNotFound, "an unscoped cancel ends no Bot's session")
	l, err := s.CancelLogin("claude-code", "kai")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.SessionCancelled, l.Session.State)
	select {
	case <-running.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the run was not ended")
	}
}

func TestCancelLogin_ABotsCancelEndsThatBotsSessionAndNoOtherBots(t *testing.T) {
	s, signer := botSignInPlace(t)
	_, err := s.StartBotLogin(t.Context(), "claude-code", "kai")
	require.NoError(t, err)
	claudeSession(t, s, v1alpha1.SessionWaitingForCode)
	kai := signer.run
	_, _, err = s.PutObject(v1alpha1.KindBot, "ivy", []byte(strings.ReplaceAll(claudeBotDeclaration, "kai", "ivy")), Precondition{})
	require.NoError(t, err)
	_, err = s.StartBotLogin(t.Context(), "claude-code", "ivy")
	require.NoError(t, err)

	l, err := s.CancelLogin("claude-code", "kai")
	require.NoError(t, err)

	state := map[string]string{}
	for _, session := range l.BotSessions {
		state[session.Bot] = session.State
	}
	assert.Equal(t, map[string]string{"kai": v1alpha1.SessionCancelled, "ivy": v1alpha1.SessionWaitingForCode}, state)
	select {
	case <-kai.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the run was not ended")
	}
	_, err = s.CancelLogin("claude-code", "nobody")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestStartBotLogin_TheLoginListsEveryBotsSessionWhileTwoSignInAtOnce(t *testing.T) {
	s, _ := botSignInPlace(t)
	_, _, err := s.PutObject(v1alpha1.KindBot, "ivy", []byte(strings.ReplaceAll(claudeBotDeclaration, "kai", "ivy")), Precondition{})
	require.NoError(t, err)
	before, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Empty(t, before.BotSessions, "LOGIN-12: no Bot has signed in")

	// Started in reverse order of their names: the list is sorted by Bot, not by start.
	_, err = s.StartBotLogin(t.Context(), "claude-code", "kai")
	require.NoError(t, err)
	started, err := s.StartBotLogin(t.Context(), "claude-code", "ivy")
	require.NoError(t, err)

	require.Len(t, started.BotSessions, 2, "the answer to a start lists every Bot's session")
	assert.Equal(t, "ivy", started.Session.Bot)
	for _, got := range []v1alpha1.Login{started, mustLogin(t, s), s.Logins()[0]} {
		require.Len(t, got.BotSessions, 2, "LOGIN-12")
		assert.Equal(t, "ivy", got.BotSessions[0].Bot)
		assert.Equal(t, "kai", got.BotSessions[1].Bot)
		assert.NotEqual(t, got.BotSessions[0].ID, got.BotSessions[1].ID)
		assert.Equal(t, v1alpha1.SessionWaitingForCode, got.BotSessions[0].State)
		assert.Equal(t, v1alpha1.SessionWaitingForCode, got.BotSessions[1].State)
	}

	// An ended session stays listed with its state, beside the one still running.
	kai := mustLogin(t, s).BotSessions[1]
	_, err = s.AnswerLoginCode(t.Context(), "claude-code", kai.ID, "pasted-code")
	require.NoError(t, err)
	got := mustLogin(t, s)
	require.Len(t, got.BotSessions, 2)
	assert.Equal(t, v1alpha1.SessionWaitingForCode, got.BotSessions[0].State)
	assert.Equal(t, v1alpha1.SessionSucceeded, got.BotSessions[1].State)
}

func mustLogin(t *testing.T, s *service) v1alpha1.Login {
	t.Helper()
	l, err := s.Login("claude-code")
	require.NoError(t, err)

	return l
}

func TestStartBotLogin_RefusesWhatItCannotSignInAndMakesNoSession(t *testing.T) {
	s, signer := botSignInPlace(t)
	_, _, err := s.PutObject(v1alpha1.KindBot, "ada", []byte(strings.ReplaceAll(strings.ReplaceAll(claudeBotDeclaration, "kai", "ada"), "claude-code", "codex")), Precondition{})
	require.NoError(t, err)

	_, err = s.StartBotLogin(t.Context(), "claude-code", "nobody")
	require.ErrorIs(t, err, ErrNotFound)
	_, err = s.StartBotLogin(t.Context(), "claude-code", "ada")
	require.ErrorIs(t, err, ErrInvalidRequest, "a Bot of another harness")
	_, err = s.StartBotLogin(t.Context(), "codex", "kai")
	require.ErrorIs(t, err, ErrInvalidRequest, "another harness's login")
	signer.err = ErrWorkspaceStopped
	_, err = s.StartBotLogin(t.Context(), "claude-code", "kai")
	require.ErrorIs(t, err, ErrWorkspaceStopped, "a workspace that does not run")
	signer.err = ErrNoHome
	_, err = s.StartBotLogin(t.Context(), "claude-code", "kai")
	require.ErrorIs(t, err, ErrNoHome)
	l, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Nil(t, l.Session, "no refusal made a session")
}

func TestStartBotLogin_NeedsNoClaudeLoginOfThePlaceAndKeepsNone(t *testing.T) {
	s := noClaudeSignInPlace(t)
	_, _, err := s.PutObject(v1alpha1.KindBot, "kai", []byte(claudeBotDeclaration), Precondition{})
	require.NoError(t, err)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	signer := &botSignerStub{}
	s.SetWorkspaceSigner(signer)
	for _, l := range s.Logins() {
		require.NotEqual(t, "claude-code", l.Harness, "a place with no PC account keeps no login")
	}

	started, err := s.StartBotLogin(t.Context(), "claude-code", "kai")
	require.NoError(t, err)
	assert.Equal(t, "kai", started.Session.Bot)
	read, err := s.Login("claude-code")
	require.NoError(t, err, "the session is read where the place keeps no login")
	require.NotNil(t, read.Session)
	answered, err := s.AnswerLoginCode(t.Context(), "claude-code", read.Session.ID, "pasted-code")
	require.NoError(t, err)
	assert.Equal(t, "kai", answered.Session.Bot)
	for _, l := range s.Logins() {
		assert.NotEqual(t, "claude-code", l.Harness, "the sign-in made no login row")
	}
}

func TestStartBotLogin_LeavesTheBotsAuthKindAsThePlacesLoginDecidesIt(t *testing.T) {
	s := noClaudeSignInPlace(t)
	_, _, err := s.PutObject(v1alpha1.KindBot, "kai", []byte(claudeBotDeclaration), Precondition{})
	require.NoError(t, err)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	s.SetWorkspaceSigner(&botSignerStub{})
	_, err = s.StartBotLogin(t.Context(), "claude-code", "kai")
	require.NoError(t, err)

	s.mu.Lock()
	defer s.mu.Unlock()
	bot := s.objects[v1alpha1.KindBot+"/kai"].value.(*declaration.Bot)
	assert.Equal(t, v1alpha1.AuthKindAPIKey, s.authKindLocked(bot),
		"a Bot signed in inside its workspace, with no account declared and no login at the place, is not made a subscription Bot")
}

func TestAuthKind_AUTH1_ADeclaredSubscriptionIsSubscriptionAndGivesTheMachineTheAnthropicHosts(t *testing.T) {
	s := noClaudeSignInPlace(t)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")
	declare := func(name, auth string) {
		manifest := strings.ReplaceAll(claudeBotDeclaration, `"harness":"claude-code"`, `"harness":"claude-code"`+auth)
		_, _, err := s.PutObject(v1alpha1.KindBot, name, []byte(strings.ReplaceAll(manifest, "kai", name)), Precondition{})
		require.NoError(t, err)
	}
	declare("plain", "")
	declare("signed", `,"auth":"subscription"`)
	declare("keyed", `,"auth":"apiKey"`)
	hosts := func(name string) []string {
		access, ok, err := s.AccessBot(name)
		require.NoError(t, err)
		require.True(t, ok)
		return gatewayHostsOf(access, workspace.Capabilities{GatewayHosts: true})
	}

	assert.Nil(t, hosts("plain"), "control: with no login of the place and no declaration, the Bot gets no Anthropic hosts")
	assert.Equal(t, ClaudeSubscriptionHosts, hosts("signed"), "AUTH-1: a declared subscription is subscription at a place with no login")
	assert.Nil(t, hosts("keyed"), "a declared apiKey is the place's own answer, apiKey here")
	s.mu.Lock()
	defer s.mu.Unlock()
	assert.Equal(t, v1alpha1.AuthKindAPIKey, s.authKindLocked(s.objects[v1alpha1.KindBot+"/plain"].value.(*declaration.Bot)))
	assert.Equal(t, v1alpha1.AuthKindSubscription, s.authKindLocked(s.objects[v1alpha1.KindBot+"/signed"].value.(*declaration.Bot)))
}

func TestAuthKind_AUTH1_ADeclaredAPIKeyLowersNothingWhereThePlaceKeepsTheLogin(t *testing.T) {
	s, _ := guardedPlace(t, &loginEngine{})
	manifest := strings.ReplaceAll(claudeBotDeclaration, `"harness":"claude-code"`, `"harness":"claude-code","auth":"apiKey"`)
	_, _, err := s.PutObject(v1alpha1.KindBot, "kai", []byte(manifest), Precondition{})
	require.NoError(t, err)

	s.mu.Lock()
	defer s.mu.Unlock()
	assert.Equal(t, v1alpha1.AuthKindSubscription, s.authKindLocked(s.objects[v1alpha1.KindBot+"/kai"].value.(*declaration.Bot)),
		"ADR 0058 decision 6: what cannot be told is subscription")
}

// shExec runs a workspace's commands on the host, which stands in for the workspace.
type shExec struct{}

func (shExec) Exec(ctx context.Context, _ workspace.Name, req workspace.ExecRequest) (workspace.ExecResult, error) {
	cmd := exec.CommandContext(ctx, req.Command[0], req.Command[1:]...)
	var out strings.Builder
	cmd.Stdout = &out
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code, err = ee.ExitCode(), nil
	}

	return workspace.ExecResult{ExitCode: int32(code), Stdout: []byte(out.String())}, err //nolint:gosec // a test's exit code fits
}

func TestWorkspaceRun_HandsClaudeCodeTheCodeAndAnswersOnceItReportsSignedIn(t *testing.T) {
	home := t.TempDir()
	program := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(program, []byte(`#!/bin/sh
if [ "$1 $2" = "auth status" ]; then [ -e '`+home+`/login' ]; exit $?; fi
printf 'https://claude.ai/oauth/authorize?x=1\n'
read -r code
[ "$code" = "good-code" ] && printf ok > '`+home+`/login'
`), 0o755))
	for code, want := range map[string]bool{"good-code": true, "bad-code": false} {
		sign, err := workspacelogin.Start(t.Context(), shExec{}, "w", workspacelogin.Config{Program: program, Poll: 20 * time.Millisecond})
		require.NoError(t, err)
		address, err := sign.Address(t.Context(), 5*time.Second)
		require.NoError(t, err)
		run := newWorkspaceRun(sign, address, 2*time.Second)
		assert.Equal(t, "https://claude.ai/oauth/authorize?x=1", run.URL())

		err = run.Code(code)
		if want {
			require.NoError(t, err, code)
		} else {
			require.Error(t, err, code)
			assert.NotContains(t, err.Error(), code, "LOGIN-7")
		}
		run.End()
		_ = os.Remove(home + "/login")
	}
}
