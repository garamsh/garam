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
	logins := filepath.Join(root, "logins")
	for _, account := range []string{DefaultAccount, "second"} {
		require.NoError(t, os.MkdirAll(filepath.Join(logins, ClaudeHarness, account), 0o700))
	}

	return &Provider{cfg: Config{StateDir: t.TempDir(), RuntimeDir: t.TempDir(), Place: "pc", Entrypoint: []string{"/claude-adapter"}, Logins: logins}}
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
	sb := p.sandbox("w", v1alpha1.Spec{Labels: map[string]string{LabelAccount: "missing"}}, p.layout("w", false), p.release())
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

	sb := p.sandbox("w", claude, p.layout("w", false), p.release())
	require.NoError(t, sb.err)
	assert.Subset(t, sb.binds, []string{"--ro-bind", file, file}, "the file the link names is in view, not the folder the link is in")
	assert.NotContains(t, sb.binds, link)
	assert.Equal(t, file, sb.environment()[claudeCommandVariable])

	claude.Env = map[string]string{claudeCommandVariable: "/opt/claude"}
	assert.Equal(t, "/opt/claude", p.sandbox("w", claude, p.layout("w", false), p.release()).environment()[claudeCommandVariable], "what the spec sets stays")

	other := p.sandbox("w", v1alpha1.Spec{Labels: map[string]string{HarnessLabel: "codex"}}, p.layout("w", false), p.release())
	require.NoError(t, other.err)
	assert.NotContains(t, other.binds, file, "another engine's workspace does not see it")
	assert.NotContains(t, other.environment(), claudeCommandVariable)
}

func TestSandbox_RunsTheSystemsClaudeWhereItHoldsOne(t *testing.T) {
	p := aClaudePlace(t)
	link, file := aClaudeCommand(t)
	p.cfg.ClaudeCommand, p.commandPath = link, t.TempDir()
	spec := v1alpha1.Spec{Labels: map[string]string{LabelAccount: DefaultAccount}}
	require.Contains(t, p.sandbox("w", spec, p.layout("w", false), p.release()).environment(), claudeCommandVariable, "control: the person's own is named while the system holds none")

	require.NoError(t, os.WriteFile(filepath.Join(p.commandPath, "claude"), []byte("#!/bin/sh\n"), 0o700))
	sb := p.sandbox("w", spec, p.layout("w", false), p.release())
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

	sb := p.sandbox("w", spec, p.layout("w", false), p.release())
	require.NoError(t, sb.err, "a link to nothing is no claude, and the adapter reports the command it cannot find")
	assert.NotContains(t, sb.environment(), claudeCommandVariable)

	require.NoError(t, os.WriteFile(file, []byte("#!/bin/sh\n"), 0o600))
	assert.ErrorContains(t, p.sandbox("w", spec, p.layout("w", false), p.release()).err, "not an executable file")
}

func errString(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestNew_RefusesAClaudeCommandThatIsNoCleanAbsolutePath(t *testing.T) {
	cfg := Config{Place: "pc", StateDir: t.TempDir(), RuntimeDir: shortDir(t), Entrypoint: []string{"/a"}, RunnerArgs: []string{"r"}}
	for _, path := range []string{"claude", "/home/sam/../claude"} {
		cfg.ClaudeCommand = path
		_, err := New(cfg)
		assert.ErrorContains(t, err, "claude command", path)
	}
	cfg.ClaudeCommand = "/home/sam/.local/bin/claude"
	_, err := New(cfg)
	assert.NotContains(t, errString(err), "claude command", "control: a clean absolute path is taken")
}

func TestSandbox_NamesTheWorkspacesBotToItsAdapter(t *testing.T) {
	p := aClaudePlace(t)
	named := v1alpha1.Spec{Labels: map[string]string{
		LabelAccount: DefaultAccount, LabelBotName: "dodam",
	}}

	sb := p.sandbox("w", named, p.layout("w", false), p.release())

	require.NoError(t, sb.err)
	assert.Equal(t, "dodam", sb.environment()[GitNameVariable])
}

func TestSandbox_TellsAWorkersAdapterThatItIsOne(t *testing.T) {
	p := aClaudePlace(t)
	spec := v1alpha1.Spec{Labels: map[string]string{LabelAccount: DefaultAccount}}

	sb := p.sandbox("w", spec, p.layout("w", false), p.release())
	require.NoError(t, sb.err)
	assert.Empty(t, sb.environment()[WorkerVariable], "control: a Bot that works for none")

	spec.Labels[LabelWorker] = "true"
	sb = p.sandbox("w", spec, p.layout("w", false), p.release())
	require.NoError(t, sb.err)
	assert.Equal(t, "true", sb.environment()[WorkerVariable])
}

// anOpencodePlace is a place whose system paths are system and whose person's opencode is own, a
// program by itself as opencode's installer puts it, which file names.
func anOpencodePlace(t *testing.T) (p *Provider, system, own string) {
	t.Helper()
	p = aClaudePlace(t)
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	system, own = t.TempDir(), filepath.Join(home, ".opencode", "bin", "opencode")
	require.NoError(t, os.MkdirAll(filepath.Dir(own), 0o700))
	require.NoError(t, os.WriteFile(own, []byte("\x7fELF made up"), 0o700))
	p.cfg.OpencodeCommand, p.commandPath = own, system
	p.cfg.Engines = map[string]Engine{"opencode": {Entrypoint: []string{"/acp-adapter", "opencode"}}}

	return p, system, own
}

var opencodeSpec = v1alpha1.Spec{Labels: map[string]string{HarnessLabel: "opencode"}}

func TestSandbox_GivesAnOpencodeWorkspaceThePersonsOwnOpencodeAlone(t *testing.T) {
	p, system, own := anOpencodePlace(t)
	// A link of a system path to it does not reach into the home either.
	for _, link := range []bool{false, true} {
		if link {
			require.NoError(t, os.Symlink(own, filepath.Join(system, "opencode")))
		}
		sb := p.sandbox("w", opencodeSpec, p.layout("w", false), p.release())
		require.NoError(t, sb.err)
		assert.Subset(t, sb.binds, []string{"--ro-bind", own, "/.garam/engine/opencode"})
		assert.NotContains(t, sb.binds, filepath.Dir(own))
		assert.Equal(t, "/.garam/engine:"+workspacePath, sb.environment()["PATH"])
		assert.Empty(t, p.MissingPrograms("opencode"))
	}

	other := p.sandbox("w", v1alpha1.Spec{Labels: map[string]string{LabelAccount: DefaultAccount}}, p.layout("w", false), p.release())
	require.NoError(t, other.err)
	assert.NotContains(t, other.binds, own, "another engine's workspace does not see it")
}

func TestSandbox_GivesNoOpencodeWhereTheSystemHoldsOneOrTheLinkLeadsElsewhere(t *testing.T) {
	p, system, own := anOpencodePlace(t)
	require.NoError(t, os.WriteFile(filepath.Join(system, "opencode"), []byte("#!/bin/sh\n"), 0o700))
	assert.NotContains(t, p.sandbox("w", opencodeSpec, p.layout("w", false), p.release()).binds, own)

	require.NoError(t, os.Remove(filepath.Join(system, "opencode")))
	other := filepath.Join(filepath.Dir(filepath.Dir(own)), "opencode")
	require.NoError(t, os.Rename(own, other))
	require.NoError(t, os.Symlink(other, filepath.Join(system, "opencode")))
	sb := p.sandbox("w", opencodeSpec, p.layout("w", false), p.release())
	require.NoError(t, sb.err)
	assert.NotContains(t, sb.binds, other)
	assert.Equal(t, workspacePath, sb.environment()["PATH"])
	assert.Equal(t, []string{"opencode"}, p.MissingPrograms("opencode"))
}

// A Bot whose isolation is off has no mount, so its PATH is given the
// folder the program is in (bot ADR 0157).
func TestSandbox_PutsTheFolderOfThePersonsOpencodeOnThePathOfAnUnisolatedBot(t *testing.T) {
	p, _, own := anOpencodePlace(t)
	opening(&p.cfg)
	spec := unisolatedSpec(openBot)
	spec.Labels[HarnessLabel] = "opencode"

	sb := p.sandbox("w", spec, p.layout("w", true), p.release())

	require.NoError(t, sb.err)
	require.True(t, sb.unsandboxed)
	assert.Equal(t, filepath.Dir(own)+":"+workspacePath, sb.environment()["PATH"])
	assert.NotContains(t, sb.binds, "/.garam/engine/opencode")
}
