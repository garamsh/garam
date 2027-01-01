package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// coworkAPI is the platform's Cowork routes as far as the desktop
// reaches them: an organization's node list by the drawer asked for, two
// pages at the top; a node made; a bot read check of page "p", denied
// for "rev"; and a purge, refused for "m". The
// sign-in routes are shopAPI's.
type coworkAPI struct {
	// drafted is each page asked to be made, as sent.
	drafted []map[string]any
	bare    bool
	// placed is the bots on a cluster the person may chat with; nil
	// refuses the list.
	placed []any
	// noTree is a server from before the tree, which also says nothing of
	// drawers.
	noTree bool
	// renamed is a server that says `folders` and no more `drawers`.
	renamed bool
	signIn  shopAPI
	created string
	// The bodies the page's shares were set with, in order.
	shared  []string
	changed string
	checked []string
	// The query strings the page search was asked with.
	searched []url.Values
}

func orgPage(id, parent, title string) map[string]any {
	out := map[string]any{"id": id, "title": title, "kind": "page", "properties": map[string]any{},
		"sheet": map[string]any{"properties": []any{}, "views": []any{}}, "position": "m", "access": map[string]any{"role": "edit", "own": false},
		"author": "grn:u", "editor": "grn:u", "version": 3, "size": 0, "createdAt": placedAt, "changedAt": placedAt}
	if parent != "" {
		out["parent"] = parent
	}
	return out
}

func reservedPage(id string) map[string]any {
	out := orgPage(id, "", "memory")
	out["reserved"] = "memory"
	return out
}

func node(id, path, parent, name, typ string) map[string]any {
	return map[string]any{"id": id, "path": path, "parent": parent, "name": name, "type": typ, "properties": map[string]any{},
		"author": "grn:u", "editor": "grn:u", "version": 1, "size": 0, "createdAt": placedAt, "changedAt": placedAt}
}

func (c *coworkAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	w.Header().Set("Content-Type", "application/json")
	switch {
	case c.bare && !strings.HasPrefix(path, "/v1/auth/") && !issuertest.Handles(path):
		// A server without the route: no problem to read.
		http.NotFound(w, r)
	case strings.HasPrefix(path, "/v1/auth/") || issuertest.Handles(path):
		c.signIn.ServeHTTP(w, r)
	case r.Method == http.MethodGet && path == "/v1/orgs/acme/cowork/nodes":
		trash := node("t", ".trash", "", ".trash", "drawer")
		trash["reserved"] = "trash"
		pages := map[string]any{
			"|":       map[string]any{"nodes": []any{trash, node("a", "Plans", "", "Plans", "drawer")}, "nextPageToken": "Plans"},
			"|Plans":  map[string]any{"nodes": []any{node("b", "Notes", "", "Notes", "page")}},
			"Plans|":  map[string]any{"nodes": []any{node("c", "Plans/Q1", "Plans", "Q1", "todo")}},
			".trash|": map[string]any{"nodes": []any{}},
		}
		_ = json.NewEncoder(w).Encode(pages[r.URL.Query().Get("parent")+"|"+r.URL.Query().Get("pageToken")])
	case r.Method == http.MethodPost && path == "/v1/orgs/acme/cowork/nodes":
		body, _ := io.ReadAll(r.Body)
		c.created = string(body)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(node("n", "Plans/Kickoff", "Plans", "Kickoff", "page"))
	case r.Method == http.MethodPut && path == "/v1/orgs/acme/cowork/nodes/a/sharing":
		body, _ := io.ReadAll(r.Body)
		c.shared = append(c.shared, string(body))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"shares": []any{}, "recipients": []any{}, "listedOnly": false})
	case path == "/v1/orgs/acme/cowork/my-schedule":
		_ = json.NewEncoder(w).Encode(map[string]any{"nodes": []any{node("s", "Plans/Sync", "Plans", "Sync", "schedule")}})
	case path == "/v1/me":
		_ = json.NewEncoder(w).Encode(map[string]any{"grn": "grn:user:u-1", "nickname": "sam"})
	case path == "/v1/orgs/acme/members":
		_ = json.NewEncoder(w).Encode([]any{
			map[string]any{"userGrn": "grn:user:u-1", "role": "owner", "since": placedAt, "nickname": "sam"},
			map[string]any{"userGrn": "grn:user:u-9", "role": "member", "since": placedAt},
		})
	case path == "/v1/orgs/acme/chat/bots" && c.placed != nil:
		_ = json.NewEncoder(w).Encode(map[string]any{"bots": c.placed})
	case path == "/v1/orgs/acme/registered-bots":
		_ = json.NewEncoder(w).Encode(map[string]any{"bots": []any{map[string]any{
			"grn": "grn:acme:bot:loa", "name": "Loa", "createdAt": placedAt, "state": "active", "startedBy": "owner",
			"owner": map[string]any{"grn": "grn:user:u-1", "name": "sam"},
		}}})
	case r.Method == http.MethodPost && path == "/v1/orgs/acme/cowork/nodes/p/bot-read-checks":
		body, _ := io.ReadAll(r.Body)
		c.checked = append(c.checked, string(body))
		decision := "allow"
		if strings.Contains(string(body), "rev") {
			decision = "deny"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"decision": decision})
	case path == "/v1/orgs/acme/cowork/nodes/n/purge":
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && path == "/v1/orgs/acme/cowork/page-search":
		c.searched = append(c.searched, r.URL.Query())
		_ = json.NewEncoder(w).Encode(map[string]any{"pages": []any{reservedPage("m"), orgPage("c", "a", "Q1")}})
	case r.Method == http.MethodGet && path == "/v1/orgs/acme/cowork/templates":
		page := `{"pages":[{"id":"t1","title":"Visit","kind":"page","version":1}],"nextPageToken":"two"}`
		if r.URL.Query().Get("pageToken") == "two" {
			page = `{"pages":[{"id":"t2","title":"Weekly","kind":"page","version":1}]}`
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(page))
	case r.Method == http.MethodPost && path == "/v1/orgs/acme/cowork/pages":
		var draft map[string]any
		_ = json.NewDecoder(r.Body).Decode(&draft)
		c.drafted = append(c.drafted, draft)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"n","title":"Visit","kind":"page","version":1}`))
	case r.Method == http.MethodGet && path == "/v1/orgs/acme/cowork/page-tree":
		if c.noTree {
			http.NotFound(w, r)
			return
		}
		under := orgPage("x", "m", "Kept by a bot")
		knows := "drawers"
		if c.renamed {
			knows = "folders"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{knows: true, "pages": []any{
			orgPage("a", "", "Plans"), reservedPage("m"), orgPage("b", "", "Notes"), under, orgPage("c", "a", "Q1"),
		}})
	case r.Method == http.MethodGet && path == "/v1/orgs/acme/cowork/pages":
		levels := map[string]any{
			"|":  map[string]any{"pages": []any{orgPage("a", "", "Plans"), reservedPage("m")}, "nextPageToken": "a"},
			"|a": map[string]any{"pages": []any{orgPage("b", "", "Notes")}},
			"a|": map[string]any{"pages": []any{orgPage("c", "a", "Q1")}},
		}
		out, ok := levels[r.URL.Query().Get("parent")+"|"+r.URL.Query().Get("pageToken")]
		// An empty parent names no page, so the top is asked for by
		// sending none.
		if !ok || r.URL.Query().Has("parent") && r.URL.Query().Get("parent") == "" {
			out = map[string]any{"pages": []any{}}
		}
		_ = json.NewEncoder(w).Encode(out)
	case r.Method == http.MethodPatch && path == "/v1/orgs/acme/cowork/pages/a":
		body, _ := io.ReadAll(r.Body)
		c.changed = string(body)
		if strings.Contains(c.changed, `"Plans "`) {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "invalid_argument", "reason": "document.no_change", "detail": "this changes nothing"})
			return
		}
		_ = json.NewEncoder(w).Encode(orgPage("a", "", "Plans 2"))
	default:
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "refused", "detail": "refused here"})
	}
}

func (c *coworkAPI) client(t *testing.T) *account.Client {
	t.Helper()
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	client := account.New(newSession(t, srv.URL, srv.Client()))
	signIn(t, client, srv)
	return client
}

func TestOrgCoworkTree_WalksTheDrawersPageAfterPage(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	tree, err := c.OrgCoworkTree(t.Context(), "acme")

	require.NoError(t, err)
	paths := []string{}
	for _, n := range tree {
		paths = append(paths, n.Path)
	}
	assert.Equal(t, []string{"Plans", "Plans/Q1", "Notes"}, paths, "the trash is left out")
	assert.Equal(t, document.NodeTodo, tree[1].Type)
}

func TestCreateOrgCoworkNode_SendsTheDraftAndReadsTheNode(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	n, err := c.CreateOrgCoworkNode(t.Context(), "acme", document.NodeDraft{Parent: "Plans", Name: "Kickoff", Type: document.NodePage})

	require.NoError(t, err)
	assert.Equal(t, "Plans/Kickoff", n.Path)
	assert.JSONEq(t, `{"name":"Kickoff","parent":"Plans","type":"page"}`, api.created)
}

func TestPurgeOrgCoworkNode_ReadsARefusal(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	require.NoError(t, c.PurgeOrgCoworkNode(t.Context(), "acme", "n"))
	assert.Error(t, c.PurgeOrgCoworkNode(t.Context(), "acme", "m"))
}

func TestOrgCoworkMySchedule_ReadsTheNodes(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	mine, err := c.OrgCoworkMySchedule(t.Context(), "acme")

	require.NoError(t, err)
	require.Len(t, mine, 1)
	assert.Equal(t, document.NodeSchedule, mine[0].Type)
	_, err = c.OrgCoworkMyTodos(t.Context(), "acme")
	assert.Error(t, err, "a refusal is the error")
}

func TestOrgCoworkPeople_ListsTheMembersThenTheBots(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	people, err := c.OrgCoworkPeople(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []document.Person{
		{ID: "grn:user:u-1", Name: "sam", You: true},
		{ID: "grn:user:u-9"},
		{ID: "grn:acme:bot:loa", Name: "Loa", Bot: true},
	}, people)
}

// The server takes the GRN of a bot on a cluster as an assignee: its
// cowork_parties view holds every placed bot as an active party.
func TestOrgTaskPeople_AddsTheBotsOnAClusterOnce(t *testing.T) {
	placed := func(grn, name string) map[string]any {
		return map[string]any{"grn": grn, "name": name, "namespace": "default", "instance": "grn:acme:instance:i", "instanceName": "main"}
	}
	api := &coworkAPI{placed: []any{placed("grn:acme:iam/bot/decl-1", "Nova"), placed("grn:acme:bot:loa", "Loa")}}
	c := api.client(t)

	people, err := c.OrgTaskPeople(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []document.Person{
		{ID: "grn:user:u-1", Name: "sam", You: true},
		{ID: "grn:user:u-9"},
		{ID: "grn:acme:bot:loa", Name: "Loa", Bot: true},
		{ID: "grn:acme:iam/bot/decl-1", Name: "Nova", Bot: true},
	}, people)
	attendees, err := c.OrgCoworkPeople(t.Context(), "acme")
	require.NoError(t, err)
	assert.Len(t, attendees, 3, "a schedule is not attended by a bot on a cluster")
}

func TestOrgTaskPeople_ListsThePeopleWhereTheBotsAreNotRead(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	people, err := c.OrgTaskPeople(t.Context(), "acme")

	require.NoError(t, err)
	assert.Len(t, people, 3)
}

func TestCheckOrgCoworkBotRead_ReadsTheOrganizationsDecision(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)

	mine, err := c.CheckOrgCoworkBotRead(t.Context(), "acme", "p", "")
	require.NoError(t, err)
	assert.True(t, mine, "a personal bot acting for the person")
	registered, err := c.CheckOrgCoworkBotRead(t.Context(), "acme", "p", "rev")
	require.NoError(t, err)
	assert.False(t, registered, "a registered bot the policy denies")
	require.Len(t, api.checked, 2)
	assert.JSONEq(t, `{}`, api.checked[0], "no bot is named for the person's own")
	assert.JSONEq(t, `{"bot":"rev"}`, api.checked[1])

	_, err = c.CheckOrgCoworkBotRead(t.Context(), "acme", "m", "rev")
	assert.True(t, errorx.IsKind(err, errorx.KindPermissionDenied), "a refusal is the organization's: %v", err)
}

func TestSetOrgCoworkShares_SaysTheNarrowingOnlyWhereItIsGiven(t *testing.T) {
	api := &coworkAPI{}
	c := api.client(t)
	narrowed := false

	_, err := c.SetOrgCoworkShares(t.Context(), "acme", "a", nil, nil)
	require.NoError(t, err)
	_, err = c.SetOrgCoworkShares(t.Context(), "acme", "a", nil, &narrowed)
	require.NoError(t, err)

	require.Len(t, api.shared, 2)
	assert.JSONEq(t, `{"shares":[]}`, api.shared[0])
	assert.JSONEq(t, `{"shares":[],"listedOnly":false}`, api.shared[1])
}
