package account_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

const slackLinkPath = "/v1/orgs/acme/slack/link"

// The person's own link is read with how their last try went, and a try
// this app does not know the state of is passed on as it is (ADR-0485
// decision 3).
func TestSlackLink_ReadsTheLinkAndTheLastTry(t *testing.T) {
	var body map[string]any
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		return r.Method+" "+path == "GET "+slackLinkPath && answer(w, 200, body)
	}
	c := signedIn(t, f)
	for name, one := range map[string]struct {
		body map[string]any
		want account.SlackLink
	}{
		"no workspace": {map[string]any{"connected": false}, account.SlackLink{}},
		"not linked":   {map[string]any{"connected": true}, account.SlackLink{Connected: true}},
		"linked": {map[string]any{"connected": true, "linked": map[string]any{"name": "sam", "at": "2027-01-01T00:00:00Z"}},
			account.SlackLink{Connected: true, Linked: true, Name: "sam"}},
		"failed": {map[string]any{"connected": true, "lastTry": map[string]any{"id": "t1", "startedAt": "2027-01-01T00:00:00Z",
			"state": "failed", "reason": "slack_account_taken"}},
			account.SlackLink{Connected: true, Try: &account.SlackTry{ID: "t1", State: "failed", Reason: "slack_account_taken"}}},
		"a later state": {map[string]any{"connected": true, "lastTry": map[string]any{"id": "t2", "startedAt": "2027-01-01T00:00:00Z",
			"state": "held"}},
			account.SlackLink{Connected: true, Try: &account.SlackTry{ID: "t2", State: "held"}}},
	} {
		body = one.body
		got, err := c.SlackLink(t.Context(), "acme")
		require.NoError(t, err, name)
		assert.Equal(t, one.want, got, name)
	}
}

func TestEndSlackLink_EndsItAndAnswersARefusal(t *testing.T) {
	status := http.StatusNoContent
	ended := 0
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method+" "+path != "DELETE "+slackLinkPath {
			return false
		}
		ended++
		if status == http.StatusNoContent {
			w.WriteHeader(status)
			return true
		}
		return answer(w, status, map[string]any{"error": "down"})
	}
	c := signedIn(t, f)

	require.NoError(t, c.EndSlackLink(t.Context(), "acme"))
	status = http.StatusServiceUnavailable
	require.Error(t, c.EndSlackLink(t.Context(), "acme"))
	assert.Equal(t, 2, ended)
}
