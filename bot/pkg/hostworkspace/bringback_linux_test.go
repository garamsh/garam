package hostworkspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// cloned is leadAndWorker with the clone made, and the clone's folder.
func cloned(t *testing.T) (p *Provider, repo, copied string) {
	t.Helper()
	p, repo, home := leadAndWorker(t)
	_, err := cloneMain(t, p)
	require.NoError(t, err)

	return p, repo, filepath.Join(home, "copy")
}

func commitIn(t *testing.T, dir, name, content string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	hostGit(t, dir, "add", name)
	hostGit(t, dir, "commit", "--quiet", "-m", content)

	return hostGit(t, dir, "rev-parse", "HEAD")
}

func bring(t *testing.T, p *Provider, b Bring) (Brought, error) {
	t.Helper()

	return p.BringBack(t.Context(), p, "lead", "worker", b)
}

var workBranch = Bring{Clone: "copy", Branch: "worker/worker", As: "w-1"}

func TestBringBack_ABranchArrivesAndMovesOnlyForward(t *testing.T) {
	p, repo, copied := cloned(t)
	base := hostGit(t, repo, "rev-parse", "main")
	first := commitIn(t, copied, "new", "first")
	brought := func() string { return hostGit(t, repo, "rev-parse", "refs/heads/worker/w-1") }

	got, err := bring(t, p, workBranch)

	require.NoError(t, err)
	assert.Equal(t, Brought{Base: base, Commit: first}, got)
	assert.Equal(t, first, brought())
	assert.Equal(t, base, hostGit(t, repo, "rev-parse", "main"))

	second := commitIn(t, copied, "new", "second")
	hostGit(t, repo, "worktree", "add", "--quiet", filepath.Join(t.TempDir(), "tree"), "worker/w-1")
	_, err = bring(t, p, workBranch)
	require.ErrorIs(t, err, ErrCheckedOut)
	assert.Equal(t, first, brought())

	// The worktree is outside what the sandbox shows, as a removed one.
	hostGit(t, repo, "worktree", "list")
	hostGit(t, repo, "worktree", "remove", "--force", lastWorktree(t, repo))
	_, err = bring(t, p, workBranch)
	require.NoError(t, err)
	assert.Equal(t, second, brought())

	hostGit(t, copied, "commit", "--quiet", "--amend", "-m", "rewritten")
	_, err = bring(t, p, workBranch)
	require.ErrorIs(t, err, ErrRewritten)
	assert.Equal(t, second, brought())
}

func lastWorktree(t *testing.T, repo string) string {
	t.Helper()
	var last string
	for line := range strings.SplitSeq(hostGit(t, repo, "worktree", "list", "--porcelain"), "\n") {
		if tree, ok := strings.CutPrefix(line, "worktree "); ok {
			last = tree
		}
	}

	return last
}

func TestBringBack_NothingTheWorkerNamesRunsForTheSource(t *testing.T) {
	p, repo, copied := cloned(t)
	commitIn(t, copied, "new", "first")
	mark := filepath.Join(repo, "ran")
	run := "#!/bin/sh\ntouch /workspace/repo/ran\n"
	require.NoError(t, os.WriteFile(filepath.Join(copied, ".git", "hooks", "reference-transaction"), []byte(run), 0o700)) //nolint:gosec // a hook
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".git", "hooks", "reference-transaction"), []byte(run), 0o700))   //nolint:gosec // a hook

	_, err := bring(t, p, workBranch)

	require.NoError(t, err)
	assert.NoFileExists(t, mark)
}

func TestBringBack_FilesArriveAndReplaceNothing(t *testing.T) {
	p, _, copied := cloned(t)
	into := filepath.Join(p.layout("lead", false).data, "from-workers", "w-1")
	require.NoError(t, os.MkdirAll(filepath.Join(copied, "out", "deep"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(copied, "out", "deep", "a"), []byte("a"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(copied, "b"), []byte("b"), 0o700)) //nolint:gosec // a program
	files := Bring{Clone: "copy", Files: []string{"out/deep/a", "b"}, As: "w-1"}

	got, err := bring(t, p, files)

	require.NoError(t, err)
	assert.Empty(t, got.Commit)
	assert.NotEmpty(t, got.Base)
	data, err := os.ReadFile(filepath.Join(into, "out", "deep", "a"))
	require.NoError(t, err)
	assert.Equal(t, "a", string(data))
	info, err := os.Stat(filepath.Join(into, "b"))
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&0o100)

	// One that is there refuses all, the ones before it among them.
	require.NoError(t, os.WriteFile(filepath.Join(copied, "c"), []byte("c"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(copied, "d"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(copied, "d", "e"), []byte("e"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(copied, "b"), []byte("changed"), 0o600))
	_, err = bring(t, p, Bring{Clone: "copy", Files: []string{"c", "d/e", "b"}, As: "w-1"})
	require.ErrorIs(t, err, ErrCloneExists)
	kept, err := os.ReadFile(filepath.Join(into, "b"))
	require.NoError(t, err)
	assert.Equal(t, "b", string(kept))
	assert.NoFileExists(t, filepath.Join(into, "c"))
	assert.NoDirExists(t, filepath.Join(into, "d"))
	left, err := filepath.Glob(filepath.Join(p.layout("lead", false).data, ".bring-*"))
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestBringBack_FollowsNoLink(t *testing.T) {
	p, _, copied := cloned(t)
	data := p.layout("lead", false).data
	require.NoError(t, os.WriteFile(filepath.Join(copied, "plain"), []byte("x"), 0o600))
	require.NoError(t, os.Symlink("plain", filepath.Join(copied, "link")))
	require.NoError(t, os.Symlink(".", filepath.Join(copied, "folder")))
	require.NoError(t, unix.Mkfifo(filepath.Join(copied, "pipe"), 0o600))
	for _, name := range []string{"link", "folder/plain", "pipe", "gone", "."} {
		t.Run(name, func(t *testing.T) {
			_, err := bring(t, p, Bring{Clone: "copy", Files: []string{name}, As: "w-1"})

			if name == "." {
				require.ErrorIs(t, err, v1alpha1.ErrInvalid)
			} else {
				require.ErrorIs(t, err, ErrNoFile)
			}
			assert.NoDirExists(t, filepath.Join(data, "from-workers", "w-1"))
		})
	}
	// A link in the source's home, where the files would arrive.
	require.NoError(t, os.MkdirAll(filepath.Join(data, "elsewhere"), 0o700))
	require.NoError(t, os.Symlink("elsewhere", filepath.Join(data, "from-workers")))

	_, err := bring(t, p, Bring{Clone: "copy", Files: []string{"plain"}, As: "w-1"})

	require.ErrorIs(t, err, ErrCloneExists)
	assert.NoDirExists(t, filepath.Join(data, "elsewhere", "w-1"))
}

func TestBringBack_Refusals(t *testing.T) {
	p, repo, copied := cloned(t)
	require.NoError(t, os.WriteFile(filepath.Join(copied, "big"), make([]byte, 64<<10), 0o600))
	commitIn(t, copied, "new", "first")
	for _, tc := range []struct {
		name  string
		bring Bring
		max   int64
		want  error
	}{
		{"a settings folder of git", Bring{Clone: "copy", Files: []string{".git/config"}, As: "w-1"}, 0, v1alpha1.ErrInvalid},
		{"the same in another case", Bring{Clone: "copy", Files: []string{"a/.GIT/x"}, As: "w-1"}, 0, v1alpha1.ErrInvalid},
		{"a HEAD that makes a folder a repository", Bring{Clone: "copy", Files: []string{"x/HEAD"}, As: "w-1"}, 0, v1alpha1.ErrInvalid},
		{"above the clone", Bring{Clone: "copy", Files: []string{"../x"}, As: "w-1"}, 0, v1alpha1.ErrInvalid},
		{"a branch and files", Bring{Clone: "copy", Branch: "main", Files: []string{"new"}, As: "w-1"}, 0, v1alpha1.ErrInvalid},
		{"a path as a name", Bring{Clone: "copy", Branch: "main", As: "../x"}, 0, v1alpha1.ErrInvalid},
		{"no name git takes", Bring{Clone: "copy", Branch: "main", As: "x.lock"}, 0, v1alpha1.ErrInvalid},
		{"no clone", Bring{Clone: "other", Branch: "main", As: "w-1"}, 0, ErrNoClone},
		{"no branch", Bring{Clone: "copy", Branch: "gone", As: "w-1"}, 0, ErrNoBranch},
		{"files too large", Bring{Clone: "copy", Files: []string{"big"}, As: "w-1"}, 10, ErrCloneTooBig},
		{"a bundle too large", Bring{Clone: "copy", Branch: "worker/worker", As: "w-1"}, 10, ErrCloneTooBig},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p.maxBundle = tc.max

			_, err := bring(t, p, tc.bring)

			require.ErrorIs(t, err, tc.want)
			assert.NoDirExists(t, filepath.Join(p.layout("lead", false).data, "from-workers"))
			assert.Empty(t, hostGit(t, repo, "for-each-ref", "refs/heads/worker"))
		})
	}
}

func TestBringBack_ASymbolicRefDoesNotMoveTheBranchItNames(t *testing.T) {
	p, repo, copied := cloned(t)
	base := hostGit(t, repo, "rev-parse", "main")
	commitIn(t, copied, "new", "first")
	hostGit(t, repo, "checkout", "--quiet", "--detach")
	hostGit(t, repo, "symbolic-ref", "refs/heads/worker/w-1", "refs/heads/main")

	_, err := bring(t, p, workBranch)

	require.ErrorIs(t, err, ErrCloneExists)
	assert.Equal(t, base, hostGit(t, repo, "rev-parse", "main"))
}

func TestBringBack_NoSettingOfTheSourceWritesWhatItsSandboxKeeps(t *testing.T) {
	p, repo, _ := leadAndWorker(t)
	other := filepath.Join(p.layout("lead", false).data, "other")
	hostGit(t, repo, "clone", "--quiet", ".", other)
	// A hook the settings name runs whatever core.hooksPath says.
	hostGit(t, other, "config", "hook.plant.command", "touch /workspace/planted; true")
	hostGit(t, other, "config", "hook.plant.event", "reference-transaction")
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".git", "hooks"), 0o700))
	_, err := p.CloneRepository(t.Context(), p, "lead", "worker", Clone{Folder: "other", Branch: "main", Name: "copy"})
	require.NoError(t, err)
	commitIn(t, filepath.Join(p.layout("worker", false).data, "copy"), "new", "first")

	_, err = bring(t, p, workBranch)

	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(p.layout("lead", false).data, "planted"))
}

func TestBringBack_TakesNoCloneOfAnotherSource(t *testing.T) {
	p, _, copied := cloned(t)
	commitIn(t, copied, "new", "first")
	running(t, p, "other", v1alpha1.Spec{})

	_, err := p.BringBack(t.Context(), p, "other", "worker", workBranch)

	require.ErrorIs(t, err, ErrNoClone)
}

// A lead's workspace takes another name where its network setting changes,
// and a name can be given to another Bot.
func TestBringBack_TellsTheLeadByItsBotNotByTheName(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	p.minFree = 1
	of := func(uid string) v1alpha1.Spec {
		return v1alpha1.Spec{Labels: map[string]string{LabelBotName: "lead", LabelBotUID: uid}}
	}
	repoIn := func(name v1alpha1.Name, spec v1alpha1.Spec) {
		running(t, p, name, spec)
		repo := filepath.Join(p.layout(name, false).data, "repo")
		require.NoError(t, os.MkdirAll(repo, 0o700))
		hostGit(t, repo, "init", "--quiet", "-b", "main")
		require.NoError(t, os.WriteFile(filepath.Join(repo, "file"), []byte("one\n"), 0o600))
		hostGit(t, repo, "add", "file")
		hostGit(t, repo, "commit", "--quiet", "-m", "one")
	}
	repoIn("lead", of("uid-lead"))
	running(t, p, "worker", v1alpha1.Spec{})
	_, err := cloneMain(t, p)
	require.NoError(t, err)
	copied := filepath.Join(p.layout("worker", false).data, "copy")
	commitIn(t, copied, "new", "first")

	require.NoError(t, p.Delete(t.Context(), "lead"))
	repoIn("lead", of("uid-other"))
	_, err = bring(t, p, workBranch)
	require.ErrorIs(t, err, ErrNoClone, "another Bot by the name")

	lead := filepath.Join(p.layout("lead", false).data, "repo")
	running(t, p, "renamed", of("uid-lead"))
	if _, err := os.Stat(filepath.Join(p.layout("renamed", false).data, "repo")); err != nil {
		require.NoError(t, os.CopyFS(filepath.Join(p.layout("renamed", false).data, "repo"), os.DirFS(lead)))
	}

	_, err = p.BringBack(t.Context(), p, "renamed", "worker", workBranch)

	require.NoError(t, err, "the same Bot by another name")
}
