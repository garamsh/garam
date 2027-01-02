package place_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/githubread"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func TestGitHub_FetchesAndPushesForTheBot(t *testing.T) {
	daemon := serveFiling(t)
	client := place.New(nil)
	const at = "POST /daemon/v1alpha1/objects/Bot/fix/github/"

	daemon.status, daemon.answer = http.StatusOK, `{"defaultBranch":"main","commit":"c1"}`
	fetched, err := client.FetchGitHub(t.Context(), "fix", githubread.Fetch{
		Folder: "r", Repository: "o/r", Branches: []string{"dev"},
	}, "t")
	require.NoError(t, err)
	assert.Equal(t, "main", fetched.DefaultBranch)
	pushed, err := client.PushGitHub(t.Context(), "fix", githubread.Push{
		Folder: "r", Repository: "o/r", Branch: "h", Commit: "c1",
	}, "t")
	require.NoError(t, err)
	assert.Equal(t, "c1", pushed.Commit)

	assert.Equal(t, []string{
		at + `fetch {"folder":"r","repository":"o/r","branches":["dev"],"token":"t"}`,
		at + `push {"folder":"r","repository":"o/r","branch":"h","commit":"c1","token":"t"}`,
	}, daemon.asked)
}

// A push that ends with no code of GIT-6 may have been made, and no
// refusal has the request sent again with a newer sign-in.
func TestGitHub_TellsARefusedPushFromOneThatMayHaveBeenMade(t *testing.T) {
	daemon := serveFiling(t)
	client := place.New(nil)
	for _, c := range []struct {
		status    int
		code      string
		unsettled bool
	}{
		{http.StatusForbidden, v1alpha1.ErrGitHubRefused, false},
		{http.StatusConflict, v1alpha1.ErrGitHubPushRejected, false},
		{http.StatusConflict, v1alpha1.ErrGitHubDefaultBranch, false},
		{http.StatusConflict, v1alpha1.ErrFolderChanged, false},
		{http.StatusConflict, v1alpha1.ErrBranchCheckedOut, false},
		{http.StatusBadRequest, v1alpha1.ErrInvalidRequest, false},
		{http.StatusNotFound, v1alpha1.ErrNotFound, false},
		{http.StatusBadGateway, v1alpha1.ErrGitHubUnreachable, true},
		{http.StatusBadRequest, "", true},
		{http.StatusInternalServerError, "internal", true},
	} {
		daemon.status, daemon.answer = c.status, `{"error":"`+c.code+`"}`

		_, pushing := client.PushGitHub(t.Context(), "fix", githubread.Push{}, "t")
		_, fetching := client.FetchGitHub(t.Context(), "fix", githubread.Fetch{}, "t")

		require.Error(t, pushing, c.code)
		require.Error(t, fetching, c.code)
		assert.Equal(t, c.unsettled, errors.Is(pushing, githubread.ErrUnsettled), c.code)
		assert.NotErrorIs(t, fetching, githubread.ErrUnsettled, "a fetch leaves nothing to look at")
		assert.NotErrorIs(t, pushing, connectors.ErrSignInAgain, c.code)
	}
}
