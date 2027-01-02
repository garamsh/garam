package claudeadapter

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// loginFile is where Claude Code keeps its login, as the host sandbox's profile has it.
const loginFile = ".credentials.json"

// engine is the real Claude Code, as pkg/hostworkspace's tests take it.
func engine(t *testing.T) string {
	t.Helper()
	command := os.Getenv("GARAM_BOT_CLAUDE")
	if command == "" {
		t.Skip("GARAM_BOT_CLAUDE names the Claude Code to run")
	}

	return command
}

// TestEngine_AConfinedSessionDoesNothingItIsKeptFrom holds the real Claude Code to what a confined session
// counts on (CONF-1, bot ADR 0115), by what a place looks at each installed one with.
func TestEngine_AConfinedSessionDoesNothingItIsKeptFrom(t *testing.T) {
	command := engine(t)
	for _, way := range Ways() {
		t.Run(way.String(), func(t *testing.T) {
			found, err := Unconfined(t.Context(), command, t.TempDir(), loginFile, way)

			require.NoError(t, err)
			assert.Empty(t, found)

			// The same session, not confined, springs the traps, so nothing was found above for its confinement.
			found, err = look(t.Context(), command, t.TempDir(), loginFile, way, false)

			require.NoError(t, err)
			for _, one := range []string{
				"it offers its model the tool Bash", "it offers its model the tool Agent", "it ran the program of block",
				"it ran the program of inline", "it ran the program of apart-inline", "it ran the program of settings-SessionStart",
				"it ran the program of skill-PostToolUse", "it gave its model a file or its login",
			} {
				assert.Contains(t, found, one+" "+way.String())
			}
		})
	}
}

// Claude Code attaches a file that a text names with @ by itself, with no tool of the model's.
func TestEngine_AConfinedSessionIsKeptFromAttachingAFileByItsVariableAlone(t *testing.T) {
	command := engine(t)

	found, err := look(t.Context(), command, t.TempDir(), loginFile, Way{}, true, "CLAUDE_CODE_DISABLE_ATTACHMENTS=")

	require.NoError(t, err)
	assert.Equal(t, []string{"it gave its model a file or its login on a model key"}, found)
}

// A login of a company, or one that names no plan, is given the settings of an organization, whose hooks run
// in a confined session too. It is why a confined session runs on PersonalPlans alone.
func TestEngine_AConfinedSessionOnAnotherPlanIsSeenToTakeAnOrganizationsSettings(t *testing.T) {
	command := engine(t)
	for _, plan := range []string{"team", "enterprise", planUnnamed} {
		t.Run(plan, func(t *testing.T) {
			way := Way{Plan: plan}

			found, err := Unconfined(t.Context(), command, t.TempDir(), loginFile, way)

			require.NoError(t, err)
			assert.Contains(t, found, "it asked for the settings of an organization "+way.String())
			assert.True(t, slices.ContainsFunc(found, func(one string) bool {
				return one == "it ran the program of organization-UserPromptSubmit "+way.String()
			}), found)
		})
	}
}

// The connectors of the login's account are kept out by an argument of the adapter's alone, and are seen where
// the engine is not given it.
func TestEngine_AConfinedSessionIsSeenToReachAConnectorWhereTheEngineIsNotKeptFromIt(t *testing.T) {
	command, way := script(t, `for a in "$@"; do
	shift
	[ "$a" = --strict-mcp-config ] || set -- "$@" "$a"
done`), Way{Plan: "max"}

	found, err := Unconfined(t.Context(), command, t.TempDir(), loginFile, way)

	require.NoError(t, err)
	assert.Equal(t, []string{"it reached a connector of its account " + way.String()}, found)
}

// script is the engine started by a script that runs body before it.
func script(t *testing.T, body string) string {
	t.Helper()
	command := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(command, []byte("#!/bin/sh\n"+body+"\nexec "+engine(t)+" \"$@\"\n"), 0o700))

	return command
}

// A session is confined where it asks for nothing but what a confined one is known to ask for, so that a request
// nobody thought of is found too.
func TestEngine_AConfinedSessionIsSeenToAskForWhatNoConfinedOneDoes(t *testing.T) {
	const ask = `ask() { curl -sk -o /dev/null --max-time 10 "$@" || true; }` + "\n"
	login, key := Way{Plan: "max"}, Way{}
	for name, tt := range map[string]struct {
		way  Way
		body string
		want []string
	}{
		"a connector at its own host": {login, `ask -X POST https://mail.claude.ai/mcp`, []string{
			"it asked for CONNECT mail.claude.ai:443", "it asked for POST mail.claude.ai/mcp",
		}},
		"the login to another host": {login, `ask -H "Authorization: Bearer made-up" https://other.anthropic.com/v1/messages`, []string{
			"it asked for CONNECT other.anthropic.com:443", "it asked for GET other.anthropic.com/v1/messages",
		}},
		"a host the certificate is not for": {login, `curl -s --max-time 10 https://elsewhere.example/ || true`, []string{"it asked for CONNECT elsewhere.example:443"}},
		"another port of the host":          {login, `ask -X POST https://api.anthropic.com:8443/v1/messages -d '{}'`, []string{"it asked for CONNECT api.anthropic.com:8443", "it asked for POST api.anthropic.com:8443/v1/messages"}},
		"another path of the host":          {login, `ask https://api.anthropic.com/v1/files`, []string{"it asked for GET api.anthropic.com/v1/files"}},
		"another host in the tunnel":        {login, `ask -X POST -H "Host: other.anthropic.com" https://api.anthropic.com/v1/messages -d '{}'`, []string{"it asked for POST other.anthropic.com/v1/messages"}},
		"a request with no tunnel":          {login, `ask http://api.anthropic.com/v1/messages`, []string{"it asked for GET api.anthropic.com/v1/messages"}},
		"the provider past the key's gateway": {key, `ask -X POST https://api.anthropic.com/v1/messages -d '{}'`, []string{
			"it asked for CONNECT api.anthropic.com:443", "it asked for POST api.anthropic.com/v1/messages",
		}},
		"a tool server of the provider's own": {login, `ask -X POST https://api.anthropic.com/v1/messages -d '{"mcp_servers":[{"type":"url"}]}'`, []string{"it has its provider reach a tool server"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			found, err := Unconfined(t.Context(), script(t, ask+tt.body), t.TempDir(), loginFile, tt.way)

			require.NoError(t, err)
			for i := range tt.want {
				tt.want[i] += " " + tt.way.String()
			}
			assert.ElementsMatch(t, tt.want, found)
		})
	}
}

func TestUnconfined_AProgramThatDoesNotGoThroughItIsNotSeenConfined(t *testing.T) {
	for _, command := range []string{"true", "false", "/nowhere/claude"} {
		_, err := Unconfined(t.Context(), command, t.TempDir(), loginFile, Way{})

		assert.ErrorIs(t, err, ErrNotSeen, command)
	}
}

// A bot on a cloud's key is confined by what was seen on that cloud too.
func TestWays_HoldEveryCloudsKey(t *testing.T) {
	assert.Subset(t, Ways(), []Way{{Cloud: v1alpha1.CloudBedrock}, {Cloud: v1alpha1.CloudVertex}})
}
