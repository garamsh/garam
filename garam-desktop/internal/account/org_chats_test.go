package account_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	c, _ := signedIn(t, f)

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
	c, _ := signedIn(t, f)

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

	_, err = c.MyOrgChats(t.Context(), "bolt", nil)
	require.Error(t, err, "where every organization read failed there is no list")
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
	c, _ := signedIn(t, f)

	require.NoError(t, c.ReadChat(t.Context(), "acme", kai, "m1"))
	assert.Equal(t, kai+" m1", asked)
}
