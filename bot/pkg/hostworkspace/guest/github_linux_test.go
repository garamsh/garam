package guest

import (
	"encoding/base64"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGitHubDownload_GivesTheSignInToTheRemoteAndAnswersNoneOfItsWords(t *testing.T) {
	var got string
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		http.Error(w, "words another person wrote", http.StatusForbidden)
	}))
	defer remote.Close()
	t.Setenv("GIT_SSL_NO_VERIFY", "1")
	t.Setenv("NO_PROXY", "127.0.0.1")
	dir := t.TempDir()

	answer, err := githubDownload(GitHubDownloadRequest{
		URL: remote.URL + "/o/r.git", Token: "t0ken", Out: filepath.Join(dir, "bundle"), Work: filepath.Join(dir, "work"),
		MaxBytes: 1 << 20, MinFree: 1, Branches: []string{"main"},
	})

	require.NoError(t, err)
	assert.Equal(t, GitHubDownloadAnswer{Refused: RefusedGitHubRefused}, answer)
	assert.Equal(t, "Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:t0ken")), got)
}

func TestGitHubApplyAndUpload_RefuseABundleWithABadObject(t *testing.T) {
	src := t.TempDir()
	botGit(t, src, "init", "--quiet", "-b", "main")
	put(t, filepath.Join(src, "f"), "x")
	blob := botGit(t, src, "hash-object", "-w", "f")
	tree := gitFed(t, src, "100644 blob "+blob+"\t.git\n", "mktree")
	botGit(t, src, "update-ref", "refs/heads/main", botGit(t, src, "commit-tree", "-m", "bad", tree))
	bundle := filepath.Join(t.TempDir(), "b")
	botGit(t, src, "bundle", "create", "--quiet", bundle, "refs/heads/main")
	home := t.TempDir()

	applied, err := githubApply(GitHubApplyRequest{
		Home: home, Folder: "r", Bundle: bundle, Origin: "https://github.com/o/r.git", Temp: ".clone-x",
		DefaultBranch: "main", MaxBytes: 1 << 20,
	})

	require.NoError(t, err)
	assert.Equal(t, RefusedBadObject, applied.Refused)
	left, err := os.ReadDir(home)
	require.NoError(t, err)
	assert.Empty(t, left)

	sent, err := githubUpload(GitHubUploadRequest{
		URL: filepath.Join(home, "none"), Bundle: bundle, Branch: "main", Work: filepath.Join(t.TempDir(), "w"),
		MaxBytes: 1 << 20,
	})

	require.NoError(t, err)
	assert.Equal(t, RefusedBadObject, sent.Refused)
}

// The download stops at the limit, not once the whole repository is on the disk.
func TestGitHubDownload_WritesNoFilePastItsLimit(t *testing.T) {
	src := t.TempDir()
	botGit(t, src, "init", "--quiet", "-b", "main")
	put(t, filepath.Join(src, "f"), "x")
	botGit(t, src, "add", "f")
	botGit(t, src, "commit", "--quiet", "-m", "one")
	dir := t.TempDir()
	work := filepath.Join(dir, "work")

	answer, err := githubDownload(GitHubDownloadRequest{
		URL: src, Out: filepath.Join(dir, "bundle"), Work: work, MaxBytes: 64, MinFree: 1, Branches: []string{"main"},
	})

	require.NoError(t, err)
	assert.Equal(t, RefusedTooLarge, answer.Refused)
	require.NoError(t, filepath.WalkDir(filepath.Join(work, "objects"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err == nil {
			assert.LessOrEqual(t, info.Size(), int64(64), path)
		}
		return err
	}))
}

// The programs git starts with the sign-in in their environment leave no core of it.
func TestRemoteGit_GivesNoProgramACoreToLeave(t *testing.T) {
	dir := t.TempDir()
	botGit(t, dir, "init", "--quiet")

	out, refused, err := remoteGit(dir, dir, "t", 1<<20, "-c", "alias.x=!cat /proc/self/limits /proc/self/status", "x")

	require.NoError(t, err)
	require.Empty(t, refused)
	// One, or none where none is all this process was given.
	var held syscall.Rlimit
	require.NoError(t, syscall.Getrlimit(syscall.RLIMIT_CORE, &held))
	assert.Regexp(t, fmt.Sprintf(`Max core file size\s+%[1]d\s+%[1]d\s`, min(held.Max, 1)), out)
	ignored := regexp.MustCompile(`SigIgn:\s+([0-9a-f]+)`).FindStringSubmatch(out)
	require.NotNil(t, ignored)
	mask, err := strconv.ParseUint(ignored[1], 16, 64)
	require.NoError(t, err)
	assert.NotZero(t, mask&(1<<(uint(syscall.SIGXFSZ)-1)), "a write past the limit is to fail, not to end the program")
}

func TestRemoteGit_FollowsNoRedirect(t *testing.T) {
	var elsewhere atomic.Bool
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if after, ok := strings.CutPrefix(r.URL.Path, "/o/r.git"); ok {
			http.Redirect(w, r, "/o/other.git"+after+"?"+r.URL.RawQuery, http.StatusMovedPermanently)
			return
		}
		elsewhere.Store(true)
		http.NotFound(w, r)
	}))
	defer remote.Close()
	t.Setenv("GIT_SSL_NO_VERIFY", "1")
	t.Setenv("NO_PROXY", "127.0.0.1")
	dir := t.TempDir()
	botGit(t, dir, "init", "--quiet", "--bare")
	address := remote.URL + "/o/r.git"

	_, _, _ = remoteGit(dir, address, "t", 0, "ls-remote", "--", address)

	assert.False(t, elsewhere.Load())
}

// bundledTwice is a bundle of the branch main at a second commit, and the first.
func bundledTwice(t *testing.T) (bundle, first, second string) {
	t.Helper()
	src := t.TempDir()
	botGit(t, src, "init", "--quiet", "-b", "main")
	put(t, filepath.Join(src, "f"), "x")
	botGit(t, src, "add", "f")
	botGit(t, src, "commit", "--quiet", "-m", "one")
	first = botGit(t, src, "rev-parse", "HEAD")
	botGit(t, src, "commit", "--quiet", "--allow-empty", "-m", "two")
	second = botGit(t, src, "rev-parse", "HEAD")
	bundle = filepath.Join(t.TempDir(), "b")
	botGit(t, src, "bundle", "create", "--quiet", bundle, "refs/heads/main")

	return bundle, first, second
}

func TestGitHubUpload_RefusesABranchThatMovedSinceItsCommitWasRead(t *testing.T) {
	bundle, first, _ := bundledTwice(t)
	remote := t.TempDir()
	botGit(t, remote, "init", "--quiet", "--bare")

	sent, err := githubUpload(GitHubUploadRequest{
		URL: remote, Bundle: bundle, Branch: "main", Commit: first,
		Work: filepath.Join(t.TempDir(), "w"), MaxBytes: 1 << 20,
	})

	require.NoError(t, err)
	assert.Equal(t, RefusedGitHubPushRejected, sent.Refused)
	assert.Empty(t, botGit(t, remote, "for-each-ref"))
}

func TestGitHubApply_LeavesNothingOfACloneThatFailed(t *testing.T) {
	bundle, _, _ := bundledTwice(t)
	home := t.TempDir()

	_, err := githubApply(GitHubApplyRequest{
		Home: home, Folder: "r", Bundle: bundle, Origin: "https://github.com/o/r.git", Temp: ".clone-x",
		DefaultBranch: "none", MaxBytes: 1 << 20,
	})

	require.Error(t, err)
	left, err := os.ReadDir(home)
	require.NoError(t, err)
	assert.Empty(t, left)
}
