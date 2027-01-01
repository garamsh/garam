package account_test

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/errand"
)

const (
	errandID  = "0197e000-0000-7000-8000-000000000001"
	errandBot = "grn:user-kim/iam/bot/scout"
)

// errandRoutes are the routes a run's token opens (garam-server
// ADR-0395).
var errandRoutes = regexp.MustCompile(`^(PUT|POST) /v1/me/errands/[^/]+/(keep|ask|hand-back)$|` +
	`^(GET|POST) /v1/orgs/acme/cowork/pages$|` +
	`^GET /v1/orgs/acme/cowork/pages/p(/blocks)?$|` +
	`^GET /v1/orgs/acme/tasks/p(/moves|/questions|/comments)?$|` +
	`^POST /v1/orgs/acme/tasks/p/moves$|` +
	`^POST /v1/orgs/acme/cowork/pages/p/edits$|` +
	`^GET /v1/orgs/acme/cowork/nodes/p/comments$`)

// errandGaram answers an errand's routes, and keeps which exchange each
// request's token came of, by the number the token names.
type errandGaram struct {
	// holder is the errand the task names, the run's own where empty.
	holder string
	mu     sync.Mutex
	calls  []errandCall
	bodies map[string]string
	refuse map[string]string
	press  string
	// previews are those the task is answered with, none where nil.
	previews []any
}

type errandCall struct {
	route    string
	exchange int
}

func (g *errandGaram) handle(w http.ResponseWriter, r *http.Request, path string) {
	body, _ := io.ReadAll(r.Body)
	route := r.Method + " " + path
	var claims struct{ JTI string }
	// The person's own token names no exchange.
	if parts := strings.Split(r.Header.Get("Authorization"), "."); len(parts) > 1 {
		payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
		_ = json.Unmarshal(payload, &claims)
	}
	n, _ := strconv.Atoi(strings.TrimPrefix(claims.JTI, "d-"))
	g.mu.Lock()
	g.calls = append(g.calls, errandCall{route: route, exchange: n - 1})
	g.bodies[route] = string(body)
	refused := g.refuse[route]
	g.mu.Unlock()
	if refused != "" {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{"detail": "no", "reason": refused, "status": 409, "title": "Conflict"})
		return
	}
	kim := taskJSON()["assignee"]
	var answer any
	switch {
	case !strings.HasSuffix(path, "/restart") && strings.Contains(path, "/me/errands/") || strings.HasSuffix(path, "/messages"):
		w.WriteHeader(http.StatusNoContent)
		return
	case strings.HasSuffix(path, "/tasks/p/comments"):
		answer = map[string]any{"comments": []any{map[string]any{"id": "tc", "by": kim, "at": "2026-12-22T09:00:00Z", "body": "soon"}}}
	case strings.HasSuffix(path, "/comments"):
		answer = map[string]any{"comments": []any{}, "threads": []any{map[string]any{
			"id": "c", "count": 1, "lastAt": "2026-12-22T09:00:00Z",
			"first": map[string]any{"id": "c", "author": "grn:acme/iam/user/kim", "name": "Kim", "bot": false, "body": "hm", "at": "2026-12-22T09:00:00Z"},
		}}}
	case strings.HasSuffix(path, "/blocks"):
		answer = map[string]any{"version": 3, "blocks": []any{map[string]any{"id": "b1", "text": "one"}}}
	case strings.HasSuffix(path, "/edits"):
		answer = map[string]any{"outcome": "retry", "reason": "changed", "blocks": []string{"b1"}}
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/pages"):
		w.WriteHeader(http.StatusCreated)
		answer = map[string]any{"id": "new", "title": "T", "editor": "x", "kind": "markdown", "properties": map[string]any{}, "version": 1}
	case strings.HasSuffix(path, "/pages"):
		answer = map[string]any{"pages": []any{map[string]any{"id": "u", "title": "Under"}}}
	case strings.HasSuffix(path, "/pages/p"):
		answer = map[string]any{"id": "p", "title": "Ship", "body": "one", "editor": "x", "kind": "markdown", "properties": map[string]any{}, "version": 4}
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/moves"):
		answer = map[string]any{"moves": []any{}}
	case strings.HasSuffix(path, "/questions"):
		answer = map[string]any{"questions": []any{}}
	default:
		task := taskJSON()
		task["id"], task["links"] = "p", []string{"grn:acme/cowork/page/u", "grn:acme/cowork/page/x"}
		if g.previews != nil {
			task["previews"] = g.previews
		}
		task["errand"] = map[string]any{
			"id": cmp.Or(g.holder, errandID), "state": "working", "bot": map[string]any{"id": errandBot, "name": "Scout", "bot": true}, "owner": kim,
			"question": map[string]any{
				"id": "eq", "kind": "copy", "length": 90, "at": "2026-12-22T09:00:00Z", "yours": false,
				"by":     map[string]any{"id": errandBot, "name": "Scout", "bot": true},
				"answer": map[string]any{"at": "2026-12-22T10:00:00Z", "by": kim, "press": g.press},
			},
		}
		answer = task
	}
	_ = json.NewEncoder(w).Encode(answer)
}

// errandRun signs in at an errandGaram and takes an errand there. The
// person's own routes are answered by own.
func errandRun(t *testing.T) (errand.Cowork, *errandGaram, *botGaram, *account.Client) {
	t.Helper()
	return errandRunOf(t, false)
}

// errandRunOf is errandRun of a task's errand where ofTask, else of a
// page's.
func errandRunOf(t *testing.T, ofTask bool) (errand.Cowork, *errandGaram, *botGaram, *account.Client) {
	t.Helper()
	g := &errandGaram{bodies: map[string]string{}, refuse: map[string]string{}, press: "let"}
	var taken string
	c, bots := botClient(t, g.handle)
	bots.person = func(w http.ResponseWriter, r *http.Request, path string) {
		body, _ := io.ReadAll(r.Body)
		taken = string(body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"run": 2, "conversation": 1, "fresh": false,
			"errand": map[string]any{"id": errandID, "org": "acme", "page": "p", "bot": errandBot, "run": 2, "state": "working"}})
	}
	run, err := account.RegisteredBots{Client: c, PC: "pc1"}.Errands().Take(t.Context(),
		errand.Errand{ID: errandID, Org: "acme", Page: "p", OfTask: ofTask, Bot: errandBot, Run: 1, State: errand.StateWaiting}, true)
	require.NoError(t, err)
	assert.Equal(t, 2, run.Run)
	assert.Contains(t, taken, `"outside":false`)
	assert.Contains(t, taken, `"pc":"pc1"`)
	return run.Cowork, g, bots, c
}

// Whatever a run calls goes with a token asked for in the errand's name
// and bound to the run's key: none of the bot's other tokens is ever
// presented by a run, though it holds them, and no run's by the bot.
func TestErrands_ARunNeverPresentsTheBotsOtherRights(t *testing.T) {
	run, g, bots, c := errandRun(t)
	// The same bot holds a token of each of its own rights beforehand.
	for _, scope := range [][]string{{"iam:document.read"}, {"iam:document.write"}, {"iam:message.send"}} {
		_, err := account.BotAPI(t.Context(), c, errandBot, scope...)
		require.NoError(t, err)
	}
	before := len(bots.issuer.Exchanges)
	require.Equal(t, 3, before)

	was, text := "one", "two"
	require.NoError(t, run.Keep(t.Context()))
	detail, asked, err := run.Task(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "Send all", detail.Text)
	require.Len(t, detail.Comments, 1)
	assert.True(t, asked.Let)
	assert.Equal(t, 90, asked.Length)
	p, err := run.Page(t.Context(), "p")
	require.NoError(t, err)
	assert.Equal(t, errand.Page{ID: "p", Title: "Ship", Version: 3, Lines: []hubtool.Block{{ID: "b1", Text: "one"}},
		Children: []errand.Child{{ID: "u", Title: "Under"}}}, p, "the version of the lines")
	_, err = run.Comments(t.Context(), "p", hubtool.CommentQuery{})
	require.NoError(t, err)
	id, err := run.Create(t.Context(), errand.PageDraft{Parent: "p", Title: "T", Body: "B"})
	require.NoError(t, err)
	assert.Equal(t, "new", id)
	e, err := run.Edit(t.Context(), "p", errand.PageEdit{Version: 3, Changes: []errand.LineChange{{Line: "b1", Was: &was, Text: &text}}})
	require.NoError(t, err)
	assert.Equal(t, errand.Edited{Again: true, Lines: []string{"b1"}}, e)
	_, err = run.Move(t.Context(), tasktool.MoveDraft{Move: tasktool.MoveProgress, Over: "m2", Note: "half"})
	require.NoError(t, err)
	require.NoError(t, run.Ask(t.Context(), errand.Question{Kind: errand.KindCopy, Length: 90, Skill: "report"}))
	require.NoError(t, run.HandBack(t.Context(), errand.HandBack{Left: "all", Why: "no shell"}))

	require.Len(t, g.calls, 14)
	runs := bots.issuer.Exchanges[before:]
	assert.Len(t, runs, 4, "a token to read and one to write, of pages and of the task")
	for _, x := range runs {
		assert.Equal(t, errandID, x.Errand)
		assert.Equal(t, errandBot, x.Bot)
		assert.Equal(t, runs[0].Bound, x.Bound)
		assert.Len(t, x.Scope, 1)
	}
	for _, call := range g.calls {
		assert.Regexp(t, errandRoutes, call.route)
		require.GreaterOrEqual(t, call.exchange, before, "%s went with a token of the bot's own", call.route)
		domain, action := "iam:document.", "read"
		if strings.Contains(call.route, "/tasks/") {
			domain = "iam:task."
		}
		if !strings.HasPrefix(call.route, "GET ") && !strings.HasSuffix(call.route, "/keep") {
			action = "write"
		}
		want := domain + action
		assert.Equal(t, []string{want}, bots.issuer.Exchanges[call.exchange].Scope, call.route)
	}
	for _, x := range bots.issuer.Exchanges[:before] {
		assert.Empty(t, x.Errand)
		assert.NotEqual(t, runs[0].Bound, x.Bound, "a run has a key of its own")
	}
	assert.JSONEq(t, `{"kind":"copy","length":90,"skill":"report"}`, g.bodies["POST /v1/me/errands/"+errandID+"/ask"],
		"garam is told no word of what was copied")

	// The bot's own calls go on with its own token.
	api, err := account.BotAPI(t.Context(), c, errandBot, "iam:document.read")
	require.NoError(t, err)
	_, err = api.GetCoworkPageWithResponse(t.Context(), "acme", "p")
	require.NoError(t, err)
	assert.Less(t, g.calls[len(g.calls)-1].exchange, before)
	assert.Len(t, bots.issuer.Exchanges, before+4)
}

func TestErrands_AsksForTheScopeItsKindOfErrandNeeds(t *testing.T) {
	for name, c := range map[string]struct {
		ofTask bool
		write  string
	}{
		"a task's": {ofTask: true, write: "iam:task.write"},
		"a page's": {ofTask: false, write: "iam:document.write"},
	} {
		t.Run(name, func(t *testing.T) {
			run, g, bots, _ := errandRunOf(t, c.ofTask)

			require.NoError(t, run.Keep(t.Context()))
			require.NoError(t, run.Ask(t.Context(), errand.Question{Kind: errand.KindQuestion, Text: "which?"}))
			require.NoError(t, run.HandBack(t.Context(), errand.HandBack{Left: "all", Why: "no shell"}))

			require.Len(t, g.calls, 3, "no call is made again with another scope")
			scopes := map[string][]string{}
			for _, call := range g.calls {
				scopes[call.route[strings.LastIndex(call.route, "/")+1:]] = bots.issuer.Exchanges[call.exchange].Scope
			}
			assert.Equal(t, map[string][]string{
				"keep": {"iam:document.read"}, "ask": {c.write}, "hand-back": {c.write},
			}, scopes)
		})
	}
}

func TestErrands_ReadsWhatGaramRefusesARun(t *testing.T) {
	keep, edits := "/v1/me/errands/"+errandID+"/keep", "POST /v1/orgs/acme/cowork/pages/p/edits"
	for reason, want := range map[string]error{
		"cowork.errand_over": errand.ErrOver, "cowork.errand_state": errand.ErrOver, "cowork.errand_off": errand.ErrOver,
		"cowork.errand_readers": errand.ErrAsked,
	} {
		t.Run(reason, func(t *testing.T) {
			run, g, _, _ := errandRun(t)
			for _, method := range []string{"POST ", "PUT "} {
				g.refuse[method+keep] = reason
			}
			g.refuse[edits], g.refuse["POST /v1/orgs/acme/tasks/p/moves"] = reason, reason
			require.ErrorIs(t, run.Keep(t.Context()), want)
			_, err := run.Edit(t.Context(), "p", errand.PageEdit{})
			require.ErrorIs(t, err, want)
			_, err = run.Move(t.Context(), tasktool.MoveDraft{Move: tasktool.MoveFinish})
			require.ErrorIs(t, err, want)
		})
	}
	t.Run("a token refused", func(t *testing.T) {
		run, _, bots, _ := errandRun(t)
		bots.issuer.Refuses = func(string) bool { return true }
		require.ErrorIs(t, run.Keep(t.Context()), errand.ErrOver)
	})
}

// A question another errand holds is not this run's to read.
func TestErrands_ReadsNoQuestionOfAnotherErrandAsItsOwn(t *testing.T) {
	run, g, _, _ := errandRun(t)
	g.holder = "another"

	_, asked, err := run.Task(t.Context())

	require.NoError(t, err)
	assert.Nil(t, asked)
}

// A passage goes with the question the errand holds now: that of another
// errand, or none, is no question of it.
func TestErrands_ReadsTheIDOfTheQuestionItAsked(t *testing.T) {
	_, g, bots, c := errandRun(t)
	bots.person = func(w http.ResponseWriter, r *http.Request, path string) {
		w.Header().Set("Content-Type", "application/json")
		g.handle(w, r, path)
	}
	garam := account.RegisteredBots{Client: c, PC: "pc1"}.Errands()
	id, err := garam.Question(t.Context(), errand.Errand{ID: errandID, Org: "acme", Page: "p"})
	require.NoError(t, err)
	assert.Equal(t, "eq", id)
	id, err = garam.Question(t.Context(), errand.Errand{ID: "another", Org: "acme", Page: "p"})
	require.NoError(t, err)
	assert.Empty(t, id)
}

func TestErrands_StartsAnErrandAgainAtTheRunItStoppedAt(t *testing.T) {
	_, g, bots, c := errandRun(t)
	bots.person = func(w http.ResponseWriter, r *http.Request, path string) {
		w.Header().Set("Content-Type", "application/json")
		g.handle(w, r, path)
	}
	garam := account.RegisteredBots{Client: c, PC: "pc1"}.Errands()
	route := "POST /v1/me/errands/" + errandID + "/restart"
	require.NoError(t, garam.Restart(t.Context(), errandID, 2))
	assert.JSONEq(t, `{"run":2}`, g.bodies[route])
	g.refuse[route] = "cowork.errand_over"
	require.ErrorIs(t, garam.Restart(t.Context(), errandID, 2), errand.ErrOver)
}

// A run reads what the task links as its own read of the task answers
// it, and a link with no preview is told as unavailable, not as absent.
func TestErrands_ReadsWhatItsTaskLinks(t *testing.T) {
	run, g, _, _ := errandRun(t)
	g.previews = []any{
		map[string]any{"link": "grn:acme/cowork/page/u", "state": "read", "kind": "page", "title": "Notes"},
		map[string]any{"link": "grn:acme/cowork/page/x", "state": "hidden"},
	}
	detail, _, err := run.Task(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []tasktool.Link{
		{ID: "grn:acme/cowork/page/u", State: "read", Kind: "page", Title: "Notes"},
		{ID: "grn:acme/cowork/page/x", State: "hidden"},
	}, detail.Links)

	g.previews = nil
	detail, _, err = run.Task(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []tasktool.Link{
		{ID: "grn:acme/cowork/page/u", State: "unavailable"},
		{ID: "grn:acme/cowork/page/x", State: "unavailable"},
	}, detail.Links)
}

// garam marks a run it is told nothing of, so a PC that does not know
// says nothing rather than that there are outside words or none.
func TestErrands_ATakeThatDoesNotKnowSaysNothingOfOutsideWords(t *testing.T) {
	var taken string
	c, bots := botClient(t, (&errandGaram{}).handle)
	bots.person = func(w http.ResponseWriter, r *http.Request, _ string) {
		body, _ := io.ReadAll(r.Body)
		taken = string(body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"run": 2, "conversation": 1, "fresh": false,
			"errand": map[string]any{"id": errandID, "org": "acme", "page": "p", "bot": errandBot, "run": 2, "state": "working"}})
	}
	_, err := account.RegisteredBots{Client: c, PC: "pc1"}.Errands().Take(t.Context(),
		errand.Errand{ID: errandID, Org: "acme", Page: "p", Bot: errandBot, Run: 1, State: errand.StateWaiting}, false)
	require.NoError(t, err)
	assert.Contains(t, taken, `"pc":"pc1"`)
	assert.NotContains(t, taken, "outside")
}

// garam names the task of a task's errand alone, and that is how this PC
// tells the two kinds apart.
func TestErrands_TellsATasksErrandFromAPages(t *testing.T) {
	c, bots := botClient(t, func(http.ResponseWriter, *http.Request, string) {})
	bots.person = func(w http.ResponseWriter, _ *http.Request, _ string) {
		one := map[string]any{"org": "acme", "bot": errandBot, "run": 0, "state": "waiting"}
		ofTask, ofPage := maps.Clone(one), maps.Clone(one)
		ofTask["id"], ofTask["page"], ofTask["task"] = "t", "p", "p"
		ofPage["id"], ofPage["page"] = "g", "q"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"errands": []any{ofTask, ofPage}})
	}

	all, err := account.RegisteredBots{Client: c, PC: "pc1"}.Errands().List(t.Context())

	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.True(t, all[0].OfTask)
	assert.False(t, all[1].OfTask)
}
