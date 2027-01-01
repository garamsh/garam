package acpadapter

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/engineprograms"
	"github.com/garamsh/garam/bot/internal/engines"
)

// TestCodexFetched holds that in a sandbox naming a fetched Codex, codex-acp runs under the fetched Node,
// is named that Codex, and the fenced starter is made from it; and that no other profile is changed.
func TestCodexFetched(t *testing.T) {
	t.Setenv(engineprograms.CodexVariable, "/e/codex")
	t.Setenv(engineprograms.CodexACPRunnerVariable, "/e/node")
	t.Setenv(engineprograms.CodexACPScriptVariable, "/e/codex-acp.mjs")

	assert.Equal(t, []string{"/e/node", "/e/codex-acp.mjs"}, codex.command())
	s := &session{cfg: Config{Profile: codex}}
	assert.Contains(t, s.agentEnv(nil, nil), "CODEX_PATH=/e/codex")
	env := s.agentEnv(nil, []string{"CODEX_PATH=/h/codex-fenced"})
	assert.Less(t, slices.Index(env, "CODEX_PATH=/e/codex"), slices.Index(env, "CODEX_PATH=/h/codex-fenced"))
	// A task's own does not name another Codex: the last of a name is the one a process is given.
	env = s.agentEnv(map[string]string{"CODEX_PATH": "/w/codex"}, nil)
	assert.Less(t, slices.Index(env, "CODEX_PATH=/w/codex"), slices.Index(env, "CODEX_PATH=/e/codex"))
	program, err := codexProgram()
	require.NoError(t, err)
	assert.Equal(t, "/e/codex", program)

	assert.Equal(t, opencode.Command, opencode.command())
	assert.Empty(t, opencode.fetchedEnv())
}

// TestCodexFetched_NamesItsCodexWhenAskedItsVersion holds that the agent asked for its version is named
// the fetched Codex too, without which it does not start.
func TestCodexFetched_NamesItsCodexWhenAskedItsVersion(t *testing.T) {
	// In the place of Node: it answers initialize with the Codex it was named as its version.
	runner := filepath.Join(t.TempDir(), "node")
	require.NoError(t, os.WriteFile(runner, []byte(`#!/bin/sh
read -r line
id=$(printf '%s' "$line" | sed 's/.*"id":\([0-9]*\).*/\1/')
printf '{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":1,"agentInfo":{"name":"a","version":"%s"}}}\n' "$id" "$CODEX_PATH"
cat >/dev/null
`), 0o700)) //nolint:gosec // the test runs it
	t.Setenv(engineprograms.CodexVariable, "/e/codex")
	t.Setenv(engineprograms.CodexACPRunnerVariable, runner)
	t.Setenv(engineprograms.CodexACPScriptVariable, "/e/codex-acp.mjs")
	t.Setenv("CODEX_PATH", "")

	assert.Equal(t, "/e/codex", Version(t.Context(), codex))
}

func TestCodexAsInstalled(t *testing.T) {
	t.Setenv(engineprograms.CodexVariable, "")
	t.Setenv(engineprograms.CodexACPScriptVariable, "")

	assert.Equal(t, []string{"codex-acp"}, codex.command())
	assert.Empty(t, codex.fetchedEnv())
}

// TestCodexListed holds the Codex the daemon fetches to one no older than the one codexOverrides were
// checked with, which a fetched Codex is not asked at its start.
func TestCodexListed(t *testing.T) {
	list, err := engines.Embedded()
	require.NoError(t, err)
	i := slices.IndexFunc(list.Engines, func(e engines.Engine) bool { return e.Name == "codex" })
	require.GreaterOrEqual(t, i, 0)
	var version []int
	for _, part := range strings.Split(list.Engines[i].Version, ".") {
		n, err := strconv.Atoi(part)
		require.NoError(t, err)
		version = append(version, n)
	}
	assert.GreaterOrEqual(t, slices.Compare(version, codexChecked), 0, "%s", list.Engines[i].Version)
}
