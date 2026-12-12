package acpadapter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// A stand-in opencode that records each call's arguments, one line a call.
func recordingOpencode(t *testing.T, fail string) (bin, log string) {
	t.Helper()
	bin, log = t.TempDir(), filepath.Join(t.TempDir(), "calls")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\ncase \"$*\" in *'" + fail + "'*) [ -n '" + fail + "' ] && exit 1;; esac\nexit 0\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "opencode"), []byte(script), 0o755)) //nolint:gosec // a test's stand-in
	return bin, log
}

func TestPrepareOpencodeLogin_RemovesEachSeededCredentialThenImportsTheFile(t *testing.T) {
	bin, log := recordingOpencode(t, "")
	home := t.TempDir()
	file := filepath.Join(home, opencodeLogin)
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
	require.NoError(t, os.WriteFile(file, []byte(`[{"id":"c1","integrationID":"openai"},{"id":"c2","integrationID":"openai"}]`), 0o600))
	require.NoError(t, prepareOpencodeLogin([]string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}))
	calls, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Equal(t, "auth logout openai c1 --standalone\nauth logout openai c2 --standalone\nauth import "+file+" --standalone\n", string(calls))
}

func TestPrepareOpencodeLogin_AHomeWithNoSeededLoginRunsNothing(t *testing.T) {
	bin, log := recordingOpencode(t, "")
	require.NoError(t, prepareOpencodeLogin([]string{"HOME=" + t.TempDir(), "PATH=" + bin + ":/usr/bin:/bin"}))
	assert.NoFileExists(t, log)
}

func TestPrepareOpencodeLogin_RefusesAFileThatIsNoExportAndAFailedImport(t *testing.T) {
	bin, _ := recordingOpencode(t, "auth import")
	home := t.TempDir()
	file := filepath.Join(home, opencodeLogin)
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
	env := []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
	require.NoError(t, os.WriteFile(file, []byte(`{"openai":{"type":"oauth","access":"secret"}}`), 0o600))
	err := prepareOpencodeLogin(env)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret")
	require.NoError(t, os.WriteFile(file, []byte(`[{"id":"c1","integrationID":"openai"}]`), 0o600))
	require.ErrorContains(t, prepareOpencodeLogin(env), "did not take")
}

func TestProfiles_ConfigFolderIsTheOneTheGatewayPointsTheAgentAt(t *testing.T) {
	home := t.TempDir()
	for name, variable := range map[string]string{"codex": "CODEX_HOME", "opencode": "OPENCODE_CONFIG_DIR"} {
		profile := Profiles[name]
		require.NotNil(t, profile.ConfigDir, name)
		env, err := profile.Gateway(home, "https://gateway.invalid", "openai/gpt")
		require.NoError(t, err, name)
		assert.Contains(t, env, variable+"="+profile.ConfigDir(home), name)
		assert.NotEmpty(t, v1alpha1.HomeConfigRoots[profile.Harness], "%s names roots for its harness", name)
	}
	assert.Nil(t, Profiles["antigravity"].ConfigDir, "antigravity names no folder, so it refuses config files")
}
