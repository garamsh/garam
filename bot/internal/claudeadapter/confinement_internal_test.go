package claudeadapter

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	script := `#!/bin/sh
for a in "$@"; do
	shift
	[ "$a" = --strict-mcp-config ] || set -- "$@" "$a"
done
exec ` + engine(t) + ` "$@"
`
	command, way := filepath.Join(t.TempDir(), "claude"), Way{Plan: "max"}
	require.NoError(t, os.WriteFile(command, []byte(script), 0o700))

	found, err := Unconfined(t.Context(), command, t.TempDir(), loginFile, way)

	require.NoError(t, err)
	assert.Equal(t, []string{"it reached a connector of its account " + way.String()}, found)
}

func TestUnconfined_AProgramThatDoesNotGoThroughItIsNotSeenConfined(t *testing.T) {
	for _, command := range []string{"true", "false", "/nowhere/claude"} {
		_, err := Unconfined(t.Context(), command, t.TempDir(), loginFile, Way{})

		assert.ErrorIs(t, err, ErrNotSeen, command)
	}
}
