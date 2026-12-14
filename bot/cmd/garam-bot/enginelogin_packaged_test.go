package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// codexAuth is the auth.json of the Codex login of the person sub.
func codexAuth(t *testing.T, sub string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(codexLogin(t, sub), "auth.json"))
	require.NoError(t, err)
	return raw
}

func TestEngineLoginDirOf_TakesTheLastFolderTheUnitPassesAndTheDefaultElse(t *testing.T) {
	env := func(content string) string {
		file := filepath.Join(t.TempDir(), "daemon.env")
		require.NoError(t, os.WriteFile(file, []byte(content), 0o644))
		return file
	}
	cases := map[string]struct{ file, want string }{
		"no settings file": {filepath.Join(t.TempDir(), "missing"), "/default"},
		"only comments":    {env("# --engine-login-dir=/commented\n#DAEMON_EXTRA_FLAGS=--engine-login-dir=/off\n"), "/default"},
		"an extra flag":    {env("DAEMON_EXTRA_FLAGS=\"--workspace-network --engine-login-dir=/var/lib/garam-bot/engines\"\n"), "/var/lib/garam-bot/engines"},
		"a separate value": {env("DAEMON_EXTRA_FLAGS='--engine-login-dir /srv/engines'\n"), "/srv/engines"},
		"the extra flags after the workspace flags": {
			env("DAEMON_EXTRA_FLAGS=--engine-login-dir=/extra\nDAEMON_WORKSPACE_FLAGS=--engine-login-dir=/workspace\n"), "/extra",
		},
		"a later line of a variable": {env("DAEMON_EXTRA_FLAGS=--engine-login-dir=/first\nDAEMON_EXTRA_FLAGS=--workspace-network\n"), "/default"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := engineLoginDirOf(c.file, "/default")
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

func TestImportPackaged_CopiesTheLoginOnTheStandardInputAndGivesItToTheDaemon(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state", "engines")
	var owned []string
	target := packagedTarget{
		envFile:    filepath.Join(t.TempDir(), "missing"),
		defaultDir: dir,
		own: func(path string) error {
			owned = append(owned, path)
			return nil
		},
	}
	cmd := newEngineLoginCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetIn(bytes.NewReader(codexAuth(t, "owner")))

	require.NoError(t, importPackaged(cmd, "codex", target))

	_, account, err := hostworkspace.ReadLogin("codex", dir)
	require.NoError(t, err)
	assert.Equal(t, "https://auth.example|owner", account)
	assert.Contains(t, owned, dir, "the folder it made is the daemon's")
	assert.Contains(t, owned, filepath.Join(dir, "codex"))
	assert.Contains(t, owned, filepath.Join(dir, "codex", "auth.json"))
	assert.NotContains(t, out.String(), "secret-owner")
	info, err := os.Stat(filepath.Join(dir, "codex", "auth.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	// A folder that is there keeps its owner; the login in it is replaced.
	owned = nil
	cmd.SetIn(bytes.NewReader(codexAuth(t, "second")))
	require.NoError(t, importPackaged(cmd, "codex", target))
	assert.NotContains(t, owned, dir)
	_, account, err = hostworkspace.ReadLogin("codex", dir)
	require.NoError(t, err)
	assert.Equal(t, "https://auth.example|second", account)
}

func TestImportPackaged_RefusesWhatIsNoLoginOfAKnownEngine(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "engines")
	target := packagedTarget{envFile: filepath.Join(t.TempDir(), "missing"), defaultDir: dir, own: func(string) error { return nil }}
	cases := map[string]struct{ harness, input, want string }{
		"an engine with no login": {"antigravity", "{}", "no known engine login"},
		"nothing":                 {"codex", "", "holds no login"},
		"no id token":             {"codex", `{"tokens":{}}`, "no login of the engine's"},
		"too much":                {"codex", strings.Repeat("x", maxImportedLogin+1), "too large"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cmd := newEngineLoginCommand()
			cmd.SetIn(strings.NewReader(c.input))
			err := importPackaged(cmd, c.harness, target)
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
			_, err = os.Lstat(filepath.Join(dir, c.harness))
			assert.True(t, os.IsNotExist(err), "nothing is written")
		})
	}
}

func TestEngineLoginImport_RunByPkexecTakesNoFlag(t *testing.T) {
	t.Setenv(pkexecUIDEnv, "1000")
	for _, args := range [][]string{
		{"import", "codex", "--dir", t.TempDir()},
		{"import", "codex", "--from", t.TempDir()},
		{"import", "opencode", "--as-account"},
	} {
		cmd := newEngineLoginCommand()
		cmd.SetArgs(args)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		err := cmd.Execute()
		require.Error(t, err, args)
		assert.Contains(t, err.Error(), "takes no flag")
	}
}

func TestEngineLoginImport_OutsidePkexecNeedsTheFolder(t *testing.T) {
	t.Setenv(pkexecUIDEnv, "")
	cmd := newEngineLoginCommand()
	cmd.SetArgs([]string{"import", "codex", "--from", codexLogin(t, "owner")})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"dir" not set`)
}
