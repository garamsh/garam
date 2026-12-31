package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"net/http/httptest"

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
	// endless answers a next page of the questions every time.
	endless bool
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
	a.asked = append(a.asked, strings.TrimSpace(r.Method+" "+path+" "+string(body)))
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
	case path == "/v1/me/inbox" && r.Method == http.MethodGet:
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
		answer(http.StatusOK, out)
	case path == "/v1/me/inbox" || path == "/v1/me/inbox/marks":
		w.WriteHeader(http.StatusNoContent)
	case path == "/v1/me/tasks":
		out := map[string]any{"tasks": []any{workTask("b")}}
		if first {
			out["tasks"], out["nextPageToken"] = []any{workTask("a")}, "a"
		}
		// acme answers the first page and not the second.
		state := map[bool]string{true: "read", false: "slow"}[first]
		out["orgs"] = []any{map[string]any{"org": "acme", "name": "Acme", "state": state}}
		answer(http.StatusOK, out)
	case path == "/v1/orgs/acme/tasks/t" && r.Method == http.MethodGet:
		answer(http.StatusOK, workTask("t"))
	case path == "/v1/orgs/acme/tasks/t/moves" && r.Method == http.MethodGet:
		answer(http.StatusOK, map[string]any{"moves": []any{move("m2"), move("m1")}})
	case path == "/v1/orgs/acme/tasks/t/questions":
		id := map[bool]string{true: "q", false: "q2"}[first]
		out := map[string]any{"questions": []any{map[string]any{"id": id, "text": "Which?",
			"buttons": []any{}, "by": apiPerson("u-9"), "at": placedAt, "yours": true}}}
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
	case path == "/v1/orgs/acme/tasks" && r.Method == http.MethodPost:
		out := workTask("n")
		out["unshared"] = []any{map[string]any{"link": "page:acme/d", "mayShare": true}}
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
		ID: newTask, Title: "Plans", Links: []string{"page:acme/d"},
		Ask: &worktask.Ask{Text: "Which?", Buttons: []worktask.Button{{Label: "a", Kind: "default"}}},
	})
	require.NoError(t, err)
	require.NoError(t, c.OrgWorkComment(t.Context(), "acme", "t", newTask, "seen"))
	_, moved := c.OrgWorkMove(t.Context(), "acme", "t", worktask.MoveDraft{Move: "done", Over: "m1"})

	require.Len(t, api.asked, 3)
	assert.JSONEq(t, `{"id":"`+newTask+`","title":"Plans","links":["page:acme/d"],`+
		`"ask":{"text":"Which?","buttons":[{"label":"a","kind":"default"}]}}`,
		strings.TrimPrefix(api.asked[0], "POST /v1/orgs/acme/tasks "))
	assert.JSONEq(t, `{"id":"`+newTask+`","body":"seen"}`,
		strings.TrimPrefix(api.asked[1], "POST /v1/orgs/acme/tasks/t/comments "))
	code, _, ok := errorx.CodeOf(moved)
	require.True(t, ok)
	assert.Equal(t, "task.moved", code)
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

func TestOrgWorkTask_SaysThereAreMoreQuestionsThanItRead(t *testing.T) {
	c := (&workAPI{endless: true}).client(t)

	got, err := c.OrgWorkTask(t.Context(), "acme", "t")

	require.NoError(t, err)
	assert.True(t, got.MoreQuestions)
}

func TestOrgWorkCreate_AnswersWhatTheAssigneeCannotRead(t *testing.T) {
	c := (&workAPI{}).client(t)

	got, err := c.OrgWorkCreate(t.Context(), "acme", worktask.Draft{ID: newTask, Title: "Plans"})

	require.NoError(t, err)
	assert.Equal(t, []worktask.Unshared{{Link: "page:acme/d", MayShare: true}}, got.Unshared)
}
