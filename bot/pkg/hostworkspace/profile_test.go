package hostworkspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

func TestConfigMounts_KeepsWhatExistsReadOnlyAndWhatIsMissingFromBeingMade(t *testing.T) {
	host, empty := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(host, "settings.json"), []byte("{}"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(host, "work.config.toml"), nil, 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(host, "skills"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(host, ".credentials.json"), nil, 0o600))

	binds, placeholders, err := configMounts(host, "/t", []string{"settings.json", "*.config.toml", "skills/", "hooks/", "CLAUDE.md", "*.yaml"}, empty, true)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"--ro-bind", filepath.Join(host, "settings.json"), "/t/settings.json",
		"--ro-bind", filepath.Join(host, "work.config.toml"), "/t/work.config.toml",
		"--ro-bind", filepath.Join(host, "skills"), "/t/skills",
		"--ro-bind", filepath.Join(empty, "dir"), "/t/hooks",
		"--ro-bind", filepath.Join(empty, "file"), "/t/CLAUDE.md",
	}, binds, "a pattern keeps what matches when the sandbox starts, and the login itself stays writable")
	assert.Equal(t, []string{filepath.Join(host, "hooks"), filepath.Join(host, "CLAUDE.md")}, placeholders)

	binds, placeholders, err = configMounts(host, "/t", []string{"hooks/"}, empty, false)
	require.NoError(t, err)
	assert.Empty(t, binds)
	assert.Empty(t, placeholders)
}

func TestConfigMounts_AMissingEntryBelowAMissingFolderKeepsTheFolder(t *testing.T) {
	host, empty := t.TempDir(), t.TempDir()
	binds, placeholders, err := configMounts(host, "/t", []string{".git/hooks/", ".git/config"}, empty, true)
	require.NoError(t, err)
	assert.Equal(t, []string{"--ro-bind", filepath.Join(empty, "dir"), "/t/.git"}, binds)
	assert.Equal(t, []string{filepath.Join(host, ".git")}, placeholders)
}

func TestConfigMounts_RefusesALink(t *testing.T) {
	host := t.TempDir()
	require.NoError(t, os.Symlink("/etc/hostname", filepath.Join(host, "settings.json")))
	_, _, err := configMounts(host, "/t", []string{"settings.json"}, t.TempDir(), true)
	assert.Error(t, err)
}

func TestRemovePlaceholders_RemovesOnlyWhatIsStillEmpty(t *testing.T) {
	dir := t.TempDir()
	emptyFile, written := filepath.Join(dir, "a.json"), filepath.Join(dir, "b.json")
	emptyDir, full := filepath.Join(dir, "hooks"), filepath.Join(dir, "skills")
	require.NoError(t, os.WriteFile(emptyFile, nil, 0o600))
	require.NoError(t, os.WriteFile(written, []byte("x"), 0o600))
	require.NoError(t, os.Mkdir(emptyDir, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(full, "one"), 0o700))

	removePlaceholders([]string{emptyFile, written, emptyDir, full, filepath.Join(dir, "gone")})
	for _, gone := range []string{emptyFile, emptyDir} {
		assert.NoFileExists(t, gone)
		assert.NoDirExists(t, gone)
	}
	assert.FileExists(t, written, "what someone wrote outside the sandbox stays")
	assert.DirExists(t, full)
}

func TestProfiles_EveryEngineHasOneAndTheirLoginsAreBelowHome(t *testing.T) {
	for _, harness := range []string{ClaudeHarness, "codex", "opencode", "antigravity"} {
		profile, ok := Profiles[harness]
		require.True(t, ok, harness)
		if profile.Login != "" {
			assert.False(t, filepath.IsAbs(profile.Login), harness)
			assert.Equal(t, filepath.Clean(profile.Login), profile.Login, harness)
		}
	}
	assert.Empty(t, Profiles["antigravity"].Login, "its login is in the OS keyring, which no sandbox shows")
	assert.Equal(t, Profiles[ClaudeHarness], profileOf(v1alpha1.Spec{}), "a spec with no harness label is claude-code's")
}

func TestProfile_HostLoginFollowsXDGDataHomeForAnEngineWhoseLoginIsInTheDataFolder(t *testing.T) {
	home, data := t.TempDir(), t.TempDir()
	opencode, codex := Profiles["opencode"], Profiles["codex"]

	t.Setenv("XDG_DATA_HOME", data)
	assert.Equal(t, filepath.Join(data, "opencode"), opencode.HostLogin(home), "the data folder the person moved, where opencode keeps its login")
	assert.Equal(t, filepath.Join(home, ".codex"), codex.HostLogin(home), "a login outside the data folder stays below the home")
	assert.Empty(t, Profiles["antigravity"].HostLogin(home), "no login folder, no path")

	// The controls: unset, empty or relative, the data folder is the default one below the home.
	for _, value := range []string{"", "relative/data"} {
		t.Setenv("XDG_DATA_HOME", value)
		assert.Equal(t, filepath.Join(home, ".local", "share", "opencode"), opencode.HostLogin(home), "XDG_DATA_HOME=%q", value)
	}
	require.NoError(t, os.Unsetenv("XDG_DATA_HOME"))
	assert.Equal(t, filepath.Join(home, ".local", "share", "opencode"), opencode.HostLogin(home), "XDG_DATA_HOME unset")
}

func TestEgressRules_LoginHostsAreReachedWhateverTheRules(t *testing.T) {
	r := egressRules{login: []string{"api.anthropic.com"}}
	assert.True(t, r.loginHost("API.anthropic.com."))
	assert.False(t, r.loginHost("example.com"))
	assert.False(t, egressRules{}.loginHost("api.anthropic.com"))
}

func TestConfigMounts_RefusesALinkAboveAnEntry(t *testing.T) {
	host, other := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(other, "config"), nil, 0o600))
	require.NoError(t, os.Symlink(other, filepath.Join(host, ".git")))
	_, _, err := configMounts(host, "/t", []string{".git/config"}, "", false)
	assert.ErrorContains(t, err, "is a link", "the folder the link leads to would be in view")
}
