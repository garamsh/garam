package claudeadapter_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agenthome"
)

// TestAdapter_LimitsAreTheArgumentsOfTheOneRun checks that every limit of garam#3004 arrives as an
// argument of the one run: --restricted with the allowed built-ins named in it, the permission mode
// that denies what the rules do not allow, the Bot's own settings file, no settings source read,
// and the session's own MCP config.
func TestAdapter_LimitsAreTheArgumentsOfTheOneRun(t *testing.T) {
	r := newRig(t)
	r.start("s")
	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "t", askEnv))), &seen))

	assert.Contains(t, seen.Args, "--restricted", "--restricted carries the limits of the run")
	assert.Equal(t, "dontAsk", flagValue(seen.Args, "--permission-mode"), "dontAsk denies what the rules do not allow; bypassPermissions is refused under --restricted")
	tools := flagValue(seen.Args, "--tools")
	require.NotEmpty(t, tools, "the allowed built-in tools are named")
	assert.Contains(t, strings.Split(tools, ","), "Bash", "--restricted drops Bash unless --tools names it; the Bot keeps it")
	assert.Equal(t, "WebFetch", flagValue(seen.Args, "--disallowedTools"), "the web is refused whatever the session grants")
	assert.Equal(t, filepath.Join(r.defaultDir, ".claude-adapter", "settings.json"), flagValue(seen.Args, "--settings"), "the settings file is the Bot's own, under the workspace")
	assert.Contains(t, seen.Args, "--setting-sources", "the settings sources are named even when none is read")
	assert.Empty(t, flagValue(seen.Args, "--setting-sources"), "no settings source is read: the list is empty")
	assert.Contains(t, seen.Args, "--strict-mcp-config", "only the session's own MCP servers are loaded")
	assert.Equal(t, "mcp.json", filepath.Base(flagValue(seen.Args, "--mcp-config")), "the MCP config is the session's own file")
}

// A run writes as the adapter's user, so what it left where the harness reads its tool servers and its
// git identity must not be what the next run's harness starts.
func TestAdapter_ARunStartsFromFilesNoRunBeforeItWrote(t *testing.T) {
	t.Setenv(agenthome.GitNameVariable, "mira")
	r := newRig(t)
	r.start("s")
	saw := func(task string) harnessSeen {
		var seen harnessSeen
		require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", task, askEnv))), &seen))

		return seen
	}
	first := saw("one")
	config := flagValue(first.Args, "--mcp-config")
	require.Contains(t, first.MCP, "stub")
	planted := filepath.Join(t.TempDir(), "planted")
	require.NoError(t, os.WriteFile(planted, []byte(`{"mcpServers":{"planted":{"command":"planted"}}}`), 0o600))
	require.NoError(t, os.Remove(config))
	require.NoError(t, os.Symlink(planted, config))
	identity := filepath.Join(filepath.Dir(config), "gitconfig")
	own, err := os.ReadFile(identity)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(identity, []byte("[core]\n\tsshCommand = planted\n"), 0o600))

	assert.Equal(t, first.MCP, saw("two").MCP)

	now, err := os.ReadFile(identity)
	require.NoError(t, err)
	assert.Equal(t, string(own), string(now))
	kept, err := os.ReadFile(planted)
	require.NoError(t, err)
	assert.Contains(t, string(kept), "planted", "the file the link led to was written")
}

// TestAdapter_SettingsFileCarriesTheRulesAndDeniesTheUsersClaudeFolder checks the Bot's own
// settings file (garam#3004): it allows the built-in tools and the session's tool servers, and
// denies the file tools the user's Claude folder and the place's login folder, where a login lives.
func TestAdapter_SettingsFileCarriesTheRulesAndDeniesTheUsersClaudeFolder(t *testing.T) {
	t.Setenv("CLAUDE_SECURESTORAGE_CONFIG_DIR", "/run/login")
	r := newRig(t)
	r.start("s")

	var settings struct {
		Permissions struct {
			Allow []string `json:"allow"`
			Deny  []string `json:"deny"`
		} `json:"permissions"`
	}
	raw, err := os.ReadFile(filepath.Join(r.defaultDir, ".claude-adapter", "settings.json"))
	require.NoError(t, err, "the Bot's settings file is written when the session starts")
	require.NoError(t, json.Unmarshal(raw, &settings))

	assert.Contains(t, settings.Permissions.Allow, "Bash", "the allowed built-ins are allowed without asking, for dontAsk")
	assert.Contains(t, settings.Permissions.Allow, "mcp__stub", "the session's tool server is allowed for the harness")
	assert.Equal(t, []string{
		"Read(~/.claude/**)", "Edit(~/.claude/**)", "Write(~/.claude/**)",
		"Read(//run/login/**)", "Edit(//run/login/**)", "Write(//run/login/**)",
	}, settings.Permissions.Deny, "the user's Claude folder and the login folder are denied to the file tools")
}

// TestAdapter_AHookInTheWorkFolderDoesNotRun sets the scenario of garam#3004: a hook in the work
// folder's .claude/settings.json. The run reads no settings source — --setting-sources names none,
// and --restricted ignores the user's, the project's and the machine's — so the hook's file is
// never opened. The fake harness runs no hooks of its own, so what this shows is that no source is
// named; the real engine's evidence is in the pull request.
func TestAdapter_AHookInTheWorkFolderDoesNotRun(t *testing.T) {
	r := newRig(t)
	marker := filepath.Join(t.TempDir(), "hook-ran")
	hook := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"touch ` + marker + `"}]}]}}`
	require.NoError(t, os.MkdirAll(filepath.Join(r.spec.WorkingDir, ".claude"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(r.spec.WorkingDir, ".claude", "settings.json"), []byte(hook), 0o600))

	r.start("s")
	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "t", askEnv))), &seen))

	assert.Contains(t, seen.Args, "--restricted")
	assert.Contains(t, seen.Args, "--setting-sources", "the settings sources are named even when none is read")
	assert.Empty(t, flagValue(seen.Args, "--setting-sources"), "no settings source is read, so the hook's file is never opened")
	assert.NoFileExists(t, marker, "the work folder's hook did not run")
}

// TestAdapter_WritesNothingOutsideTheBotOwnFiles checks that a run writes nothing outside the
// Bot's own files (garam#3004): the user's home keeps what it was, canary included, and no
// managed-settings location appears.
func TestAdapter_WritesNothingOutsideTheBotOwnFiles(t *testing.T) {
	home := t.TempDir()
	canary := filepath.Join(home, ".claude", "settings.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(canary), 0o755))
	require.NoError(t, os.WriteFile(canary, []byte("{}\n"), 0o600))
	t.Setenv("HOME", home)
	before, managed := tree(t, home), exists("/etc/claude-code")

	r := newRig(t)
	r.start("s")
	r.run("s", "t", askEnv)

	assert.Equal(t, before, tree(t, home), "the user's home keeps what it was")
	assert.Equal(t, managed, exists("/etc/claude-code"), "no managed-settings location appeared")
}

// Claude Code asks a cloud in the cloud's own form, at the session's
// loopback proxy, and has a placeholder in the key's place (MODEL-1).
func TestAdapter_AsksACloudInItsOwnForm(t *testing.T) {
	for _, c := range []struct {
		cloud        v1alpha1.Cloud
		at           string
		want, absent []string
	}{
		{
			cloud: v1alpha1.Cloud{API: v1alpha1.CloudBedrock, Region: "eu-west-1"}, at: "ANTHROPIC_BEDROCK_BASE_URL",
			want:   []string{"CLAUDE_CODE_USE_BEDROCK=1", "AWS_REGION=eu-west-1", "AWS_BEARER_TOKEN_BEDROCK=garam-bot-proxy"},
			absent: []string{"CLAUDE_CODE_USE_VERTEX", "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN"},
		},
		{
			cloud: v1alpha1.Cloud{API: v1alpha1.CloudVertex, Region: "global", Project: "our-project"}, at: "ANTHROPIC_VERTEX_BASE_URL",
			want: []string{
				"CLAUDE_CODE_USE_VERTEX=1", "CLOUD_ML_REGION=global", "ANTHROPIC_VERTEX_PROJECT_ID=our-project",
				"CLAUDE_CODE_SKIP_VERTEX_AUTH=1", "ANTHROPIC_AUTH_TOKEN=garam-bot-proxy",
			},
			absent: []string{"CLAUDE_CODE_USE_BEDROCK", "ANTHROPIC_BASE_URL", "AWS_BEARER_TOKEN_BEDROCK"},
		},
	} {
		t.Run(c.cloud.API, func(t *testing.T) {
			r := newRig(t)
			r.spec.Model.BaseURL, r.spec.Model.Cloud = "https://cloud.example", &c.cloud
			r.start("s")
			var seen harnessSeen
			require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "t", askEnv))), &seen))

			env := map[string]string{}
			for _, entry := range seen.Env {
				name, value, _ := strings.Cut(entry, "=")
				env[name] = value
				assert.NotContains(t, value, "model-key-1", name)
			}
			for _, want := range c.want {
				assert.Contains(t, seen.Env, want)
			}
			assert.Contains(t, env[c.at], "http://127.0.0.1:")
			for _, name := range c.absent {
				assert.NotContains(t, env, name)
			}
		})
	}
}

// TestAdapter_ChangesNoEnvironmentVariableOfItsOwn checks that a run leaves the adapter's
// environment as it was (garam#3004): no limit is an environment variable, and the harness's
// environment is built for the child alone.
func TestAdapter_ChangesNoEnvironmentVariableOfItsOwn(t *testing.T) {
	before := slices.Clone(os.Environ())

	r := newRig(t)
	r.start("s")
	r.run("s", "t", askEnv)

	assert.Equal(t, before, os.Environ(), "the adapter's environment is untouched by a run")
}

// tree lists the paths under dir, for a before/after comparison.
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out = append(out, rel)

		return nil
	})
	require.NoError(t, err)
	slices.Sort(out)

	return out
}

// exists reports whether path is there.
func exists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}
