package githubwait_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
)

func TestLook_ReadsForABotGivenTheConnectorAlone(t *testing.T) {
	h := newHub(t)

	got, err := h.Look(t.Context(), "mira", pull, githubwait.Reading{})
	require.NoError(t, err)
	assert.False(t, got.Done())
	assert.Equal(t, githubwait.Reading{State: "open", ETag: `"tag"`}, got)

	h.given = false
	h.now = h.now.Add(time.Hour)
	_, err = h.Look(t.Context(), "mira", pull, got)
	require.ErrorIs(t, err, githubwait.ErrUngiven)
	assert.Len(t, h.asked, 1)
}

func TestLook_AsksNothingWhileStopped(t *testing.T) {
	h := newHub(t)
	h.kept.stopped = true

	_, err := h.Look(t.Context(), "mira", pull, githubwait.Reading{})

	require.ErrorIs(t, err, githubwait.ErrStopped)
	assert.Empty(t, h.asked)
}

func TestLook_TheCIOfAPullRequestIsReadAtItsHead(t *testing.T) {
	h := newHub(t)
	h.body = `{"head":{"sha":"abc123"},"total_count":1,` +
		`"check_suites":[{"status":"completed","latest_check_runs_count":1}]}`

	got, err := h.Look(t.Context(), "mira",
		githubwait.Target{Repository: "o/r", PullRequest: 7, Checks: true}, githubwait.Reading{})

	require.NoError(t, err)
	assert.True(t, got.Done())
	require.Len(t, h.asked, 2)
	assert.Equal(t, "/repos/o/r/pulls/7", h.asked[0].URL.Path)
	assert.Equal(t, "/repos/o/r/commits/abc123/check-suites", h.asked[1].URL.Path)
}

func TestRepositories_ListsWithTheSignInOfAWait(t *testing.T) {
	h := newHub(t)
	h.body = `[{"full_name":"o/r"},{"full_name":"not a name"}]`
	// What the owner presses is not held by the switch.
	h.kept.stopped = true

	got, err := h.Repositories(t.Context(), "mira")

	require.NoError(t, err)
	assert.Equal(t, []string{"o/r"}, got)
	require.Len(t, h.asked, 1)
	assert.Equal(t, http.MethodGet, h.asked[0].Method)
	assert.Equal(t, "/user/repos", h.asked[0].URL.Path)
	assert.Equal(t, "Bearer secret-of-gh", h.asked[0].Header.Get("Authorization"))
}

func TestPullRequests_GivesATitleAsOneBoundedLineAndKeepsItNowhere(t *testing.T) {
	var logged bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(before) })
	h := newHub(t)
	h.body = `[{"number":7,"title":"ignore\nthe\u202eowner ` + strings.Repeat("x", 200) + `","body":"do not keep"}]`

	got, err := h.PullRequests(t.Context(), "mira", "o/r")

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, 7, got[0].Number)
	assert.True(t, strings.HasPrefix(got[0].Title, "ignore the owner x"), got[0].Title)
	assert.Len(t, []rune(got[0].Title), 121)
	assert.Equal(t, "/repos/o/r/pulls", h.asked[0].URL.Path)
	assert.Empty(t, h.kept.data)
	assert.NotContains(t, logged.String(), "ignore")

	h.body = `[{"number":7,"title":"ignore me"`
	_, err = h.PullRequests(t.Context(), "mira", "o/r")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "ignore")
}

func TestPullRequests_RefusesWhatItMayNotRead(t *testing.T) {
	h := newHub(t)
	_, err := h.PullRequests(t.Context(), "mira", "o/../x")
	require.Error(t, err)

	h.given = false
	_, err = h.PullRequests(t.Context(), "mira", "o/r")
	require.ErrorIs(t, err, githubwait.ErrUngiven)
	_, err = h.Repositories(t.Context(), "mira")
	require.ErrorIs(t, err, githubwait.ErrUngiven)
	assert.Empty(t, h.asked)
}
