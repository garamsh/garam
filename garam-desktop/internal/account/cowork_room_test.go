package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/session"
)

// roomAPI is the platform's chat room routes as far as the desktop
// reaches them: room r with a person and a bot and a meeting on, its
// messages by the page asked for, and a meeting started. The sign-in
// routes are shopAPI's.
type roomAPI struct {
	signIn  shopAPI
	started string
	before  string
}

func (c *roomAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	w.Header().Set("Content-Type", "application/json")
	meeting := map[string]any{
		"id": "m", "room": "r", "page": "p", "pagePath": "Meetings/Sync", "name": "Sync", "noteTaker": "grn:acme/iam/bot/rev",
		"startedBy": "grn:root/iam/user/ada", "startedAt": placedAt,
	}
	switch {
	case strings.HasPrefix(path, "/v1/auth/"):
		c.signIn.ServeHTTP(w, r)
	case r.Method == http.MethodGet && path == "/v1/orgs/acme/cowork/nodes/r/room":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"members": []any{
				map[string]any{"id": "grn:root/iam/user/ada", "name": "Ada", "bot": false},
				map[string]any{"id": "grn:acme/iam/bot/rev", "name": "Reviewer", "bot": true},
			},
			"live": meeting, "meetings": []any{meeting}, "joinable": []any{},
		})
	case r.Method == http.MethodGet && path == "/v1/orgs/acme/cowork/nodes/r/room/messages":
		c.before = r.URL.Query().Get("pageToken")
		_ = json.NewEncoder(w).Encode(map[string]any{"messages": []any{
			map[string]any{"id": "1", "sender": "grn:acme/iam/bot/rev", "body": "on it", "sentAt": placedAt},
		}, "nextPageToken": "7"})
	case r.Method == http.MethodGet && path == "/v1/orgs/acme/cowork/nodes/p/backlinks":
		_ = json.NewEncoder(w).Encode(map[string]any{"nodes": []any{node("n", "Ops/Room", "Ops", "Room", "chat_room")}})
	case r.Method == http.MethodPost && path == "/v1/orgs/acme/cowork/nodes/r/room/meetings":
		body, _ := io.ReadAll(r.Body)
		c.started = string(body)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(meeting)
	default:
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "refused", "detail": "refused here"})
	}
}

func (c *roomAPI) client(t *testing.T) *account.Client {
	t.Helper()
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	client := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	_, err = client.StartSignIn(t.Context())
	require.NoError(t, err)
	require.NoError(t, client.FinishSignIn(t.Context()))
	return client
}

func TestOrgCoworkRoom_ReadsPeopleBotsAndTheMeetingOn(t *testing.T) {
	c := (&roomAPI{}).client(t)

	room, err := c.OrgCoworkRoom(t.Context(), "acme", "r")

	require.NoError(t, err)
	require.Len(t, room.Members, 2)
	assert.True(t, room.Members[1].Bot)
	require.NotNil(t, room.Live)
	assert.Equal(t, "Meetings/Sync", room.Live.PagePath)
	assert.Equal(t, "grn:acme/iam/bot/rev", room.Live.NoteTaker)
}

func TestOrgCoworkRoomMessages_AsksForTheOlderPage(t *testing.T) {
	api := &roomAPI{}
	c := api.client(t)

	page, err := c.OrgCoworkRoomMessages(t.Context(), "acme", "r", "9")

	require.NoError(t, err)
	assert.Equal(t, "9", api.before)
	assert.Equal(t, "7", page.Next)
	require.Len(t, page.Messages, 1)
	assert.Equal(t, "on it", page.Messages[0].Body)
}

func TestStartOrgCoworkMeeting_SendsTheDraftAndRefusalsComeBack(t *testing.T) {
	api := &roomAPI{}
	c := api.client(t)
	notes := "## Notes\n"

	m, err := c.StartOrgCoworkMeeting(t.Context(), "acme", "r", document.MeetingDraft{Name: "Sync", Body: &notes, NoteTaker: "grn:acme/iam/bot/rev"})

	require.NoError(t, err)
	assert.Equal(t, "m", m.ID)
	assert.JSONEq(t, `{"name":"Sync","body":"## Notes\n","noteTaker":"grn:acme/iam/bot/rev"}`, api.started)
	_, err = c.EndOrgCoworkMeeting(t.Context(), "acme", "r", "m")
	assert.Error(t, err)
}

func TestOrgCoworkBacklinks_ReadWhatLinksANode(t *testing.T) {
	c := (&roomAPI{}).client(t)

	back, err := c.OrgCoworkBacklinks(t.Context(), "acme", "p")
	require.NoError(t, err)
	require.Len(t, back, 1)
	assert.Equal(t, "Ops/Room", back[0].Path)
	_, err = c.OrgCoworkBacklinks(t.Context(), "acme", "elsewhere")
	assert.Error(t, err, "a refusal comes back")
}
