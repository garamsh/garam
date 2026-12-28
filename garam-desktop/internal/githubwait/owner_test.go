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

func TestRepositories_AreNotAskedForWhileGitHubSaysToWait(t *testing.T) {
	h := newHub(t)
	h.status, h.headers = http.StatusTooManyRequests, map[string]string{"Retry-After": "60"}
	_, err := h.Repositories(t.Context(), "mira")
	require.ErrorIs(t, err, githubwait.ErrLater)

	h.status, h.headers, h.body = http.StatusOK, nil, `[]`
	_, err = h.PullRequests(t.Context(), "mira", "o/r")
	require.ErrorIs(t, err, githubwait.ErrLater)
	assert.Len(t, h.asked, 1)

	h.now = h.now.Add(time.Minute)
	_, err = h.Repositories(t.Context(), "mira")
	require.NoError(t, err)
}

func TestLook_SaysWhenAFinalStateWasReached(t *testing.T) {
	merged := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	later := merged.Add(time.Hour)
	for name, c := range map[string]struct {
		target githubwait.Target
		body   string
		want   time.Time
	}{
		"merged": {target: pull, body: `{"state":"closed","merged":true,"merged_at":"2026-12-20T09:00:00Z"}`, want: merged},
		"closed": {target: pull, body: `{"state":"closed","closed_at":"2026-12-20T09:00:00Z"}`, want: merged},
		"CI, its last suite": {
			target: githubwait.Target{Repository: "o/r", Ref: "main"},
			body: `{"total_count":2,"check_suites":[` +
				`{"status":"completed","latest_check_runs_count":1,"updated_at":"2026-12-20T10:00:00Z"},` +
				`{"status":"completed","latest_check_runs_count":1,"updated_at":"2026-12-20T09:00:00Z"}]}`,
			want: later,
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			h.body = c.body

			got, err := h.Look(t.Context(), "mira", c.target, githubwait.Reading{})

			require.NoError(t, err)
			assert.True(t, got.Done())
			assert.Equal(t, c.want, got.Ended)
		})
	}
}
