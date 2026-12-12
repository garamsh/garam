package hostworkspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// aClaudePlace makes a provider of a place with a default Claude folder and one further account.
func aClaudePlace(t *testing.T) *Provider {
	t.Helper()
	root := t.TempDir()
	login, accounts := filepath.Join(root, "login"), filepath.Join(root, "accounts")
	require.NoError(t, os.MkdirAll(login, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(accounts, "second"), 0o700))

	return &Provider{cfg: Config{StateDir: t.TempDir(), RuntimeDir: t.TempDir(), Place: "pc", Entrypoint: []string{"/claude-adapter"}, LoginDir: login, ClaudeAccounts: accounts}}
}

func TestClaudeFolder_AWorkspaceSeesOnlyTheFolderOfTheAccountItsLabelNames(t *testing.T) {
	p := aClaudePlace(t)
	spec := func(account string) v1alpha1.Spec {
		return v1alpha1.Spec{Labels: map[string]string{LabelAccount: account}}
	}

	def := p.sandbox("w", spec(DefaultAccount), p.layout("w", false))
	assert.Equal(t, []string{"--bind", p.cfg.LoginDir, AccountPath}, def.binds)
	assert.Equal(t, AccountPath, def.env[0]["CLAUDE_CONFIG_DIR"])

	second := p.sandbox("w", spec("second"), p.layout("w", false))
	assert.Equal(t, []string{"--bind", filepath.Join(p.cfg.ClaudeAccounts, "second"), AccountPath}, second.binds)
	assert.NotContains(t, second.binds, p.cfg.LoginDir, "no other folder of the place is in view")
	assert.NotContains(t, second.env[0], "CLAUDE_CODE_OAUTH_TOKEN_FILE")
}

func TestClaudeFolder_RefusesAnAccountThePlaceDoesNotKeep(t *testing.T) {
	p := aClaudePlace(t)
	for _, id := range []string{"../login", "a.b", "missing"} {
		_, err := p.claudeAccountFolder(id)
		assert.Error(t, err, id)
	}
	p.cfg.LoginDir = ""
	_, err := p.claudeAccountFolder(DefaultAccount)
	assert.Error(t, err, "a place with accounts only has no default folder")
}

func TestNew_TakesAccountsWithoutADefaultFolder(t *testing.T) {
	cfg := Config{Place: "pc", StateDir: t.TempDir(), RuntimeDir: shortDir(t), Entrypoint: []string{"/a"}, ClaudeAccounts: t.TempDir()}
	_, err := New(cfg)
	assert.NotContains(t, errString(err), "accounts folder")
}

func errString(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
