package githubwait_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// kept is the waits, one bot's.
type kept struct {
	refuse  error
	stopped bool
	data    map[string]string
	when    message.When
	ended   map[string]string
}

func (k *kept) AddWait(_ context.Context, _, _ string, when message.When) (message.Wait, error) {
	if k.refuse != nil {
		return message.Wait{}, k.refuse
	}
	k.when, k.data["w1"] = when, when.Watch.Data
	return message.Wait{ID: "w1", For: when.Watch.About}, nil
}

func (k *kept) CancelWait(_ context.Context, _, _, id string) error {
	delete(k.data, id)
	return nil
}

func (k *kept) Watches(context.Context) ([]message.Watch, error) {
	var all []message.Watch
	for id, data := range k.data {
		if k.ended[id] == "" {
			all = append(all, message.Watch{ID: id, Bot: "mira", Data: data})
		}
	}
	return all, nil
}

func (k *kept) Watching(_ context.Context, id, data string) error {
	k.data[id] = data
	return nil
}

func (k *kept) EndWatch(_ context.Context, id, how string) error {
	k.ended[id] = how
	return nil
}

func (k *kept) StopSwitch(context.Context) (message.StopSwitch, error) {
	return message.StopSwitch{On: k.stopped}, nil
}

type signedIn struct{ refused error }

func (signedIn) List(context.Context) ([]connectors.Connector, error) {
	return []connectors.Connector{{ID: "mail"}, {ID: "gh", Provider: connectors.GitHub.Key}}, nil
}

func (s signedIn) WithToken(_ context.Context, id string, call func(connectors.Token) error) error {
	if s.refused != nil {
		return s.refused
	}
	return call(connectors.Token("secret-of-" + id))
}

// hub is a Service over a GitHub that answers status and body.
type hub struct {
	*githubwait.Service
	kept    *kept
	given   bool
	now     time.Time
	status  int
	body    string
	headers map[string]string
	asked   []*http.Request
}

func newHub(t *testing.T) *hub {
	t.Helper()
	h := &hub{
		kept:  &kept{data: map[string]string{}, ended: map[string]string{}},
		given: true, now: time.Unix(1000, 0), status: http.StatusOK,
		body: `{"state":"open","title":"do not keep","body":"do not keep"}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.asked = append(h.asked, r.Clone(context.Background()))
		for k, v := range h.headers {
			w.Header().Set(k, v)
		}
		if h.status != http.StatusOK {
			w.WriteHeader(h.status)
			return
		}
		if r.Header.Get("If-None-Match") == `"tag"` && h.headers["Unchanged"] != "" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"tag"`)
		_, _ = w.Write([]byte(h.body))
	}))
	t.Cleanup(server.Close)
	h.Service = githubwait.New(h.kept, signedIn{}, func(_ context.Context, bot, id string) (bool, error) {
		return h.given && bot == "mira" && id == "gh", nil
	}, server.URL, func() time.Time { return h.now })
	return h
}

var pull = githubwait.Target{Repository: "o/r", PullRequest: 7}

func (h *hub) wait(t *testing.T, target githubwait.Target) {
	t.Helper()
	_, err := h.Wait(t.Context(), "mira", "task", target, message.When{})
	require.NoError(t, err)
}

// sweep moves the clock on by d and looks the waits over.
func (h *hub) sweep(t *testing.T, d time.Duration) {
	t.Helper()
	h.now = h.now.Add(d)
	require.NoError(t, h.Sweep(t.Context()))
}

func TestSweep_AsksOnceAMinuteAndEndsTheWaitOnAChange(t *testing.T) {
	h := newHub(t)
	h.wait(t, pull)
	require.Len(t, h.asked, 1)
	assert.Equal(t, "/repos/o/r/pulls/7", h.asked[0].URL.Path)
	assert.Equal(t, "Bearer secret-of-gh", h.asked[0].Header.Get("Authorization"))
	assert.Equal(t, githubwait.DefaultDeadline, h.kept.when.After)
	assert.Equal(t, "pull request o/r#7", h.kept.when.Watch.About)
	assert.NotContains(t, h.kept.data["w1"], "do not keep")

	h.sweep(t, time.Minute-time.Second)
	assert.Len(t, h.asked, 1, "not within a minute of the last")

	h.headers = map[string]string{"Unchanged": "yes"}
	h.sweep(t, time.Second)
	require.Len(t, h.asked, 2)
	assert.Equal(t, `"tag"`, h.asked[1].Header.Get("If-None-Match"))
	assert.Empty(t, h.kept.ended)

	h.headers, h.body = nil, `{"state":"closed","merged":true}`
	h.sweep(t, time.Minute)
	assert.Equal(t, message.EndChanged, h.kept.ended["w1"])
}

func TestSweep_EndsAWaitForACIRunWhenEveryCheckHasFinished(t *testing.T) {
	h := newHub(t)
	h.body = `{"total_count":0,"check_runs":[]}`
	h.wait(t, githubwait.Target{Repository: "o/r", Ref: "feat/x"})
	assert.Equal(t, "/repos/o/r/commits/feat/x/check-runs", h.asked[0].URL.Path)

	h.body = `{"total_count":2,"check_runs":[{"status":"completed"},{"status":"in_progress"}]}`
	h.sweep(t, time.Minute)
	assert.Empty(t, h.kept.ended)

	h.body = `{"total_count":2,"check_runs":[{"status":"completed"},{"status":"completed"}]}`
	h.sweep(t, time.Minute)
	assert.Equal(t, message.EndChanged, h.kept.ended["w1"])
}

func TestSweep_EndsWhatCanNoLongerBeReadAndKeepsWhatMay(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		headers map[string]string
		body    string
		ended   string
	}{
		{name: "gone", status: http.StatusNotFound, ended: message.EndUnreadable},
		{name: "refused", status: http.StatusForbidden, ended: message.EndUnreadable},
		{name: "a sign-in refused", status: http.StatusUnauthorized, ended: message.EndUnreadable},
		{name: "more checks than are read", status: http.StatusOK, body: `{"total_count":101}`,
			ended: message.EndUnreadable},
		{name: "a rate limit", status: http.StatusForbidden,
			headers: map[string]string{"X-RateLimit-Remaining": "0"}},
		{name: "a secondary rate limit", status: http.StatusForbidden,
			headers: map[string]string{"Retry-After": "60"}},
		{name: "too many requests", status: http.StatusTooManyRequests},
		{name: "a server error", status: http.StatusBadGateway},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHub(t)
			h.body = `{"total_count":0,"check_runs":[]}`
			h.wait(t, githubwait.Target{Repository: "o/r", Ref: "main"})
			h.status, h.headers = tc.status, tc.headers
			if tc.body != "" {
				h.body = tc.body
			}
			h.now = h.now.Add(time.Minute)

			err := h.Sweep(t.Context())

			assert.Equal(t, tc.ended, h.kept.ended["w1"])
			assert.Equal(t, tc.ended == "", err != nil)
			h.sweep(t, time.Second)
			assert.Len(t, h.asked, 2, "no sooner again")
		})
	}
}

func TestSweep_AsksNothingForABotNoLongerGivenTheConnector(t *testing.T) {
	h := newHub(t)
	h.wait(t, pull)
	h.given = false

	h.sweep(t, time.Second)

	assert.Equal(t, message.EndUngiven, h.kept.ended["w1"])
	assert.Len(t, h.asked, 1)
}

func TestSweep_AsksNothingWhileStopped(t *testing.T) {
	h := newHub(t)
	h.wait(t, pull)
	h.kept.stopped = true

	h.sweep(t, time.Hour)

	assert.Len(t, h.asked, 1)
}

func TestWait_KeepsNoWaitItCannotWatch(t *testing.T) {
	cases := []struct {
		name  string
		set   func(h *hub)
		asked int
	}{
		{name: "a bot not given the connector", set: func(h *hub) { h.given = false }},
		{name: "a turn that may make none", set: func(h *hub) {
			h.kept.refuse = errorx.New(errorx.KindPermissionDenied, "no")
		}},
		{name: "nothing there", set: func(h *hub) { h.status = http.StatusNotFound }, asked: 1},
		{name: "merged already", set: func(h *hub) { h.body = `{"state":"closed","merged":true}` }, asked: 1},
		{name: "closed already", set: func(h *hub) { h.body = `{"state":"closed"}` }, asked: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHub(t)
			tc.set(h)

			_, err := h.Wait(t.Context(), "mira", "task", pull, message.When{})

			require.Error(t, err)
			assert.Empty(t, h.kept.data)
			assert.Len(t, h.asked, tc.asked)
		})
	}
}

func TestWait_RefusesATargetThatIsNoneOfGitHubs(t *testing.T) {
	cases := []githubwait.Target{
		{Repository: "o", PullRequest: 1},
		{Repository: "o/..", PullRequest: 1},
		{Repository: "o/r/x", PullRequest: 1},
		{Repository: "o/r"},
		{Repository: "o/r", PullRequest: 1, Ref: "main"},
		{Repository: "o/r", PullRequest: -1, Ref: "main"},
		{Repository: "o/r", Ref: "a/../../x"},
		{Repository: "o/r", Ref: "a?b"},
		{Repository: "o/r", Ref: "a b"},
	}
	for _, target := range cases {
		h := newHub(t)

		_, err := h.Wait(t.Context(), "mira", "task", target, message.When{})

		require.Error(t, err, "%+v", target)
		assert.Empty(t, h.asked, "%+v", target)
	}
}

func TestWait_SendsTheTokenNowhereAGitHubRedirects(t *testing.T) {
	var elsewhere []string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		elsewhere = append(elsewhere, r.URL.Path)
	}))
	t.Cleanup(other.Close)
	h := newHub(t)
	h.status, h.headers = http.StatusMovedPermanently, map[string]string{"Location": other.URL + "/moved"}

	_, err := h.Wait(t.Context(), "mira", "task", pull, message.When{})

	require.Error(t, err)
	assert.Empty(t, elsewhere)
}
