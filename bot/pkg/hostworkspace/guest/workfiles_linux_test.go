package guest

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func botGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	all := append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "protocol.file.allow=always"}, args...)
	cmd := exec.Command("git", all...) //nolint:gosec // the test's own
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %q: %s", args, out)

	return strings.TrimSpace(string(out))
}

func gitFed(t *testing.T, dir, in string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...) //nolint:gosec // the test's own
	cmd.Stdin = strings.NewReader(in)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.Output()
	require.NoError(t, err, "git %q", args)

	return strings.TrimSpace(string(out))
}

func put(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

// A partial clone has git fetch what it lacks by itself, over whatever
// its settings name.
func TestBundle_ARepositorysPromisorRunsNoProgram(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(home, "repo")
	require.NoError(t, os.MkdirAll(repo, 0o700))
	botGit(t, repo, "init", "--quiet", "-b", "main")
	botGit(t, repo, "commit", "--quiet", "--allow-empty", "-m", "one")
	mark := filepath.Join(home, "ran")
	for key, value := range map[string]string{
		"core.repositoryformatversion": "1", "extensions.partialclone": "origin",
		"remote.origin.promisor": "true", "remote.origin.url": "ext::sh -c touch% " + mark,
		"protocol.ext.allow": "always",
	} {
		botGit(t, repo, "config", key, value)
	}
	put(t, filepath.Join(repo, ".git", "refs", "heads", "gone"), "0123456789012345678901234567890123456789\n")

	answer, err := bundle(BundleRequest{
		Home: home, Folder: "repo", Branch: "gone", Out: filepath.Join(t.TempDir(), "b"), MaxBytes: 1 << 20,
	})

	require.NoError(t, err)
	assert.Equal(t, RefusedNoBranch, answer.Refused)
	assert.NoFileExists(t, mark)
}

// A tree that names one folder over and over has no end of files for a
// store of a few objects.
func TestBundle_StopsAtATreeWithNoEndOfFiles(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(home, "repo")
	require.NoError(t, os.MkdirAll(repo, 0o700))
	botGit(t, repo, "init", "--quiet", "-b", "main")
	put(t, filepath.Join(repo, "f"), "x")
	tree := botGit(t, repo, "hash-object", "-w", "f")
	kind, mode := "blob", "100644"
	for range 12 {
		var listing strings.Builder
		for i := range 10 {
			fmt.Fprintf(&listing, "%s %s %s\t%d\n", mode, kind, tree, i)
		}
		tree = gitFed(t, repo, listing.String(), "mktree")
		kind, mode = "tree", "040000"
	}
	botGit(t, repo, "update-ref", "refs/heads/main", botGit(t, repo, "commit-tree", "-m", "bomb", tree))

	answer, err := bundle(BundleRequest{
		Home: home, Folder: "repo", Branch: "main", Out: filepath.Join(t.TempDir(), "b"), MaxBytes: 1 << 20,
	})

	require.NoError(t, err)
	assert.Equal(t, RefusedTooLarge, answer.Refused)
}

// A tree that names .git is one git refuses.
func TestClone_RefusesABundleWithABadObject(t *testing.T) {
	home := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	require.NoError(t, os.MkdirAll(src, 0o700))
	botGit(t, src, "init", "--quiet", "-b", "main")
	put(t, filepath.Join(src, "f"), "x")
	blob := botGit(t, src, "hash-object", "-w", "f")
	tree := gitFed(t, src, "100644 blob "+blob+"\t.git\n", "mktree")
	botGit(t, src, "update-ref", "refs/heads/main", botGit(t, src, "commit-tree", "-m", "bad", tree))
	file := filepath.Join(t.TempDir(), "b")
	botGit(t, src, "bundle", "create", "--quiet", file, "refs/heads/main")

	sound, err := soundObjects(file, filepath.Join(home, "check"))
	require.NoError(t, err)
	assert.False(t, sound)

	answer, err := clone(CloneRequest{
		Home: home, Bundle: file, Name: "copy", Temp: ".clone-x", Branch: "main", Work: "worker/w", MaxBytes: 1 << 20,
	})

	require.NoError(t, err)
	assert.Equal(t, RefusedBadObject, answer.Refused)
	left, err := os.ReadDir(home)
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestArrived_OpensAPlainFileWithinItsLimit(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "file"), "four")
	require.NoError(t, os.Symlink("file", filepath.Join(dir, "link")))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "folder"), 0o700))

	for _, name := range []string{"link", "folder", "gone"} {
		_, _, err := arrived(filepath.Join(dir, name), 10)
		require.Error(t, err, name)
	}
	_, refused, err := arrived(filepath.Join(dir, "file"), 3)
	require.NoError(t, err)
	assert.Equal(t, RefusedTooLarge, refused)
	size, refused, err := arrived(filepath.Join(dir, "file"), 4)
	require.NoError(t, err)
	assert.Empty(t, refused)
	assert.EqualValues(t, 4, size)
}

func TestGit_FetchesNothingARepositoryLacks(t *testing.T) {
	origin, repo := t.TempDir(), t.TempDir()
	botGit(t, origin, "init", "--quiet", "-b", "main")
	put(t, filepath.Join(origin, "file"), "content\n")
	botGit(t, origin, "add", "file")
	botGit(t, origin, "commit", "--quiet", "-m", "one")
	botGit(t, origin, "config", "uploadpack.allowfilter", "true")
	botGit(t, repo, "clone", "--quiet", "--no-checkout", "--filter=blob:none", "file://"+origin, ".")
	blob := botGit(t, origin, "rev-parse", "HEAD:file")

	err := gitIn(repo, io.Discard, "cat-file", "blob", blob)

	require.Error(t, err)
}

// fetching is a repository of a home and a bundle of one commit past its
// main, with that commit.
func fetching(t *testing.T, change func(work string)) (FetchRequest, string) {
	t.Helper()
	home := t.TempDir()
	repo, work := filepath.Join(home, "repo"), filepath.Join(t.TempDir(), "work")
	require.NoError(t, os.MkdirAll(repo, 0o700))
	botGit(t, repo, "init", "--quiet", "-b", "main")
	put(t, filepath.Join(repo, "file"), "one\n")
	botGit(t, repo, "add", "file")
	botGit(t, repo, "commit", "--quiet", "-m", "one")
	botGit(t, home, "clone", "--quiet", repo, work)
	change(work)
	file := filepath.Join(t.TempDir(), "bundle")
	botGit(t, work, "bundle", "create", "--quiet", file, "main")

	return FetchRequest{
		Home: home, Folder: "repo", Bundle: file, Branch: "main", Commit: botGit(t, work, "rev-parse", "HEAD"),
		As: "worker/w-1", Check: filepath.Join(t.TempDir(), "objects"), MaxBytes: 1 << 20,
	}, repo
}

func TestFetchBranch_ASubmodulesNewCommitDoesNotEndIt(t *testing.T) {
	lib := t.TempDir()
	botGit(t, lib, "init", "--quiet", "-b", "main")
	botGit(t, lib, "commit", "--quiet", "--allow-empty", "-m", "lib")
	home := t.TempDir()
	repo, work := filepath.Join(home, "repo"), filepath.Join(t.TempDir(), "work")
	require.NoError(t, os.MkdirAll(repo, 0o700))
	botGit(t, repo, "init", "--quiet", "-b", "main")
	botGit(t, repo, "submodule", "add", "--quiet", lib, "lib")
	botGit(t, repo, "commit", "--quiet", "-m", "with lib")
	require.NoError(t, os.RemoveAll(lib))
	botGit(t, home, "clone", "--quiet", repo, work)
	botGit(t, work, "update-index", "--cacheinfo", "160000,"+botGit(t, repo, "rev-parse", "HEAD")+",lib")
	botGit(t, work, "commit", "--quiet", "-m", "move lib")
	file := filepath.Join(t.TempDir(), "bundle")
	botGit(t, work, "bundle", "create", "--quiet", file, "main")

	answer, err := fetchBranch(FetchRequest{
		Home: home, Folder: "repo", Bundle: file, Branch: "main", Commit: botGit(t, work, "rev-parse", "HEAD"),
		As: "worker/w-1", Check: filepath.Join(t.TempDir(), "objects"), MaxBytes: 1 << 20,
	})

	require.NoError(t, err)
	assert.Empty(t, answer.Refused)
}

func TestFetchBranch_RefusesABundleWithABadObject(t *testing.T) {
	req, repo := fetching(t, func(work string) {
		blob := botGit(t, work, "rev-parse", "HEAD:file")
		tree := gitFed(t, work, "100644 blob "+blob+"\t.git\n", "mktree")
		commit := botGit(t, work, "commit-tree", tree, "-p", "HEAD", "-m", "bad")
		botGit(t, work, "update-ref", "refs/heads/main", commit)
	})

	answer, err := fetchBranch(req)

	require.NoError(t, err)
	assert.Equal(t, RefusedBadObject, answer.Refused)
	assert.Empty(t, botGit(t, repo, "for-each-ref", "refs/heads/worker"))
}

func TestFetchBranch_MovesNoBranchThatARebaseOrABisectHolds(t *testing.T) {
	for file, name := range map[string]string{
		"rebase-merge/head-name": "refs/heads/worker/w-1",
		"rebase-apply/head-name": "refs/heads/worker/w-1",
		"BISECT_START":           "worker/w-1",
	} {
		t.Run(file, func(t *testing.T) {
			req, repo := fetching(t, func(work string) { botGit(t, work, "commit", "--quiet", "--allow-empty", "-m", "two") })
			botGit(t, repo, "branch", "worker/w-1", "main")
			put(t, filepath.Join(repo, ".git", file), name+"\n")

			answer, err := fetchBranch(req)

			require.NoError(t, err)
			assert.Equal(t, RefusedCheckedOut, answer.Refused)
		})
	}
}

// Only the two steps that fetch from the bundle may use a transport.
func TestGitCommand_FetchesInTheStepsThatFetchAlone(t *testing.T) {
	allowed := func(args ...string) string {
		var last string
		for _, v := range gitCommand(t.TempDir(), args...).Env {
			if s, ok := strings.CutPrefix(v, "GIT_ALLOW_PROTOCOL="); ok {
				last = s
			}
		}

		return last
	}

	for _, step := range []string{"rev-parse", "bundle", "rev-list", "ls-tree", "config", "checkout"} {
		assert.Equal(t, "none", allowed(step), step)
	}
	assert.Equal(t, "file", allowed("clone"))
	assert.Equal(t, "file", allowed("fetch"))
}
