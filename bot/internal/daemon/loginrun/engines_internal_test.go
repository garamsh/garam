package loginrun

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon"
)

// The lines are those of Claude Code 2.1.354. TestEngines_AGuardedLoginThatIsNotTheOwnersRunsNothing
// (pkg/hostworkspace) meets them as the engine writes them, where GARAM_BOT_CLAUDE names it.
func TestClaudeRefused_IsTheProvidersRefusalAlone(t *testing.T) {
	for line, refused := range map[string]bool{
		"2026-12-22T21:28:04.056Z [ERROR] Failed to fetch oauth profile from OAuth token: [REDACTED] Request failed with status code 401": true,
		"2026-12-22T21:28:05.841Z [ERROR] OAuth refresh failed (expected): Request failed with status code 400":                           true,
		"2026-12-22T21:28:05.841Z [ERROR] OAuth refresh failed (expected): Request failed with status code 401":                           true,
		"2026-12-22T21:28:04.056Z [ERROR] Failed to fetch oauth profile from OAuth token: [REDACTED] Request failed with status code 503": false,
		"2026-12-22T21:28:05.841Z [ERROR] OAuth refresh failed (expected): Request failed with status code 500":                           false,
		"2026-12-22T21:28:04.056Z [ERROR] Failed to fetch oauth profile from OAuth token: [REDACTED] connect ECONNREFUSED 127.0.0.1:443":  false,
		"2026-12-22T21:28:04.056Z [ERROR] a request of something else failed with status code 401":                                        false,
	} {
		assert.Equal(t, refused, claudeRefused.MatchString("before\n"+line+"\nafter\n"), line)
	}
}

// An engine whose settings a Bot wrote may write without end.
func TestClaudeAnswer_KeepsABoundedPartOfWhatTheEngineWrites(t *testing.T) {
	const refused = "[ERROR] OAuth refresh failed (expected): Request failed with status code 401\n"
	flood := strings.Repeat("a line of the log\n", maxAnswer/16)
	ask := func(before, after string) error {
		_, err := claudeAnswer(func(stdout, stderr io.Writer) error {
			_, err := fmt.Fprintf(stdout, `{"loggedIn":true,"authMethod":"claude.ai"}%s`, before)
			if err != nil {
				return err
			}
			_, err = io.WriteString(stderr, before+refused+after)
			return err
		})
		return err
	}
	assert.ErrorIs(t, ask("", flood), daemon.ErrSignedOut, "what it wrote first is read")
	assert.ErrorIs(t, ask("\n", ""), daemon.ErrSignedOut)
	assert.ErrorIs(t, ask(strings.Repeat("\n", maxAnswer), ""), errUnnamed, "and nothing past the bound is kept")
}

func TestClaudeAnswer_KeepsAnOwnerThatWasNamedBeforeTheRunWasCutShort(t *testing.T) {
	cut := errors.New("cut short")
	ask := func(answer string) (daemon.LoginOwner, error) {
		return claudeAnswer(func(stdout, _ io.Writer) error {
			_, err := io.WriteString(stdout, answer)
			return errors.Join(cut, err)
		})
	}
	of, err := ask(`{"loggedIn":true,"authMethod":"claude.ai","email":"sam@example.com","orgId":"org"}`)
	require.NoError(t, err)
	assert.Equal(t, daemon.LoginOwner{ID: "sam@example.com\x00org", Email: "sam@example.com", Plan: daemon.LoginShared}, of)
	for _, answer := range []string{"", `{"loggedIn":true,"authMethod":"claude.ai"`, `{"loggedIn":true,"authMethod":"claude.ai"}`, `{"loggedIn":false}`} {
		_, err := ask(answer)
		assert.ErrorIs(t, err, cut, answer)
	}
}

func TestClaudeAnswer_TakesAPlanForPersonalWhereItIsKnownToBe_OBJ11(t *testing.T) {
	for plan, want := range map[string]daemon.LoginPlan{
		`"max"`: daemon.LoginPersonal, `"pro"`: daemon.LoginPersonal,
		`"team"`: daemon.LoginShared, `"enterprise"`: daemon.LoginShared, `"Max"`: daemon.LoginShared,
		`"a later one"`: daemon.LoginShared, `""`: daemon.LoginShared, "null": daemon.LoginShared,
	} {
		of, err := claudeAnswer(func(stdout, _ io.Writer) error {
			_, err := io.WriteString(stdout, `{"loggedIn":true,"authMethod":"claude.ai","email":"sam@example.com","orgId":"org","subscriptionType":`+plan+`}`)
			return err
		})
		require.NoError(t, err)
		assert.Equal(t, want, of.Plan, plan)
	}
}

// The lines are those of Claude Code 2.1.354.
func TestCodeAgain_IsWhatIsSaidOfTheCodeAlone(t *testing.T) {
	for line, refused := range map[string]bool{
		"Paste code here if prompted > That doesn't look like the full code. Copy all of it, including the # in the middle.":                                                                          true,
		"Paste code here if prompted > Couldn't log in: That code wasn't accepted. It may be incomplete, expired, already used, or from an earlier sign-in attempt. Sign in again to get a new code.": true,
		"Paste code here if prompted > ":                      false,
		"Couldn't log in: connect ECONNREFUSED 127.0.0.1:443": false,
	} {
		assert.Equal(t, refused, codeAgain.MatchString(line), line)
	}
}

// A login the engine left waits for what goes on on the account's, which is none of the engine's time.
func TestEngineSignIn_WaitsForThePlaceApartFromTheEngine(t *testing.T) {
	signIn := func() (run *engineSignIn, ended chan struct{}) {
		run = &engineSignIn{left: make(chan struct{}), done: make(chan struct{})}
		ended = make(chan struct{})
		end := sync.OnceFunc(func() { close(ended); run.err = errors.New("ended"); close(run.done) })
		run.cancel = end
		return run, ended
	}
	run, _ := signIn()
	close(run.left)
	time.AfterFunc(50*time.Millisecond, func() { close(run.done) })
	assert.NoError(t, run.wait(time.Millisecond, time.Minute), "the engine was in time")

	run, ended := signIn()
	assert.ErrorIs(t, run.wait(time.Millisecond, time.Minute), daemon.ErrSignInTimedOut)
	<-ended

	run, ended = signIn()
	close(run.left)
	assert.ErrorIs(t, run.wait(time.Minute, time.Millisecond), daemon.ErrSignInTimedOut)
	<-ended
}
