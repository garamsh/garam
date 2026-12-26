package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
)

func group(slug, parent string) map[string]any {
	g := map[string]any{
		"grn": "grn:acme/iam/group/" + slug, "name": strings.ToUpper(slug),
		"orgGrn": "grn:root/iam/org/acme", "roles": []any{}, "grants": []any{},
		"path": []any{}, "parent": nil,
	}
	if parent != "" {
		g["parent"] = "grn:acme/iam/group/" + parent
	}
	return g
}

func TestTeams_ReadsEveryPageAndEachTeamsParent(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method+" "+path != "GET /v1/orgs/acme/groups" {
			return false
		}
		if r.URL.Query().Get("pageToken") == "" {
			// A page holding nothing is not the last one.
			return answer(w, 200, map[string]any{"groups": []any{}, "nextPageToken": "p2"})
		}
		return answer(w, 200, map[string]any{"groups": []any{group("eng", ""), group("server", "eng")}})
	}
	c, _ := signedIn(t, f)

	teams, err := c.Teams(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []account.Team{
		{ID: "eng", GRN: "grn:acme/iam/group/eng", Name: "ENG"},
		{ID: "server", GRN: "grn:acme/iam/group/server", Name: "SERVER", Parent: "grn:acme/iam/group/eng"},
	}, teams)
}

func TestTeamChanges_SendWhatTheRouteReads(t *testing.T) {
	f := newFake()
	var sent []string
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if !strings.HasPrefix(path, "/v1/orgs/acme/groups") {
			return false
		}
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		if len(body) > 0 {
			var v map[string]any
			require.NoError(t, json.Unmarshal(body, &v))
			body, err = json.Marshal(v)
			require.NoError(t, err)
		}
		sent = append(sent, strings.TrimSpace(r.Method+" "+path+" "+string(body)))
		switch {
		case r.Method == http.MethodPost && path == "/v1/orgs/acme/groups":
			return answer(w, 201, group("qa", "eng"))
		case r.Method == http.MethodPatch:
			return answer(w, 200, group("qa", "eng"))
		}
		return answer(w, 204, nil)
	}
	c, _ := signedIn(t, f)

	made, err := c.CreateTeam(t.Context(), "acme", "QA", "grn:acme/iam/group/eng")
	require.NoError(t, err)
	assert.Equal(t, "qa", made.ID)
	require.NoError(t, c.RenameTeam(t.Context(), "acme", "qa", "Quality"))
	require.NoError(t, c.MoveTeam(t.Context(), "acme", "qa", "grn:acme/iam/group/eng"))
	require.NoError(t, c.MoveTeam(t.Context(), "acme", "qa", ""))
	require.NoError(t, c.AddTeamMember(t.Context(), "acme", "qa", "grn:root/iam/user/u1"))
	require.NoError(t, c.RemoveTeamMember(t.Context(), "acme", "qa", "grn:root/iam/user/u1"))
	require.NoError(t, c.DeleteTeam(t.Context(), "acme", "qa"))

	assert.Equal(t, []string{
		`POST /v1/orgs/acme/groups {"name":"QA","parent":"grn:acme/iam/group/eng"}`,
		`PATCH /v1/orgs/acme/groups/qa {"name":"Quality"}`,
		`PATCH /v1/orgs/acme/groups/qa {"parent":"grn:acme/iam/group/eng"}`,
		`PATCH /v1/orgs/acme/groups/qa {"parent":null}`,
		`POST /v1/orgs/acme/groups/qa/members {"memberGrn":"grn:root/iam/user/u1"}`,
		`DELETE /v1/orgs/acme/groups/qa/members/grn:root/iam/user/u1`,
		`DELETE /v1/orgs/acme/groups/qa`,
	}, sent)
}

func TestTeamChanges_KeepATeamsOwnReasonAsTheCode(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method == http.MethodPatch {
			return answer(w, 409, map[string]any{
				"type": "about:blank", "title": "Conflict", "status": 409,
				"detail": "too deep", "reason": "group.too_deep",
			})
		}
		if r.Method == http.MethodDelete {
			return answer(w, 403, map[string]any{
				"type": "about:blank", "title": "Forbidden", "status": 403, "detail": "not yours",
			})
		}
		return false
	}
	c, _ := signedIn(t, f)

	err := c.MoveTeam(t.Context(), "acme", "qa", "")
	code, _, ok := errorx.CodeOf(err)
	require.True(t, ok)
	assert.Equal(t, "group.too_deep", code)

	// A refusal of no reason of a team's own stays as the API said it.
	err = c.DeleteTeam(t.Context(), "acme", "qa")
	assert.Equal(t, errorx.KindPermissionDenied, errorx.KindOf(err))
	assert.ErrorContains(t, err, "not yours")
}

func TestMailTeam_WritesToTheTeamAndKeepsWhyItWasRefused(t *testing.T) {
	f := newFake()
	var sent []string
	status := http.StatusCreated
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method+" "+path != "POST /v1/orgs/acme/groups/qa/mail" {
			return false
		}
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		sent = append(sent, strings.TrimSpace(string(body)))
		if status != http.StatusCreated {
			return answer(w, status, map[string]any{
				"type": "about:blank", "title": "Too Many Requests", "status": status,
				"detail": "too many wait", "reason": "mail.team_full",
			})
		}
		return answer(w, status, map[string]any{
			"id": "m1", "team": "qa@acme.garam.sh", "body": "hello", "createdAt": "2026-12-11T10:00:00Z",
		})
	}
	c, _ := signedIn(t, f)

	require.NoError(t, c.MailTeam(t.Context(), "acme", "qa", "hello"))
	status = http.StatusTooManyRequests
	err := c.MailTeam(t.Context(), "acme", "qa", "again")

	code, _, ok := errorx.CodeOf(err)
	require.True(t, ok)
	assert.Equal(t, "mail.team_full", code)
	assert.Equal(t, []string{`{"body":"hello"}`, `{"body":"again"}`}, sent)
}

func TestTeamBots_ListsTheOrganizationsAndTheRegisteredOnes(t *testing.T) {
	f := newFake()
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		switch path {
		case "/v1/orgs/acme/bots":
			if r.URL.Query().Get("pageToken") == "" {
				return answer(w, 200, map[string]any{"nextPageToken": "p2", "bots": []any{
					map[string]any{"grn": "grn:acme/iam/bot/a", "name": "Ada"},
				}})
			}
			return answer(w, 200, map[string]any{"bots": []any{
				map[string]any{"grn": "grn:acme/iam/bot/b"},
			}})
		case "/v1/orgs/acme/registered-bots":
			return answer(w, 200, map[string]any{"bots": []any{
				map[string]any{"grn": "grn:acme/iam/bot/r", "name": "Rae"},
			}})
		}
		return false
	}
	c, _ := signedIn(t, f)

	bots, err := c.TeamBots(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []account.TeamBot{
		{ID: "grn:acme/iam/bot/a", Name: "Ada"},
		{ID: "grn:acme/iam/bot/b"},
		{ID: "grn:acme/iam/bot/r", Name: "Rae"},
	}, bots)
}

func TestAbouts_AsksForSoManyAtOnceAndAnswersWhatIsSaid(t *testing.T) {
	f := newFake()
	var asked []int
	status := http.StatusOK
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method+" "+path != "GET /v1/orgs/acme/contacts/lookup" {
			return false
		}
		ids := r.URL.Query()["id"]
		asked = append(asked, len(ids))
		entries := []any{}
		for _, id := range ids {
			contact := map[string]any{"id": id, "kind": "person", "teams": []any{}, "accepts": []any{}}
			if id == "grn:root/iam/user/0" {
				contact["about"] = "Sets the direction"
			}
			entries = append(entries, map[string]any{"id": id, "contact": contact})
		}
		return answer(w, status, map[string]any{"entries": entries})
	}
	c, _ := signedIn(t, f)
	ids := make([]string, 51)
	for i := range ids {
		ids[i] = "grn:root/iam/user/" + strconv.Itoa(i)
	}

	abouts, err := c.Abouts(t.Context(), "acme", ids)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"grn:root/iam/user/0": "Sets the direction"}, abouts)
	assert.Equal(t, []int{50, 1}, asked)

	// A garam of before contacts.
	status = http.StatusNotFound
	abouts, err = c.Abouts(t.Context(), "acme", ids[:1])

	require.NoError(t, err)
	assert.Empty(t, abouts)
}

// declaredOnly answers acme as a running garam does where every bot is
// declared on a cluster: the other two lists are empty, and no bot has
// reported a presence.
func declaredOnly(f *fake) {
	bot := func(id, status, reason string) map[string]any {
		return map[string]any{
			"grn": "grn:acme/iam/bot/decl-" + id, "name": id, "namespace": "org-acme",
			"instance": "grn:acme/iam/instance/default", "instanceName": "default",
			"availability": map[string]any{"status": status, "reason": reason},
		}
	}
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		switch r.Method + " " + path {
		case "GET /v1/orgs/acme/bots", "GET /v1/orgs/acme/registered-bots":
			return answer(w, 200, map[string]any{"bots": []any{}})
		case "GET /v1/orgs/acme/chat/bots":
			return answer(w, 200, map[string]any{"bots": []any{
				bot("up", "True", "Available"), bot("busy", "True", "Available"), bot("off", "False", "Stopped"),
			}})
		case "GET /v1/orgs/acme/presence":
			return answer(w, 200, map[string]any{"entries": []any{
				map[string]any{"who": "grn:acme/iam/bot/decl-busy", "status": "working"},
			}})
		}
		return false
	}
}

func TestTeamBots_ListsTheBotsDeclaredOnAClusterWhereNoneIsRegistered(t *testing.T) {
	f := newFake()
	declaredOnly(f)
	c, _ := signedIn(t, f)

	bots, err := c.TeamBots(t.Context(), "acme")

	require.NoError(t, err)
	assert.Equal(t, []account.TeamBot{
		{ID: "grn:acme/iam/bot/decl-up", Name: "up"},
		{ID: "grn:acme/iam/bot/decl-busy", Name: "busy"},
		{ID: "grn:acme/iam/bot/decl-off", Name: "off"},
	}, bots)
}

func TestPresence_SaysHowABotOnAClusterStandsByWhetherItCanTakeAMessage(t *testing.T) {
	f := newFake()
	declaredOnly(f)
	c, _ := signedIn(t, f)

	entries, err := c.Presence(t.Context(), "acme")

	require.NoError(t, err)
	assert.ElementsMatch(t, []account.Presence{
		{Who: "grn:acme/iam/bot/decl-busy", Status: "working", Judged: "True", Reason: "Available"},
		{Who: "grn:acme/iam/bot/decl-up", Status: "online", Judged: "True", Reason: "Available"},
		{Who: "grn:acme/iam/bot/decl-off", Status: "offline", Judged: "False", Reason: "Stopped"},
	}, entries)
}

func TestReportOnline_TellsTheOrganizationTheCallerIsHere(t *testing.T) {
	f := newFake()
	var sent []string
	f.extra = func(w http.ResponseWriter, r *http.Request, path string) bool {
		if r.Method+" "+path != "PUT /v1/orgs/acme/presence" {
			return false
		}
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		sent = append(sent, strings.TrimSpace(string(body)))
		return answer(w, 204, nil)
	}
	c, _ := signedIn(t, f)

	require.NoError(t, c.ReportOnline(t.Context(), "acme"))

	assert.Equal(t, []string{`{"status":"online"}`}, sent)
}
