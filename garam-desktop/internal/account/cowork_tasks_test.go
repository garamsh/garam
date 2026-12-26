package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
	"github.com/garamsh/garam/lib/session/issuertest"
)

// tasksAPI is the platform's task routes as far as the desktop reaches
// them: organization acme's task "p", whose question "old" is already
// answered; a move refused with a code; the person's tasks on two
// pages. The sign-in routes are shopAPI's.
type tasksAPI struct {
	signIn shopAPI
	sent   []string
}

func apiPerson(name string) map[string]any {
	return map[string]any{"grn": "grn:user:" + name, "name": name}
}

func apiQuestion(id string) map[string]any {
	return map[string]any{"id": id, "text": "Ship it?", "buttons": []any{map[string]any{"id": "go", "label": "Go"}},
		"by": apiPerson("u-9"), "at": placedAt, "yours": false}
}

func apiTask(page string) map[string]any {
	return map[string]any{"page": page, "title": "Plans", "status": "todo", "stage": "yours",
		"assignee": apiPerson("u-1"), "requestedBy": apiPerson("u-9"), "moves": []any{"start"}, "questions": 1,
		"last": map[string]any{"id": "m1", "by": apiPerson("u-9"), "at": placedAt, "move": "give"}}
}

func (a *tasksAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api")
	if strings.HasPrefix(path, "/v1/auth/") || issuertest.Handles(path) {
		a.signIn.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	body, _ := io.ReadAll(r.Body)
	if r.Method != http.MethodGet {
		a.sent = append(a.sent, r.Method+" "+path+" "+string(body))
	}
	problem := func(status int, out map[string]any) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(out)
	}
	answer := func(status int, out any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(out)
	}
	switch {
	case path == "/v1/orgs/acme/cowork/pages/p/task/moves":
		problem(http.StatusConflict, map[string]any{"kind": "failed_precondition", "reason": "cowork.task.moved", "status": 409, "detail": "moved"})
	case path == "/v1/orgs/acme/cowork/pages/p/questions/old/answer":
		question := apiQuestion("old")
		question["answer"] = map[string]any{"words": "Yes", "by": apiPerson("u-9"), "at": placedAt}
		problem(http.StatusConflict, map[string]any{"kind": "failed_precondition", "status": 409, "question": question})
	case path == "/v1/orgs/acme/cowork/pages/p/questions/q/answer":
		answer(http.StatusOK, apiTask("p"))
	case path == "/v1/orgs/acme/cowork/tasks" && r.Method == http.MethodPost:
		answer(http.StatusCreated, apiTask("n"))
	case path == "/v1/me/cowork/tasks":
		first := r.URL.Query().Get("pageToken") == ""
		page := apiTask("b")
		out := map[string]any{"counts": map[string]any{"yours": 2, "delivered": 0, "doing": 0, "waiting": 0, "done": 0}}
		if first {
			page = apiTask("a")
			out["nextPageToken"] = "a"
		}
		page["org"], page["orgName"] = "acme", "Acme"
		out["tasks"] = []any{page}
		// acme answers the first page and not the second; bolt does both.
		state := map[bool]string{true: "read", false: "slow"}[first]
		out["orgs"] = []any{
			map[string]any{"org": "acme", "name": "Acme", "state": state},
			map[string]any{"org": "bolt", "name": "Bolt", "state": "read"},
		}
		answer(http.StatusOK, out)
	case path == "/v1/orgs/acme/cowork/tasks/p/errand" && r.Method == http.MethodPut:
		task := apiTask("p")
		task["mayErrand"] = "yes"
		bot := apiPerson("b-1")
		bot["look"] = map[string]any{"color": "rose", "tool": "pencil"}
		task["errand"] = map[string]any{"id": "e1", "bot": bot, "owner": apiPerson("u-1"), "state": "waiting"}
		answer(http.StatusOK, task)
	case path == "/v1/orgs/acme/cowork/tasks/p/errand" && r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case path == "/v1/orgs/acme/cowork/tasks/live/errand":
		problem(http.StatusConflict, map[string]any{"kind": "failed_precondition", "reason": "cowork.errand_live", "status": 409, "detail": "another bot has it"})
	case strings.HasPrefix(path, "/v1/me/errands/"):
		answer(http.StatusOK, apiTask("p"))
	case path == "/v1/me/bots":
		answer(http.StatusOK, map[string]any{"bots": []any{
			map[string]any{"grn": "grn:root/iam/bot/1", "name": "haru", "createdAt": placedAt, "status": "working", "pcName": "study",
				"look": map[string]any{"color": "teal", "head": "cap"}},
			map[string]any{"grn": "grn:root/iam/bot/2", "name": "sam", "createdAt": placedAt, "switchedOffAt": placedAt},
		}})
	case path == "/v1/orgs/acme/cowork/pages/p/task/later" && r.Method == http.MethodPut:
		answer(http.StatusOK, apiTask("p"))
	case path == "/v1/orgs/acme/cowork/pages/p/task/later" && r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case path == "/v1/me/cowork/notices/read":
		w.WriteHeader(http.StatusNoContent)
	default:
		problem(http.StatusNotFound, map[string]any{"kind": "not_found", "status": 404, "detail": "no such page"})
	}
}

func (a *tasksAPI) client(t *testing.T) *account.Client {
	t.Helper()
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	client := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	signIn(t, client, srv)
	return client
}

func TestOrgMoveTask_ARefusalKeepsTheStatusAndTheCode(t *testing.T) {
	c := (&tasksAPI{}).client(t)

	_, err := c.OrgMoveTask(t.Context(), "acme", "p", document.TaskMoveDraft{Move: "start", Over: "m0"})

	var refused *document.Refused
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, http.StatusConflict, refused.Status)
	code, _, ok := errorx.CodeOf(err)
	require.True(t, ok)
	assert.Equal(t, "cowork.task.moved", code)
}

func TestOrgTask_AServerWithoutTheRouteIsNotFound(t *testing.T) {
	c := (&tasksAPI{}).client(t)

	_, err := c.OrgTask(t.Context(), "acme", "gone")

	var refused *document.Refused
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, http.StatusNotFound, refused.Status)
}

func TestOrgDeferTask_PutsItOffAndResumeTakesThatBack(t *testing.T) {
	api := &tasksAPI{}
	c := api.client(t)

	deferred := c.OrgDeferTask(t.Context(), "acme", "p", time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	resumed := c.OrgResumeTask(t.Context(), "acme", "p")

	require.NoError(t, deferred)
	require.NoError(t, resumed)
	require.Len(t, api.sent, 2)
	assert.JSONEq(t, `{"until":"2026-12-24T09:00:00Z"}`,
		strings.TrimPrefix(api.sent[0], "PUT /v1/orgs/acme/cowork/pages/p/task/later "))
	assert.True(t, strings.HasPrefix(api.sent[1], "DELETE /v1/orgs/acme/cowork/pages/p/task/later"))
}

func TestOrgAnswer_AnswersTheTaskOrTheQuestionAsItStands(t *testing.T) {
	api := &tasksAPI{}
	c := api.client(t)

	done, err := c.OrgAnswer(t.Context(), "acme", "p", "q", document.TaskAnswerDraft{Button: nil, Words: "Yes"})
	require.NoError(t, err)
	settled, err := c.OrgAnswer(t.Context(), "acme", "p", "old", document.TaskAnswerDraft{Words: "No"})
	require.NoError(t, err)

	require.NotNil(t, done.Task)
	assert.Nil(t, done.Settled)
	require.NotNil(t, settled.Settled)
	require.NotNil(t, settled.Settled.Answer)
	assert.Equal(t, "Yes", settled.Settled.Answer.Words)
	assert.Nil(t, settled.Task)
}

func TestOrgCreateTask_SendsWhatTheDraftSaysAndLeavesOutTheRest(t *testing.T) {
	api := &tasksAPI{}
	c := api.client(t)

	made, err := c.OrgCreateTask(t.Context(), "acme", document.TaskDraft{Title: "Plans", Due: "2026-12-31"})

	require.NoError(t, err)
	assert.Equal(t, "n", made.Page)
	require.Len(t, api.sent, 1)
	assert.JSONEq(t, `{"title":"Plans","due":"2026-12-31"}`, strings.TrimPrefix(api.sent[0], "POST /v1/orgs/acme/cowork/tasks "))
}

func TestOrgCreateTask_RefusesADayThatIsNone(t *testing.T) {
	api := &tasksAPI{}
	c := api.client(t)

	_, err := c.OrgCreateTask(t.Context(), "acme", document.TaskDraft{Title: "Plans", Due: "soon"})

	assert.Equal(t, errorx.KindInvalidArgument, errorx.KindOf(err))
	assert.Empty(t, api.sent)
}

func TestMyOrgTasks_ReadsEveryPage(t *testing.T) {
	c := (&tasksAPI{}).client(t)

	list, err := c.MyOrgTasks(t.Context(), "")

	require.NoError(t, err)
	require.Len(t, list.Tasks, 2)
	assert.Equal(t, []string{"a", "b"}, []string{list.Tasks[0].Page, list.Tasks[1].Page})
	assert.Equal(t, "Acme", list.Tasks[0].OrgName)
	assert.Equal(t, 2, list.Counts.Yours)
}

func TestMyOrgTasks_AnOrganizationOnePageCouldNotReadStaysUnread(t *testing.T) {
	c := (&tasksAPI{}).client(t)

	list, err := c.MyOrgTasks(t.Context(), "")

	require.NoError(t, err)
	assert.Equal(t, []document.OrgRead{
		{Org: "acme", Name: "Acme", State: "slow"},
		{Org: "bolt", Name: "Bolt", State: "read"},
	}, list.Orgs)
}

func TestReadOrgNotice_NamesTheNotice(t *testing.T) {
	api := &tasksAPI{}
	c := api.client(t)

	require.NoError(t, c.ReadOrgNotice(t.Context(), "n1"))

	require.Len(t, api.sent, 1)
	assert.JSONEq(t, `{"ids":["n1"]}`, strings.TrimPrefix(api.sent[0], "POST /v1/me/cowork/notices/read "))
}

func TestOrgAssignErrand_SendsThePressAndReadsTheErrand(t *testing.T) {
	api := &tasksAPI{}
	c := api.client(t)

	task, err := c.OrgAssignErrand(t.Context(), "acme", "p", document.TaskErrandDraft{
		ID: "0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11", Bot: "grn:root/iam/bot/1", Over: "m1",
	})

	require.NoError(t, err)
	assert.Equal(t, "yes", task.MayErrand)
	require.NotNil(t, task.Errand)
	assert.Equal(t, "waiting", task.Errand.State)
	assert.Equal(t, &document.BotLook{Color: "rose", Tool: "pencil"}, task.Errand.Bot.Look)
	assert.Nil(t, task.Errand.Owner.Look)
	require.Len(t, api.sent, 1)
	assert.JSONEq(t, `{"id":"0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11","bot":"grn:root/iam/bot/1","over":"m1"}`,
		strings.TrimPrefix(api.sent[0], "PUT /v1/orgs/acme/cowork/tasks/p/errand "))
}

func TestOrgAssignErrand_ARefusalKeepsTheCode(t *testing.T) {
	c := (&tasksAPI{}).client(t)

	_, err := c.OrgAssignErrand(t.Context(), "acme", "live", document.TaskErrandDraft{
		ID: "0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11", Bot: "grn:root/iam/bot/1", Over: "m1",
	})

	code, _, ok := errorx.CodeOf(err)
	require.True(t, ok)
	assert.Equal(t, "cowork.errand_live", code)
}

func TestOrgReleaseErrand_TakesTheTaskBack(t *testing.T) {
	api := &tasksAPI{}
	c := api.client(t)

	require.NoError(t, c.OrgReleaseErrand(t.Context(), "acme", "p"))

	require.Len(t, api.sent, 1)
	assert.True(t, strings.HasPrefix(api.sent[0], "DELETE /v1/orgs/acme/cowork/tasks/p/errand"))
}

func TestErrandBots_SaysWhichAreOffAndWhatTheyAreAt(t *testing.T) {
	c := (&tasksAPI{}).client(t)

	bots, err := c.ErrandBots(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []document.ErrandBot{
		{GRN: "grn:root/iam/bot/1", Name: "haru", Status: "working", PC: "study", Look: &document.BotLook{Color: "teal", Head: "cap"}},
		{GRN: "grn:root/iam/bot/2", Name: "sam", Off: true},
	}, bots)
}

func TestOrgAnswerErrand_SendsTheOneAnswerGiven(t *testing.T) {
	api := &tasksAPI{}
	c := api.client(t)
	const id, path = "0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11", "POST /v1/me/errands/0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11/questions/q1/answer "
	button := 0

	for _, draft := range []document.ErrandAnswerDraft{
		{Press: "let"}, {Button: &button}, {Words: "Ask the carrier"},
	} {
		task, err := c.OrgAnswerErrand(t.Context(), id, "q1", draft)
		require.NoError(t, err)
		assert.Equal(t, "p", task.Page)
	}

	require.Len(t, api.sent, 3)
	for i, body := range []string{`{"press":"let"}`, `{"button":0}`, `{"words":"Ask the carrier"}`} {
		assert.JSONEq(t, body, strings.TrimPrefix(api.sent[i], path))
	}
}

func TestOrgRestartErrand_SendsTheRunThatStopped(t *testing.T) {
	api := &tasksAPI{}
	c := api.client(t)

	_, err := c.OrgRestartErrand(t.Context(), "0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11", 3)

	require.NoError(t, err)
	require.Len(t, api.sent, 1)
	assert.JSONEq(t, `{"run":3}`, strings.TrimPrefix(api.sent[0], "POST /v1/me/errands/0b0f6f0e-4a53-4a7a-9d59-3f0f4f3c2a11/restart "))
}
