package guest

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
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
