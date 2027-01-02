package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"net/http/httptest"
	"net/url"
	"strconv"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session/issuertest"
)

const newTask = "7b0c6c1e-2f63-4a55-9a3d-4c2f9c6b1a10"

// workAPI is garam's task operations as far as the desktop reaches them:
// organization acme's task "t", a move refused as made over another, and
// the person's tasks on two pages.
type workAPI struct {
	signIn shopAPI
	asked  []string
	// queried is the queries of the lists of acme's tasks.
	queried []url.Values
	// endless answers a next page of the questions every time.
	endless bool
	// assignee, where given, is the assignee of task "a" in the list.
	assignee string
	// start, where given, is the start of task "a" in the list.
	start map[string]any
	// unshared answers a new task with a page its assignee cannot read.
	unshared bool
	// closed adds to the list of tasks, and to the Inbox, cove and dune
	// that neither could read: cove's tasks are being moved.
	closed bool
	// none answers the lists of every organization as ones that read
	// none, cove being moved.
	none bool
}

func apiPerson(name string) map[string]any {
	return map[string]any{"grn": "grn:user:" + name, "name": name}
}

func workTask(id string) map[string]any {
	return map[string]any{"id": id, "org": "acme", "orgName": "Acme", "title": "Plans", "status": "todo",
		"stage": "yours", "assignee": apiPerson("u-1"), "requestedBy": apiPerson("u-9"),
		"moves": []any{"start"}, "links": []any{"page:acme/d"}, "version": 3, "writes": true, "due": "2026-12-31",
		"last": map[string]any{"id": "m2", "by": apiPerson("u-9"), "at": placedAt, "move": "assign", "status": "todo"}}
}

func (a *workAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	if strings.HasPrefix(path, "/v1/auth/") || issuertest.Handles(path) {
		a.signIn.ServeHTTP(w, r)
		return
	}
	body, _ := io.ReadAll(r.Body)
	asked := path
	// What a DELETE is over is in its query.
	if r.Method == http.MethodDelete && r.URL.RawQuery != "" {
		asked += "?" + r.URL.RawQuery
	}
	a.asked = append(a.asked, strings.TrimSpace(r.Method+" "+asked+" "+string(body)))
	answer := func(status int, out any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(out)
	}
	move := func(id string) map[string]any {
		return map[string]any{"id": id, "move": "assign", "at": placedAt, "status": "todo"}
	}
	comment := func(id string) map[string]any {
		return map[string]any{"id": id, "body": id, "by": apiPerson("u-9"), "at": placedAt}
	}
	first := r.URL.Query().Get("pageToken") == ""
	switch {
	case path == "/v1/me/inbox" && r.Method == http.MethodGet && !a.none:
		row := func(id string) map[string]any {
			return map[string]any{"id": id, "org": "acme", "at": placedAt, "kind": "task", "link": "grn:acme/iam/task/" + id,
				"of": map[string]any{"type": "move", "id": "m", "move": "assign"}, "turn": "yours", "reply": "comment",
				"from": map[string]any{"id": "u-9", "name": "u-9", "bot": false, "standing": "in_org"}}
		}
		// The contract's `more` is the links with older rows.
		out := map[string]any{"rows": []any{row("r2")}, "yours": 2, "unread": 1,
			"more": []any{"grn:acme/iam/task/r2"}, "outsideOrgs": "slow"}
		if first {
			out["rows"], out["nextPageToken"] = []any{row("r1")}, "r1"
			out["more"], out["outsideOrgs"] = []any{"grn:acme/iam/task/r1"}, "read"
		}
		if a.closed {
			out["orgs"] = closedOrgs()
		}
		answer(http.StatusOK, out)
	case a.none && (path == "/v1/me/tasks" || path == "/v1/me/inbox"):
		w.WriteHeader(http.StatusServiceUnavailable)
	case path == "/v1/orgs":
		answer(http.StatusOK, map[string]any{"organizations": []any{
			map[string]any{"grn": "grn:root/iam/org/cove", "name": "Cove"},
			map[string]any{"grn": "grn:root/iam/org/dune", "name": "Dune"},
		}})
	case path == "/v1/me/inbox" || path == "/v1/me/inbox/marks":
		w.WriteHeader(http.StatusNoContent)
	case path == "/v1/me/tasks":
		out := map[string]any{"tasks": []any{workTask("b")}}
		if first {
			one := workTask("a")
			if a.assignee != "" {
				one["assignee"] = map[string]any{"id": a.assignee, "name": "Me", "bot": false}
			}
			if a.start != nil {
				one["start"] = a.start
			}
			out["tasks"], out["nextPageToken"] = []any{one}, "a"
		}
		// acme answers the first page and not the second.
		state := map[bool]string{true: "read", false: "slow"}[first]
		out["orgs"] = []any{map[string]any{"org": "acme", "name": "Acme", "state": state}}
		if a.closed {
			out["orgs"] = closedOrgs()
		}
		answer(http.StatusOK, out)
	case path == "/v1/orgs/cove/tasks" && r.Method == http.MethodGet:
		w.Header().Set("Content-Type", "application/problem+json")
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"kind": "unavailable", "reason": "cowork.tasks_moving", "status": 503, "detail": "moving"})
	case path == "/v1/orgs/acme/tasks/t" && r.Method == http.MethodGet:
		answer(http.StatusOK, workTask("t"))
	case path == "/v1/orgs/acme/tasks/t" && r.Method == http.MethodPatch:
		answer(http.StatusOK, workTask("t"))
	case path == "/v1/orgs/acme/tasks/t/links" && r.Method == http.MethodDelete:
		answer(http.StatusOK, workTask("t"))
	case path == "/v1/orgs/acme/tasks/t/comments/"+newTask && r.Method == http.MethodPatch:
		answer(http.StatusOK, comment(newTask))
	case path == "/v1/orgs/acme/tasks/t/comments/"+newTask && r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case path == "/v1/orgs/acme/tasks/t/errand" && r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case path == "/v1/orgs/acme/tasks/t/moves" && r.Method == http.MethodGet:
		out := map[string]any{"moves": []any{move("m1")}}
		if first || a.endless {
			out["moves"], out["nextPageToken"] = []any{move("m2")}, "m2"
		}
		answer(http.StatusOK, out)
	case path == "/v1/orgs/acme/tasks/t/questions":
		id := map[bool]string{true: "q", false: "q2"}[first]
		question := map[string]any{"id": id, "text": "Which?",
			"buttons": []any{}, "by": apiPerson("u-9"), "at": placedAt, "yours": true}
		if first {
			question["outside"] = false
		}
		out := map[string]any{"questions": []any{question}}
		if first || a.endless {
			out["nextPageToken"] = "q"
		}
		answer(http.StatusOK, out)
	case path == "/v1/orgs/acme/tasks/t/comments" && r.Method == http.MethodGet:
		out := map[string]any{"comments": []any{comment("c2")}}
		if first {
			out["comments"], out["nextPageToken"] = []any{comment("c1")}, "c1"
		}
		answer(http.StatusOK, out)
	case path == "/v1/orgs/acme/tasks/t/comments":
		answer(http.StatusCreated, comment("c3"))
	case path == "/v1/orgs/acme/links/preview":
		answer(http.StatusOK, map[string]any{"previews": []any{
			map[string]any{"link": "page:acme/d", "state": "read", "kind": "page", "title": "Draft"}}})
	case path == "/v1/orgs/acme/page-tasks":
		line := `{"id":"` + newTask + `","title":"Fix","status":"doing","due":"2027-01-04",` +
			`"assignee":{"id":"grn:acme/iam/bot/b","name":"Jin","bot":true},` +
			`"helpers":[{"id":"grn:acme/iam/user/u","name":"Sam","bot":false}]}`
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("pageToken") == "" {
			_, _ = w.Write([]byte(`{"tasks":[` + line + `],"nextPageToken":"2"}`))
			return
		}
		_, _ = w.Write([]byte(`{"tasks":[` + line + `]}`))
	case path == "/v1/orgs/acme/tasks" && r.Method == http.MethodGet:
		a.queried = append(a.queried, r.URL.Query())
		out := map[string]any{"tasks": []any{workTask("b")}}
		if first {
			one := workTask("a")
			if a.assignee != "" {
				one["assignee"] = map[string]any{"id": a.assignee, "name": "Me", "bot": false}
			}
			if a.start != nil {
				one["start"] = a.start
			}
			out["tasks"], out["nextPageToken"] = []any{one}, "a"
		}
		answer(http.StatusOK, out)
	case path == "/v1/orgs/acme/tasks" && r.Method == http.MethodPost:
		out := workTask("n")
		if a.unshared {
			out["unshared"] = []any{map[string]any{"link": "page:acme/d", "mayShare": true}}
		}
		answer(http.StatusCreated, out)
	case path == "/v1/orgs/acme/tasks/t/moves":
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"kind": "failed_precondition", "reason": "task.moved", "status": 409, "detail": "moved"})
	default:
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "not_found", "status": 404, "detail": "no such task"})
	}
}

func closedOrgs() []any {
	return []any{
		map[string]any{"org": "cove", "name": "Cove", "state": "unavailable"},
		map[string]any{"org": "dune", "name": "Dune", "state": "unavailable"},
	}
}

func (a *workAPI) client(t *testing.T) *account.Client {
	t.Helper()
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	client := account.New(newSession(t, srv.URL, srv.Client()))
	signIn(t, client, srv)
	return client
}

func TestOrgWorkList_ReadsEveryPageAndKeepsTheOrganizationThatWasNotRead(t *testing.T) {
	c := (&workAPI{}).client(t)

	got, err := c.OrgWorkList(t.Context(), "", false)

	require.NoError(t, err)
	require.Len(t, got.Tasks, 2)
	assert.Equal(t, "acme", got.Tasks[0].Space)
	assert.Equal(t, "Acme", got.Tasks[0].SpaceName)
	assert.Equal(t, []worktask.OrgRead{{Org: "acme", Name: "Acme", State: "slow"}}, got.Orgs)
	assert.False(t, got.More)
}

func TestOrgWorkList_MarksTheTasksThePersonIsTheAssigneeOf(t *testing.T) {
	api := &workAPI{}
	c := api.client(t)
	me, err := c.Person()
	require.NoError(t, err)
	require.NotEmpty(t, me)
	api.assignee = me

	got, err := c.OrgWorkList(t.Context(), "", false)

	require.NoError(t, err)
	require.Len(t, got.Tasks, 2)
	assert.True(t, got.Tasks[0].Mine)
	assert.False(t, got.Tasks[1].Mine)
}

func TestOrgWorkList_KeepsHowABotsStartStands(t *testing.T) {
	api := &workAPI{start: map[string]any{"state": "waiting", "reason": "limit",
		"since": "2027-01-02T05:00:00Z", "until": "2027-01-02T07:00:00Z"}}

	got, err := api.client(t).OrgWorkList(t.Context(), "", false)

	require.NoError(t, err)
	require.Len(t, got.Tasks, 2)
	since, until := time.Date(2027, 1, 2, 5, 0, 0, 0, time.UTC), time.Date(2027, 1, 2, 7, 0, 0, 0, time.UTC)
	assert.Equal(t, &worktask.Start{State: "waiting", Reason: "limit", Since: &since, Until: &until}, got.Tasks[0].Start)
	assert.Nil(t, got.Tasks[1].Start)
}

func TestOrgWorkSetDue_SendsTheDayOverTheVersionRead(t *testing.T) {
	api := &workAPI{}
	c := api.client(t)

	_, err := c.OrgWorkSetDue(t.Context(), "acme", "t", "", 3)

	require.NoError(t, err)
	// An empty due is sent, which takes the day off.
	assert.Equal(t, []string{`PATCH /v1/orgs/acme/tasks/t {"due":"","version":3}`}, api.asked)
}

func TestOrgLists_TellAnOrganizationBeingMovedFromOneNotRead(t *testing.T) {
	c := (&workAPI{closed: true}).client(t)
	want := []worktask.OrgRead{
		{Org: "cove", Name: "Cove", State: "moving", RetryAfter: 30},
		{Org: "dune", Name: "Dune", State: "unavailable"},
	}

	tasks, err := c.OrgWorkList(t.Context(), "", false)
	require.NoError(t, err)
	rows, err := c.OrgInboxRows(t.Context(), false)
	require.NoError(t, err)

	assert.Equal(t, want, tasks.Orgs)
	assert.Equal(t, want, rows.Orgs)
}

func TestOrgWorkTask_ReadsItWithWhatHappenedTheEarliestFirst(t *testing.T) {
	c := (&workAPI{}).client(t)

	got, err := c.OrgWorkTask(t.Context(), "acme", "t")

	require.NoError(t, err)
	assert.Equal(t, 3, got.Task.Version)
	assert.Equal(t, "2026-12-31", got.Task.Due)
	assert.Equal(t, []string{"start"}, got.Task.Moves)
	require.Len(t, got.Moves, 2)
	assert.Equal(t, "m1", got.Moves[0].ID)
	require.Len(t, got.Questions, 2)
	assert.True(t, got.Questions[0].Yours)
	assert.Equal(t, "q2", got.Questions[1].ID)
	// What garam says of outside words is passed on, and where it says
	// nothing, nothing is said for it.
	require.NotNil(t, got.Questions[0].Outside)
	assert.False(t, *got.Questions[0].Outside)
	assert.Nil(t, got.Questions[1].Outside)
	assert.False(t, got.MoreQuestions)
	require.Len(t, got.Comments, 2)
	assert.Equal(t, "c2", got.Comments[1].ID)
	assert.False(t, got.MoreComments)
	assert.Equal(t, []worktask.LinkPreview{{Link: "page:acme/d", State: "read", Kind: "page", Title: "Draft"}},
		got.Previews)
}

func TestOrgWorkTask_AnUnmovedOrganizationIsNotAskedTheOldWay(t *testing.T) {
	api := &workAPI{}
	c := api.client(t)

	_, err := c.OrgWorkTask(t.Context(), "bolt", "t")

	var refused *document.Refused
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, http.StatusNotFound, refused.Status)
	assert.Equal(t, []string{"GET /v1/orgs/bolt/tasks/t"}, api.asked)
}

func TestOrgWorkWrites_SendWhatTheyAreGiven(t *testing.T) {
	api := &workAPI{}
	c := api.client(t)

	_, err := c.OrgWorkCreate(t.Context(), "acme", worktask.Draft{
		ID: newTask, Title: "Plans", Links: []string{"page:acme/d"}, Origin: "chat/m7",
		Ask: &worktask.Ask{Text: "Which?", Buttons: []worktask.Button{{Label: "a", Kind: "default"}}},
	})
	require.NoError(t, err)
	require.NoError(t, c.OrgWorkComment(t.Context(), "acme", "t", newTask, "seen"))
	_, moved := c.OrgWorkMove(t.Context(), "acme", "t", worktask.MoveDraft{Move: "done", Over: "m1"})

	require.Len(t, api.asked, 3)
	assert.JSONEq(t, `{"id":"`+newTask+`","title":"Plans","links":["page:acme/d"],"origin":"chat/m7",`+
		`"ask":{"text":"Which?","buttons":[{"label":"a","kind":"default"}]}}`,
		strings.TrimPrefix(api.asked[0], "POST /v1/orgs/acme/tasks "))
	assert.JSONEq(t, `{"id":"`+newTask+`","body":"seen"}`,
		strings.TrimPrefix(api.asked[1], "POST /v1/orgs/acme/tasks/t/comments "))
	code, _, ok := errorx.CodeOf(moved)
	require.True(t, ok)
	assert.Equal(t, "task.moved", code)
}

func TestOrgWorkCreate_SendsThePageAndTheHelpers(t *testing.T) {
	api := &workAPI{}
	c := api.client(t)

	_, err := c.OrgWorkCreate(t.Context(), "acme", worktask.Draft{
		ID: newTask, Title: "Plans", MadeIn: "p1", Helpers: []string{"grn:acme/iam/bot/b"},
	})

	require.NoError(t, err)
	require.NotEmpty(t, api.asked)
	assert.JSONEq(t, `{"id":"`+newTask+`","title":"Plans","madeIn":"p1","helpers":["grn:acme/iam/bot/b"]}`,
		strings.TrimPrefix(api.asked[0], "POST /v1/orgs/acme/tasks "))
}

func TestOrgWorkPageLines_ReadsEveryPageOfTheList(t *testing.T) {
	c := (&workAPI{}).client(t)

	got, err := c.OrgWorkPageLines(t.Context(), "acme", "p1")

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, worktask.PageLine{
		ID: newTask, Title: "Fix", Status: "doing", Due: "2027-01-04",
		Assignee: worktask.Person{ID: "grn:acme/iam/bot/b", Name: "Jin", Bot: true},
		Helpers:  []worktask.Person{{ID: "grn:acme/iam/user/u", Name: "Sam"}},
	}, got[0])
}

func TestOrgInbox_ReadsEveryPageAndMarksRows(t *testing.T) {
	api := &workAPI{}
	c := api.client(t)

	got, err := c.OrgInboxRows(t.Context(), false)
	require.NoError(t, err)
	api.asked = nil
	read := true
	require.NoError(t, c.OrgMarkInbox(t.Context(), inbox.Marks{IDs: []string{"r1"}, Read: &read}))

	require.Len(t, got.Rows, 2)
	assert.Equal(t, "assign", got.Rows[0].Of.Move)
	assert.Equal(t, "in_org", got.Rows[0].From.Standing)
	assert.Equal(t, 2, got.Yours)
	assert.Equal(t, []string{"grn:acme/iam/task/r1", "grn:acme/iam/task/r2"}, got.More)
	assert.Equal(t, "slow", got.OutsideOrgs)
	assert.False(t, got.Truncated)
	require.Len(t, api.asked, 1)
	assert.Contains(t, api.asked[0], `{"ids":["r1"],"read":true}`)
}

// shareAPI is garam as far as sharing a task's page reaches it: task
// "t", given to u-1, and page "d" with the shares it has.
type shareAPI struct {
	signIn shopAPI
	shares []any
	sent   []string
}

func (a *shareAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	if strings.HasPrefix(path, "/v1/auth/") || issuertest.Handles(path) {
		a.signIn.ServeHTTP(w, r)
		return
	}
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "application/json")
	switch {
	case path == "/v1/orgs/acme/tasks/t":
		task := workTask("t")
		task["assignee"] = map[string]any{"id": "grn:user:u-1", "name": "u-1", "bot": false}
		_ = json.NewEncoder(w).Encode(task)
	case strings.HasSuffix(path, "/sharing"), strings.HasSuffix(path, "/shares"):
		if r.Method != http.MethodGet {
			a.sent = append(a.sent, string(body))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"shares": a.shares, "recipients": []any{}, "shared": true, "bytes": 0, "limit": 1,
		})
	case strings.HasSuffix(path, "/links"):
		task := workTask("t")
		task["unshared"] = []any{
			map[string]any{"link": "grn:acme/iam/document/d", "mayShare": true},
			map[string]any{"link": "grn:acme/iam/document/e", "mayShare": false},
		}
		_ = json.NewEncoder(w).Encode(task)
	case strings.HasSuffix(path, "/links/preview"):
		_ = json.NewEncoder(w).Encode(map[string]any{"previews": []any{
			map[string]any{"link": "grn:acme/iam/document/d", "state": "read", "title": "Refunds"},
		}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestOrgWorkLink_NamesOnlyThePagesThePersonMayShare(t *testing.T) {
	api := &shareAPI{}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	client := account.New(newSession(t, srv.URL, srv.Client()))
	signIn(t, client, srv)

	got, err := client.OrgWorkLink(t.Context(), "acme", "t", "grn:acme/iam/document/d", 3)

	require.NoError(t, err)
	assert.Equal(t, []worktask.Unshared{{Link: "grn:acme/iam/document/d", MayShare: true, Title: "Refunds"}},
		got.Unshared)
}

func TestOrgWorkShare_AddsTheAssigneeAndKeepsTheOthers(t *testing.T) {
	share := func(to, role string) map[string]any {
		return map[string]any{
			"id": to, "recipient": to, "name": to, "bot": false, "role": role, "by": "u-9", "at": placedAt,
		}
	}
	assignee := "grn:user:u-1"
	api := &shareAPI{shares: []any{share("u-9", "manage"), share(assignee, "view")}}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	client := account.New(newSession(t, srv.URL, srv.Client()))
	signIn(t, client, srv)

	require.NoError(t, client.OrgWorkShare(t.Context(), "acme", "t", "grn:acme/iam/document/d", assignee))
	require.Len(t, api.sent, 1)
	// The share they had reached the pages under it too, and still does.
	assert.JSONEq(t, `{"shares":[{"recipient":"u-9","role":"manage"},{"recipient":"`+assignee+
		`","role":"edit"}]}`, api.sent[0])

	api.shares = []any{share(assignee, "manage")}
	require.NoError(t, client.OrgWorkShare(t.Context(), "acme", "t", "grn:acme/iam/document/d", assignee))
	assert.Len(t, api.sent, 1, "one who may edit already is left as they are")

	err := client.OrgWorkShare(t.Context(), "acme", "t", "grn:other/iam/document/d", assignee)
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "task.links", code)
	assert.Len(t, api.sent, 1)

	// The task went to another since the person saw its assignee.
	api.shares = nil
	err = client.OrgWorkShare(t.Context(), "acme", "t", "grn:acme/iam/document/d", "grn:user:u-2")
	code, _, _ = errorx.CodeOf(err)
	assert.Equal(t, "task.assignee_changed", code)
	assert.Len(t, api.sent, 1, "nothing is shared with either")
}

func TestOrgWorkShare_ReachesThePageAloneAndWidensNoOnesShare(t *testing.T) {
	alone := map[string]any{
		"id": "u-9", "recipient": "u-9", "name": "u-9", "bot": false, "role": "comment", "pageOnly": true,
		"by": "u-9", "at": placedAt,
	}
	assignee := "grn:user:u-1"
	api := &shareAPI{shares: []any{alone}}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	client := account.New(newSession(t, srv.URL, srv.Client()))
	signIn(t, client, srv)

	require.NoError(t, client.OrgWorkShare(t.Context(), "acme", "t", "grn:acme/iam/document/d", assignee))
	api.shares = []any{map[string]any{
		"id": "a", "recipient": assignee, "name": "a", "bot": false, "role": "view", "pageOnly": true,
		"by": "u-9", "at": placedAt,
	}}
	require.NoError(t, client.OrgWorkShare(t.Context(), "acme", "t", "grn:acme/iam/document/d", assignee))

	require.Len(t, api.sent, 2)
	assert.JSONEq(t, `{"shares":[{"recipient":"u-9","role":"comment","pageOnly":true},
		{"recipient":"`+assignee+`","role":"edit","pageOnly":true}]}`, api.sent[0])
	assert.JSONEq(t, `{"shares":[{"recipient":"`+assignee+`","role":"edit","pageOnly":true}]}`, api.sent[1])
}

func TestOrgWorkTask_SaysThereAreMoreQuestionsThanItRead(t *testing.T) {
	c := (&workAPI{endless: true}).client(t)

	got, err := c.OrgWorkTask(t.Context(), "acme", "t")

	require.NoError(t, err)
	assert.True(t, got.MoreQuestions)
	assert.True(t, got.MoreMoves)
}

func TestOrgWorkCreate_AnswersWhatTheAssigneeCannotRead(t *testing.T) {
	c := (&workAPI{unshared: true}).client(t)

	got, err := c.OrgWorkCreate(t.Context(), "acme", worktask.Draft{ID: newTask, Title: "Plans"})

	require.NoError(t, err)
	assert.Equal(t, []worktask.Unshared{{Link: "page:acme/d", MayShare: true, Title: "Draft"}},
		got.Unshared)
}

func TestOrgLists_NameAnOrganizationBeingMovedWhereNoneWasRead(t *testing.T) {
	c := (&workAPI{none: true}).client(t)
	want := []worktask.OrgRead{
		{Org: "cove", Name: "Cove", State: "moving", RetryAfter: 30},
		{Org: "dune", Name: "Dune", State: "unavailable"},
	}

	list, err := c.OrgWorkList(t.Context(), "", false)
	require.NoError(t, err)
	assert.Equal(t, want, list.Orgs)

	rows, err := c.OrgInboxRows(t.Context(), false)
	require.NoError(t, err)
	assert.Equal(t, want, rows.Orgs)

	_, err = c.OrgWorkList(t.Context(), "dune", false)
	require.Error(t, err)
}

func TestOrgWorkChanges_SendWhatTheyAreGiven(t *testing.T) {
	api := &workAPI{}
	c := api.client(t)
	title := "choose"

	_, err := c.OrgWorkChange(t.Context(), "acme", "t", &title, nil, 3)
	require.NoError(t, err)
	_, err = c.OrgWorkUnlink(t.Context(), "acme", "t", "page:acme/d", 4)
	require.NoError(t, err)
	require.NoError(t, c.OrgWorkEditComment(t.Context(), "acme", "t", newTask, "read"))
	require.NoError(t, c.OrgWorkDeleteComment(t.Context(), "acme", "t", newTask))

	require.Len(t, api.asked, 4)
	// The words that did not change are not sent, so they stay.
	assert.Equal(t, `PATCH /v1/orgs/acme/tasks/t {"title":"choose","version":3}`, api.asked[0])
	assert.True(t, strings.HasPrefix(api.asked[1], "DELETE /v1/orgs/acme/tasks/t/links?"), api.asked[1])
	assert.Contains(t, api.asked[1], "version=4")
	assert.Equal(t, `PATCH /v1/orgs/acme/tasks/t/comments/`+newTask+` {"body":"read"}`, api.asked[2])
	assert.True(t, strings.HasPrefix(api.asked[3], "DELETE /v1/orgs/acme/tasks/t/comments/"+newTask), api.asked[3])
}

func TestOrgWorkTakeBack_EndsTheErrandOfTheTask(t *testing.T) {
	api := &workAPI{}

	require.NoError(t, api.client(t).OrgWorkTakeBack(t.Context(), "acme", "t"))

	assert.Equal(t, []string{"DELETE /v1/orgs/acme/tasks/t/errand"}, api.asked)
}

func TestOrgWorkLinking_AsksByThePagesLinkAndReadsEveryPage(t *testing.T) {
	api := &workAPI{}
	client := api.client(t)
	me, err := client.Person()
	require.NoError(t, err)
	api.assignee = me

	got, err := client.OrgWorkLinking(t.Context(), "acme", "d")

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.True(t, got[0].Mine)
	assert.False(t, got[1].Mine)
	require.Len(t, api.queried, 2)
	assert.Equal(t, "grn:acme/iam/document/d", api.queried[0].Get("link"))
	assert.Empty(t, api.queried[0]["id"])
}

func TestOrgWorkByIDs_AsksAHundredAtATime(t *testing.T) {
	api := &workAPI{}
	client := api.client(t)
	ids := make([]string, 101)
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}

	_, err := client.OrgWorkByIDs(t.Context(), "acme", ids)

	require.NoError(t, err)
	require.Len(t, api.queried, 4, "two lists of two pages")
	assert.Len(t, api.queried[0]["id"], 100)
	assert.Equal(t, []string{"100"}, api.queried[2]["id"])
}

func TestOrgWorkLinking_SaysAnOrganizationIsBeingMoved(t *testing.T) {
	client := (&workAPI{}).client(t)

	_, err := client.OrgWorkLinking(t.Context(), "cove", "d")

	require.Error(t, err)
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "cowork.tasks_moving", code)
}
