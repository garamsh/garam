package hostworkspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// aClaudePlace makes a provider of a place that keeps Claude accounts: the login folder holds the
// default account's token and the accounts folder, beside it, one more.
func aClaudePlace(t *testing.T) *Provider {
	t.Helper()
	root := t.TempDir()
	login, accounts := filepath.Join(root, "login"), filepath.Join(root, "accounts")
	require.NoError(t, os.MkdirAll(login, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(accounts, "second"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(login, "oauth-token"), []byte("token-default"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(accounts, "second", "oauth-token"), []byte("token-second"), 0o600))

	return &Provider{
		cfg:    Config{StateDir: t.TempDir(), RuntimeDir: t.TempDir(), Place: "pc", Entrypoint: []string{"/claude-adapter"}, LoginDir: login, ClaudeAccounts: accounts},
		tokens: map[v1alpha1.Name]claudeCopy{},
	}
}

func tokenOf(t *testing.T, p *Provider, name v1alpha1.Name) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(p.claudeTokenDir(name), "oauth-token"))
	require.NoError(t, err)

	return string(raw)
}

func TestClaudeToken_AWorkspaceSeesItsOwnFolderAndNotTheWholeLoginFolder(t *testing.T) {
	p := aClaudePlace(t)
	sb := p.sandbox("w", v1alpha1.Spec{}, p.layout("w", false))

	assert.Contains(t, sb.binds, p.claudeTokenDir("w"))
	assert.NotContains(t, sb.binds, p.cfg.LoginDir, "the place's login folder is bound into no workspace")
	assert.NotContains(t, sb.binds, p.cfg.ClaudeAccounts)
	assert.Equal(t, TokenPath+"/oauth-token", sb.env[0]["CLAUDE_CODE_OAUTH_TOKEN_FILE"])

	p.cfg.ClaudeAccounts = ""
	sb = p.sandbox("w", v1alpha1.Spec{}, p.layout("w", false))
	assert.Contains(t, sb.binds, p.cfg.LoginDir, "a place with no accounts binds the login folder as it did")
	assert.Equal(t, LoginPath+"/oauth-token", sb.env[0]["CLAUDE_CODE_OAUTH_TOKEN_FILE"])
}

func TestClaudeToken_IsSeededFromTheAccountTheLabelNamesAndSwitchesWithTheBot(t *testing.T) {
	p := aClaudePlace(t)
	labels := func(account string) map[string]string {
		return map[string]string{labelBotName: "bot-a", LabelAccount: account}
	}
	for _, n := range []v1alpha1.Name{"w1", "w2", "other"} {
		require.NoError(t, os.MkdirAll(p.cfg.dir(n), 0o700))
	}
	require.NoError(t, p.seedClaudeToken("w1", labels("")))
	require.NoError(t, p.seedClaudeToken("w2", labels("second")))
	require.NoError(t, p.seedClaudeToken("other", map[string]string{labelBotName: "bot-b"}))
	assert.Equal(t, "token-default", tokenOf(t, p, "w1"))
	assert.Equal(t, "token-second", tokenOf(t, p, "w2"))

	info, err := os.Stat(filepath.Join(p.claudeTokenDir("w1"), "oauth-token"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	n, err := p.SwitchAccount(t.Context(), "bot-a", "second")
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	assert.Equal(t, "token-second", tokenOf(t, p, "w1"))
	assert.Equal(t, "token-default", tokenOf(t, p, "other"), "another Bot's workspace is not switched")

	n, err = p.SwitchAccount(t.Context(), "bot-a", DefaultAccount)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	assert.Equal(t, "token-default", tokenOf(t, p, "w2"))

	p.releaseWorkspace("w1")
	assert.NoFileExists(t, filepath.Join(p.claudeTokenDir("w1"), "oauth-token"), "the token goes when the process ends")
	n, err = p.SwitchAccount(t.Context(), "bot-a", "second")
	require.NoError(t, err)
	assert.Equal(t, 1, n, "a workspace that ended is not switched")
}

func TestClaudeToken_RefusesAnAccountThePlaceDoesNotKeepAndALinkedToken(t *testing.T) {
	p := aClaudePlace(t)
	require.NoError(t, os.MkdirAll(p.cfg.dir("w"), 0o700))
	for _, id := range []string{"missing", "../login", "a.b"} {
		assert.Error(t, p.seedClaudeToken("w", map[string]string{LabelAccount: id}), id)
	}
	assert.NoFileExists(t, filepath.Join(p.claudeTokenDir("w"), "oauth-token"))

	require.NoError(t, os.Remove(filepath.Join(p.cfg.ClaudeAccounts, "second", "oauth-token")))
	require.NoError(t, os.Symlink(filepath.Join(p.cfg.LoginDir, "oauth-token"), filepath.Join(p.cfg.ClaudeAccounts, "second", "oauth-token")))
	assert.Error(t, p.seedClaudeToken("w", map[string]string{LabelAccount: "second"}), "a token that is a link is refused")
}

func TestClaudeToken_TheFolderIsTightenedAndLeavesNoStagedFile(t *testing.T) {
	p := aClaudePlace(t)
	require.NoError(t, os.MkdirAll(p.claudeTokenDir("w"), 0o755))
	require.NoError(t, p.seedClaudeToken("w", map[string]string{labelBotName: "b"}))

	info, err := os.Stat(p.claudeTokenDir("w"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	assert.NoFileExists(t, filepath.Join(p.claudeTokenDir("w"), "oauth-token.new"))
	require.NoError(t, p.seedClaudeToken("w", map[string]string{LabelAccount: "second"}))
	assert.NoFileExists(t, filepath.Join(p.claudeTokenDir("w"), "oauth-token.new"))
}

func TestClaudeToken_ATokenFolderThatIsALinkIsRefused(t *testing.T) {
	p := aClaudePlace(t)
	require.NoError(t, os.MkdirAll(p.cfg.dir("w"), 0o700))
	elsewhere := t.TempDir()
	require.NoError(t, os.Symlink(elsewhere, p.claudeTokenDir("w")))

	assert.Error(t, p.seedClaudeToken("w", map[string]string{}))
	assert.NoFileExists(t, filepath.Join(elsewhere, "oauth-token"))
}

func TestClaudeToken_ADeletedWorkspaceIsNotMadeAgainBySwitchOrSeed(t *testing.T) {
	p := aClaudePlace(t)
	p.live = map[v1alpha1.Name]*process{}
	require.NoError(t, os.MkdirAll(p.cfg.dir("w"), 0o700))
	require.NoError(t, p.seedClaudeToken("w", map[string]string{labelBotName: "b"}))
	require.NoError(t, p.Delete(t.Context(), "w"))

	n, err := p.SwitchAccount(t.Context(), "b", "second")
	require.NoError(t, err)
	assert.Zero(t, n)
	assert.NoDirExists(t, p.cfg.dir("w"))

	// A switch that read the entry before Delete took it finds no folder and skips it.
	p.tokens["g"] = claudeCopy{bot: "b", dir: p.claudeTokenDir("g")}
	n, err = p.SwitchAccount(t.Context(), "b", "second")
	require.NoError(t, err)
	assert.Zero(t, n)
	assert.NoDirExists(t, p.cfg.dir("g"))
	assert.Error(t, p.seedClaudeToken("g", map[string]string{}), "a start whose folder is gone makes none")
}

func TestNew_RefusesClaudeAccountsInsideTheLoginFolderOrWithoutOne(t *testing.T) {
	login := t.TempDir()
	cfg := func(accounts, login string) Config {
		return Config{Place: "pc", StateDir: t.TempDir(), RuntimeDir: t.TempDir(), Entrypoint: []string{"/a"}, LoginDir: login, ClaudeAccounts: accounts}
	}
	for name, c := range map[string]Config{
		"inside the login folder": cfg(filepath.Join(login, "accounts"), login),
		"the login folder itself": cfg(login, login),
		"no login folder":         cfg(t.TempDir(), ""),
		"relative":                cfg("accounts", login),
	} {
		_, err := New(c)
		assert.Error(t, err, name)
	}
}
