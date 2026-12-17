package hostworkspace

import (
	"context"
	"log/slog"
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

	target := filepath.Join(homePath, ".claude")
	def := p.sandbox("w", spec(DefaultAccount), p.layout("w", false))
	require.NoError(t, def.err)
	assert.Equal(t, []string{"--bind", p.cfg.LoginDir, target}, def.binds[:3])
	assert.NotContains(t, def.environment(), "CLAUDE_CONFIG_DIR", "the engine finds its login where it looks when the person runs it")

	second := p.sandbox("w", spec("second"), p.layout("w", false))
	require.NoError(t, second.err)
	assert.Equal(t, []string{"--bind", filepath.Join(p.cfg.ClaudeAccounts, "second"), target}, second.binds[:3])
	assert.NotContains(t, second.binds, p.cfg.LoginDir, "no other folder of the place is in view")
	assert.NotContains(t, second.environment(), "CLAUDE_CODE_OAUTH_TOKEN")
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

func TestSwitchAccount_MovesTheClaudeWorkspacesOfTheBotToTheNextFolderAndStopsThem(t *testing.T) {
	p := aClaudePlace(t)
	p.log = slog.New(slog.DiscardHandler)
	p.live = map[v1alpha1.Name]*process{}
	save := func(name v1alpha1.Name, bot, account string) {
		labels := map[string]string{labelBotName: bot}
		if account != "" {
			labels[LabelAccount] = account
		}
		require.NoError(t, os.MkdirAll(p.cfg.dir(name), 0o700))
		require.NoError(t, p.cfg.save(name, record{Spec: v1alpha1.Spec{Labels: labels}, Running: true}))
	}
	save("mine", "bot-a", DefaultAccount)
	save("other", "bot-b", DefaultAccount)

	n, err := p.SwitchAccount(context.Background(), "bot-a", "second")
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	rec, err := p.cfg.load("mine")
	require.NoError(t, err)
	assert.Equal(t, "second", rec.Spec.Labels[LabelAccount], "the next start binds the next folder")
	assert.False(t, rec.Running, "the run on the exhausted folder ends")
	rec, err = p.cfg.load("other")
	require.NoError(t, err)
	assert.Equal(t, DefaultAccount, rec.Spec.Labels[LabelAccount], "another Bot keeps its folder")
	assert.True(t, rec.Running)

	n, err = p.SwitchAccount(context.Background(), "bot-a", "second")
	require.NoError(t, err)
	assert.Zero(t, n, "a workspace already on the folder is not moved")

	_, err = p.SwitchAccount(context.Background(), "bot-a", "missing")
	assert.Error(t, err, "a folder the place does not keep is refused before any record changes")
}

func TestSandbox_AFolderThatIsGoneIsAnErrorAndNoBindIsSkipped(t *testing.T) {
	p := aClaudePlace(t)
	sb := p.sandbox("w", v1alpha1.Spec{Labels: map[string]string{LabelAccount: "missing"}}, p.layout("w", false))
	assert.Error(t, sb.err)
}
