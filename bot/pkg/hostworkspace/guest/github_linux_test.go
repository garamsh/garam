package guest

import (
	"encoding/base64"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
		MaxBytes: 1 << 20, MinFree: 1,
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
		URL: src, Out: filepath.Join(dir, "bundle"), Work: work, MaxBytes: 64, MinFree: 1,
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
