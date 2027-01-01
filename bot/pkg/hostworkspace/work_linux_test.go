package hostworkspace

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// madeReady is a workspace of a Bot's, whose repository is made ready by each call of ready.
type madeReady struct {
	t    *testing.T
	p    *Provider
	l    layout
	spec v1alpha1.Spec
	// repo is the repository on the host, and ran a file a program of the Bot's would leave.
	repo, ran string
}

func newMadeReady(t *testing.T) *madeReady {
	t.Helper()
	m := &madeReady{t: t, p: &Provider{cfg: Config{StateDir: t.TempDir(), Place: "test"}}, spec: v1alpha1.Spec{Labels: map[string]string{LabelBotName: "bot"}}}
	m.l = m.p.layout("work", false)
	m.repo, m.ran = filepath.Join(m.l.data, workFolder), filepath.Join(t.TempDir(), "ran")
	require.NoError(t, os.MkdirAll(m.l.data, 0o700))

	return m
}

func (m *madeReady) ready() {
	m.t.Helper()
	require.NoError(m.t, m.p.readyWork("work", m.spec, m.l))
	for _, entry := range []string{".git/config", ".git/commondir"} {
		info, err := os.Lstat(filepath.Join(m.repo, entry))
		require.NoError(m.t, err)
		assert.True(m.t, info.Mode().IsRegular(), entry)
	}
	info, err := os.Lstat(filepath.Join(m.repo, ".git", "hooks"))
	require.NoError(m.t, err)
	assert.True(m.t, info.IsDir())
}

// git runs git in the repository as a person does.
func (m *madeReady) git(args ...string) string {
	m.t.Helper()
	out, err := exec.CommandContext(m.t.Context(), "git", append([]string{"-C", m.repo, "-c", "user.name=a", "-c", "user.email=a@b.c"}, args...)...).CombinedOutput()
	require.NoError(m.t, err, string(out))

	return string(out)
}

func (m *madeReady) write(path, content string) {
	m.t.Helper()
	require.NoError(m.t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(m.t, os.WriteFile(path, []byte(content), 0o755))
}

func (m *madeReady) read(path string) string {
	m.t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(m.t, err)

	return string(raw)
}

func TestReadyWork_MakesARepositoryGitTakes(t *testing.T) {
	m := newMadeReady(t)
	m.ready()

	m.git("commit", "--allow-empty", "-m", "start")
	m.git("worktree", "add", "-b", "task/one", filepath.Join(m.l.data, "one"), "main")
	m.git("gc")
	m.git("fsck", "--strict")
	assert.Contains(t, m.git("worktree", "list"), "[task/one]")
	assert.Empty(t, m.git("status", "--porcelain"))

	m.ready()
	assert.Contains(t, m.git("log", "--format=%s"), "start", "a repository made before is kept")
}

func TestReadyWork_TakesOverNoProgramOfAnEarlierRun(t *testing.T) {
	m := newMadeReady(t)
	require.NoError(t, os.MkdirAll(m.repo, 0o755))
	m.git("init", "--initial-branch=main")
	m.git("commit", "--allow-empty", "-m", "start")
	program := "#!/bin/sh\ntouch " + m.ran + "\n"
	m.write(filepath.Join(m.l.data, "monitor"), program)
	m.write(filepath.Join(m.repo, ".git", "hooks", "post-commit"), program)
	m.write(filepath.Join(m.l.data, "more"), "[core]\n\tfsmonitor = "+filepath.Join(m.l.data, "monitor")+"\n")
	for _, setting := range [][2]string{
		{"core.fsmonitor", filepath.Join(m.l.data, "monitor")},
		{"core.sshCommand", "touch " + m.ran},
		{"include.path", filepath.Join(m.l.data, "more")},
		{"remote.origin.url", "https://git.example/one.git"},
		{"remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*"},
		{"remote.origin.uploadpack", "touch " + m.ran},
		{"remote.odd.url", "ext::touch " + m.ran},
		{"remote.mail.url", "git@git.example:two.git"},
		{"branch.main.remote", "origin"},
		{"branch.main.merge", "refs/heads/main"},
		{"user.name", "The Bot"},
	} {
		m.git("config", setting[0], setting[1])
	}
	m.git("status")
	require.FileExists(t, m.ran, "control: git runs the Bot's program")
	require.NoError(t, os.Remove(m.ran))
	was := m.read(filepath.Join(m.repo, ".git", "config"))

	m.ready()

	assert.Equal(t, "start\n", m.git("log", "--format=%s"))
	m.git("commit", "--allow-empty", "-m", "next")
	m.git("status")
	assert.NoFileExists(t, m.ran)
	assert.Equal(t, "https://git.example/one.git\n", m.git("config", "remote.origin.url"))
	assert.Equal(t, "+refs/heads/*:refs/remotes/origin/*\n", m.git("config", "remote.origin.fetch"))
	assert.Equal(t, "git@git.example:two.git\n", m.git("config", "remote.mail.url"))
	assert.Equal(t, "refs/heads/main\n", m.git("config", "branch.main.merge"))
	settings := m.read(filepath.Join(m.repo, ".git", "config"))
	assert.Contains(t, settings, "The Bot")
	assert.NotContains(t, settings, m.ran)
	assert.NotContains(t, settings, "monitor")
	assert.NotContains(t, settings, "include")
	assert.Equal(t, was, m.read(filepath.Join(m.l.data, "repo-git-config.before-1")), "the Bot can read what it had")
	assert.FileExists(t, filepath.Join(m.l.data, "repo-git-hooks.before-1", "post-commit"))

	m.ready()
	assert.Equal(t, settings, m.read(filepath.Join(m.repo, ".git", "config")))
	assert.NoFileExists(t, filepath.Join(m.l.data, "repo-git-config.before-2"), "once is enough")
}

func TestReadyWork_FollowsNothingTheBotLeftInTheRepositorysPlace(t *testing.T) {
	for name, plant := range map[string]func(m *madeReady, other string){
		"a link for the repository": func(m *madeReady, other string) { require.NoError(m.t, os.Symlink(other, m.repo)) },
		"a link for its git folder": func(m *madeReady, other string) {
			require.NoError(m.t, os.Mkdir(m.repo, 0o755))
			require.NoError(m.t, os.Symlink(filepath.Join(other, ".git"), filepath.Join(m.repo, ".git")))
		},
		"a file for its git folder": func(m *madeReady, other string) {
			m.write(filepath.Join(m.repo, ".git"), "gitdir: "+filepath.Join(other, ".git")+"\n")
		},
		"another common folder": func(m *madeReady, other string) {
			m.git("init", m.repo)
			m.write(filepath.Join(m.repo, ".git", "commondir"), filepath.Join(other, ".git")+"\n")
		},
		"a link for the configuration": func(m *madeReady, other string) {
			m.git("init", m.repo)
			require.NoError(m.t, os.Remove(filepath.Join(m.repo, ".git", "config")))
			require.NoError(m.t, os.Symlink(filepath.Join(other, ".git", "config"), filepath.Join(m.repo, ".git", "config")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMadeReady(t)
			other := t.TempDir()
			out, err := exec.CommandContext(t.Context(), "git", "init", other).CombinedOutput()
			require.NoError(t, err, string(out))
			settings := filepath.Join(other, ".git", "config")
			m.write(settings, "[core]\n\tfsmonitor = touch "+m.ran+"\n")
			if name == "another common folder" {
				require.NoError(t, os.MkdirAll(m.repo, 0o755))
			}
			if name == "a link for the configuration" {
				require.NoError(t, os.MkdirAll(m.repo, 0o755))
			}
			plant(m, other)

			m.ready()

			m.git("status")
			assert.NoFileExists(t, m.ran)
			assert.Contains(t, m.read(settings), "fsmonitor", "what it named is not changed")
		})
	}
}

func TestReadyWork_IsABotsAloneAndTrustsNoRunWithoutASandbox(t *testing.T) {
	m := newMadeReady(t)
	m.spec = v1alpha1.Spec{}
	require.NoError(t, m.p.readyWork("work", m.spec, m.l))
	assert.NoDirExists(t, m.repo)

	m = newMadeReady(t)
	m.ready()
	sandboxed := m.spec
	m.p.cfg.Unisolates = func(string) bool { return true }
	open := sandboxed
	open.Labels = map[string]string{LabelUnisolated: "true"}
	maps.Copy(open.Labels, sandboxed.Labels)
	require.NoError(t, m.p.readyWork("work", open, m.l))
	m.git("config", "core.fsmonitor", "touch "+m.ran)
	m.spec = sandboxed

	m.ready()

	m.git("status")
	assert.NoFileExists(t, m.ran)
}

func TestReadyWork_LeavesTheBotNoOtherNameOfWhatItKeeps(t *testing.T) {
	m := newMadeReady(t)
	require.NoError(t, os.MkdirAll(m.repo, 0o755))
	m.git("init", "--initial-branch=main")
	m.write(filepath.Join(m.repo, ".git", "commondir"), gitItself)
	for _, entry := range []string{"config", "commondir"} {
		other := filepath.Join(m.l.data, entry)
		require.NoError(t, os.Link(filepath.Join(m.repo, ".git", entry), other))
	}

	m.ready()

	for _, entry := range []string{"config", "commondir"} {
		held, err := os.Stat(filepath.Join(m.l.data, entry))
		require.NoError(t, err)
		kept, err := os.Stat(filepath.Join(m.repo, ".git", entry))
		require.NoError(t, err)
		assert.False(t, os.SameFile(held, kept), entry)
	}
	m.git("status")
}
