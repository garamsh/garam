package account_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

const kai = "grn:acme/iam/bot/kai"

func said(body string) map[string]any {
	return map[string]any{"id": "m1", "body": body, "sender": kai, "sentAt": "2026-12-20T09:00:00Z"}
}

func TestMyOrgChats_ReadsEveryPageWithTheTeamsOfTheOther(t *testing.T) {
	f := newFake()
	var asked []string
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method+" "+path != "GET /v1/me/chats" {
			return false
		}
		asked = append(asked, r.URL.RawQuery)
		page := map[string]any{
			"orgs": []any{map[string]any{"org": "acme", "name": "Acme", "state": "read"}},
			"conversations": []any{map[string]any{
				"org": "acme", "orgName": "Acme", "with": kai, "group": false, "unread": 2, "last": said("done"),
				"teams": []any{map[string]any{"id": "t1", "name": "Platform"}}, "moreTeams": 1,
			}},
		}
		if r.URL.Query().Get("pageToken") == "" {
			page["nextPageToken"] = "p2"
		}
		return answer(w, 200, page)
	}
	c := signedIn(t, f)

	got, err := c.MyOrgChats(t.Context(), "", []string{"acme"})

	require.NoError(t, err)
	require.Len(t, got.Chats, 2)
	assert.Equal(t, []string{"Platform"}, got.Chats[0].Teams)
	assert.Equal(t, 1, got.Chats[0].MoreTeams)
	assert.Equal(t, 2, got.Chats[0].Unread)
	assert.Equal(t, "done", got.Chats[0].LastBody)
	require.Len(t, got.Orgs, 1)
	assert.Equal(t, []string{"", "pageToken=p2"}, asked)
}

func TestMyOrgChats_SaysAFailureOnlyWhereTheBotSaidNothingElse(t *testing.T) {
	for name, alone := range map[string]bool{"usageLimit": true, "": false} {
		f := newFake()
		f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
			if path != "/v1/me/chats" {
				return false
			}
			last := said("I looked.")
			last["failure"] = map[string]any{"reason": "usageLimit", "alone": alone}
			return answer(w, 200, map[string]any{
				"orgs": []any{map[string]any{"org": "acme", "name": "Acme", "state": "read"}},
				"conversations": []any{map[string]any{
					"org": "acme", "orgName": "Acme", "with": kai, "group": false, "unread": 1, "last": last,
					"teams": []any{}, "moreTeams": 0,
				}},
			})
		}

		got, err := signedIn(t, f).MyOrgChats(t.Context(), "", []string{"acme"})

		require.NoError(t, err)
		require.Len(t, got.Chats, 1)
		assert.Equal(t, name, got.Chats[0].LastFailure)
	}
}

func TestMyOrgChats_ReadsEachOrganizationWhereThePlatformHasNoListOfAll(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		switch path {
		case "/v1/me/chats":
			return answer(w, 404, map[string]any{"error": "not found"})
		case "/v1/orgs/acme/chat":
			return answer(w, 200, map[string]any{"conversations": []any{
				map[string]any{"with": kai, "group": false, "unread": 0, "last": said("hi")},
			}})
		case "/v1/orgs/bolt/chat":
			return answer(w, 503, map[string]any{"error": "down"})
		case "/v1/orgs/cove/chat":
			return answer(w, 403, map[string]any{"error": "no"})
		}
		return false
	}
	c := signedIn(t, f)

	got, err := c.MyOrgChats(t.Context(), "", []string{"acme", "bolt", "cove"})

	require.NoError(t, err)
	require.Len(t, got.Chats, 1)
	assert.Equal(t, "acme", got.Chats[0].Org)
	states := map[string]string{}
	for _, one := range got.Orgs {
		states[one.Org] = one.State
	}
	assert.Equal(t, map[string]string{"acme": "read", "bolt": "unavailable", "cove": "read"}, states)

	one, err := c.MyOrgChats(t.Context(), "acme", []string{"acme", "bolt"})
	require.NoError(t, err)
	require.Len(t, one.Orgs, 1)

	none, err := c.MyOrgChats(t.Context(), "bolt", nil)
	require.NoError(t, err)
	assert.Empty(t, none.Chats)
	require.Len(t, none.Orgs, 1, "a failed organization is named, to be asked again")
	assert.Equal(t, "unavailable", none.Orgs[0].State)
}

func TestMyOrgChats_SaysAnOrganizationThatDoesNotAnswerInTimeIsSlow(t *testing.T) {
	f := newFake()
	release := make(chan struct{})
	f.extra = func(w http.ResponseWriter, _ *http.Request, path string) bool {
		switch path {
		case "/v1/me/chats":
			return answer(w, 404, map[string]any{"error": "not found"})
		case "/v1/orgs/acme/chat":
			return answer(w, 200, map[string]any{"conversations": []any{
				map[string]any{"with": kai, "group": false, "unread": 0, "last": said("hi")},
			}})
		case "/v1/orgs/bolt/chat":
			<-release
			return true
		}
		return false
	}
	c := signedIn(t, f)
	t.Cleanup(func() { close(release) })
	account.SetCallLimit(c, 200*time.Millisecond)

	got, err := c.MyOrgChats(t.Context(), "", []string{"bolt", "acme"})

	require.NoError(t, err)
	require.Len(t, got.Chats, 1)
	require.Len(t, got.Orgs, 2)
	assert.Equal(t, "slow", got.Orgs[0].State)
	assert.Equal(t, "read", got.Orgs[1].State)
}

func TestMyOrgChats_AnswersAnErrorWhereTheSignInIsRefusedEverywhere(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, _ *http.Request, path string) bool {
		switch path {
		case "/v1/me/chats":
			return answer(w, 404, map[string]any{"error": "not found"})
		case "/v1/orgs/acme/chat", "/v1/orgs/bolt/chat":
			return answer(w, 401, map[string]any{"error": "expired"})
		}
		return false
	}
	c := signedIn(t, f)

	_, err := c.MyOrgChats(t.Context(), "", []string{"acme", "bolt"})

	require.Error(t, err)
}

func TestReadChat_MarksTheChatReadUpToTheMessage(t *testing.T) {
	f := newFake()
	var asked string
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method+" "+path != "POST /v1/orgs/acme/chat/read" {
			return false
		}
		asked = r.URL.Query().Get("with") + " " + r.URL.Query().Get("upTo")
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	c := signedIn(t, f)

	require.NoError(t, c.ReadChat(t.Context(), "acme", kai, "m1"))
	assert.Equal(t, kai+" m1", asked)
}
