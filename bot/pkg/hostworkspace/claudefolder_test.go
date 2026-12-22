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
		labels := map[string]string{LabelBotName: bot}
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

// aClaudeCommand makes an executable file and a link to it, as Claude Code's installer leaves them,
// and answers the link and the file.
func aClaudeCommand(t *testing.T) (link, file string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	file, link = filepath.Join(root, "versions", "1.0.0"), filepath.Join(root, "bin", "claude")
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
	require.NoError(t, os.WriteFile(file, []byte("#!/bin/sh\n"), 0o700))
	require.NoError(t, os.Symlink(file, link))

	return link, file
}

func TestSandbox_RunsThePersonsOwnClaudeWhereTheSystemHoldsNone(t *testing.T) {
	p := aClaudePlace(t)
	link, file := aClaudeCommand(t)
	p.cfg.ClaudeCommand, p.commandPath = link, t.TempDir()
	p.cfg.Engines = map[string]Engine{"codex": {Entrypoint: []string{"/acp-adapter", "codex"}}}
	claude := v1alpha1.Spec{Labels: map[string]string{LabelAccount: DefaultAccount}}

	sb := p.sandbox("w", claude, p.layout("w", false))
	require.NoError(t, sb.err)
	assert.Subset(t, sb.binds, []string{"--ro-bind", file, file}, "the file the link names is in view, not the folder the link is in")
	assert.NotContains(t, sb.binds, link)
	assert.Equal(t, file, sb.environment()[claudeCommandVariable])

	claude.Env = map[string]string{claudeCommandVariable: "/opt/claude"}
	assert.Equal(t, "/opt/claude", p.sandbox("w", claude, p.layout("w", false)).environment()[claudeCommandVariable], "what the spec sets stays")

	other := p.sandbox("w", v1alpha1.Spec{Labels: map[string]string{HarnessLabel: "codex"}}, p.layout("w", false))
	require.NoError(t, other.err)
	assert.NotContains(t, other.binds, file, "another engine's workspace does not see it")
	assert.NotContains(t, other.environment(), claudeCommandVariable)
}

func TestSandbox_RunsTheSystemsClaudeWhereItHoldsOne(t *testing.T) {
	p := aClaudePlace(t)
	link, file := aClaudeCommand(t)
	p.cfg.ClaudeCommand, p.commandPath = link, t.TempDir()
	spec := v1alpha1.Spec{Labels: map[string]string{LabelAccount: DefaultAccount}}
	require.Contains(t, p.sandbox("w", spec, p.layout("w", false)).environment(), claudeCommandVariable, "control: the person's own is named while the system holds none")

	require.NoError(t, os.WriteFile(filepath.Join(p.commandPath, "claude"), []byte("#!/bin/sh\n"), 0o700))
	sb := p.sandbox("w", spec, p.layout("w", false))
	require.NoError(t, sb.err)
	assert.NotContains(t, sb.binds, file)
	assert.NotContains(t, sb.environment(), claudeCommandVariable)
}

func TestSandbox_APersonWithNoClaudeOfTheirOwnGetsNoBind(t *testing.T) {
	p := aClaudePlace(t)
	link, file := aClaudeCommand(t)
	p.cfg.ClaudeCommand, p.commandPath = link, t.TempDir()
	spec := v1alpha1.Spec{Labels: map[string]string{LabelAccount: DefaultAccount}}
	require.NoError(t, os.Remove(file))

	sb := p.sandbox("w", spec, p.layout("w", false))
	require.NoError(t, sb.err, "a link to nothing is no claude, and the adapter reports the command it cannot find")
	assert.NotContains(t, sb.environment(), claudeCommandVariable)

	require.NoError(t, os.WriteFile(file, []byte("#!/bin/sh\n"), 0o600))
	assert.ErrorContains(t, p.sandbox("w", spec, p.layout("w", false)).err, "not an executable file")
}

func TestNew_RefusesAClaudeCommandThatIsNoCleanAbsolutePath(t *testing.T) {
	cfg := Config{Place: "pc", StateDir: t.TempDir(), RuntimeDir: shortDir(t), Entrypoint: []string{"/a"}}
	for _, path := range []string{"claude", "/home/sam/../claude"} {
		cfg.ClaudeCommand = path
		_, err := New(cfg)
		assert.ErrorContains(t, err, "claude command", path)
	}
	cfg.ClaudeCommand = "/home/sam/.local/bin/claude"
	_, err := New(cfg)
	assert.NotContains(t, errString(err), "claude command", "control: a clean absolute path is taken")
}
