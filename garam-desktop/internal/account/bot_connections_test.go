package account_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

const (
	toolsRoute = "/v1/orgs/acme/bots/keeper/connection-tools"
	callsRoute = "/v1/orgs/acme/bots/keeper/connection-calls"
)

// connectionsOver is the connections of keeper over a garam that answers
// by handle.
func connectionsOver(t *testing.T, handle func(w http.ResponseWriter, r *http.Request, path string)) (bottool.OrganizationConnections, *botGaram) {
	t.Helper()
	client, garam := botClient(t, handle)
	return account.RegisteredBots{Client: client}.Connections(keeper{}), garam
}

func refuses(status int, reason string) func(w http.ResponseWriter, r *http.Request, path string) {
	return func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"type":"about:blank","title":"x","kind":"x","reason":"`+reason+`","detail":"garam's words"}`)
	}
}

func TestBotConnections_ListsEveryPageInTheRun(t *testing.T) {
	connections, garam := connectionsOver(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.URL.Query().Get("pageToken") == "" {
			_, _ = io.WriteString(w, `{"nextPageToken":"p2","tools":[{"name":"slack__post","connection":"slack","tool":"post",`+
				`"service":"Slack","description":"Posts.","inputSchema":{"type":"object","required":["text"]}}]}`)
			return
		}
		assert.Equal(t, "p2", r.URL.Query().Get("pageToken"))
		_, _ = io.WriteString(w, `{"tools":[{"name":"slack__find","connection":"slack","tool":"find","service":"Slack","reads":true}]}`)
	})

	tools, err := connections.Tools(botrun.WithID(t.Context(), aRun), "keeper")

	require.NoError(t, err)
	require.Len(t, tools, 2)
	assert.JSONEq(t, `{"type":"object","required":["text"]}`, string(tools[0].InputSchema))
	tools[0].InputSchema = nil
	assert.Equal(t, []hubtool.ConnectionTool{
		{Name: "slack__post", Connection: "slack", Tool: "post", Description: "Posts."},
		{Name: "slack__find", Connection: "slack", Tool: "find", Reads: true},
	}, tools)
	assertScopes(t, garam, map[string]string{"GET " + toolsRoute: "iam:bot.tool-call"})
	assert.Equal(t, aRun, garam.issuer.Exchanges[0].Run)
}

func TestBotConnections_TellsABotThatHasNoneFromAGaramThatDoesNotSay(t *testing.T) {
	for name, tt := range map[string]struct {
		handle func(w http.ResponseWriter, r *http.Request, path string)
		fails  bool
	}{
		"it may have none":      {refuses(http.StatusForbidden, ""), false},
		"not in such a run":     {refuses(http.StatusForbidden, "bot.run_restricted"), false},
		"a garam from before":   {func(w http.ResponseWriter, r *http.Request, _ string) { http.NotFound(w, r) }, false},
		"the run is over":       {refuses(http.StatusForbidden, "bot.run_over"), true},
		"no run is named":       {refuses(http.StatusForbidden, "bot.no_run"), true},
		"garam knows no keeper": {refuses(http.StatusNotFound, ""), true},
		"garam is down":         {refuses(http.StatusServiceUnavailable, ""), true},
	} {
		t.Run(name, func(t *testing.T) {
			connections, _ := connectionsOver(t, tt.handle)

			tools, err := connections.Tools(botrun.WithID(t.Context(), aRun), "keeper")

			assert.Empty(t, tools)
			assert.Equal(t, tt.fails, err != nil, "%v", err)
		})
	}
}

func TestBotConnections_TellsABotThatHasNoneByItsExchange(t *testing.T) {
	for name, tt := range map[string]struct {
		exchange func(garam *botGaram)
		fails    bool
	}{
		"a garam that knows no such action": {func(g *botGaram) {
			g.issuer.RefusesScope = func(scope []string) bool { return slices.Contains(scope, "iam:bot.tool-call") }
		}, false},
		"it is switched off": {func(g *botGaram) { g.issuer.Refuses = func(string) bool { return true } }, true},
		"the run is over":    {func(g *botGaram) { g.issuer.Over = func(run string) bool { return run == aRun } }, true},
	} {
		t.Run(name, func(t *testing.T) {
			connections, garam := connectionsOver(t, refuses(http.StatusTeapot, ""))
			tt.exchange(garam)

			tools, err := connections.Tools(botrun.WithID(t.Context(), aRun), "keeper")

			assert.Empty(t, tools)
			assert.Equal(t, tt.fails, err != nil, "%v", err)
			assert.Empty(t, garam.seen())
		})
	}
}

func TestBotConnections_LogsWhyABotHasNoneWhereAPersonMayHaveToMendIt(t *testing.T) {
	for name, tt := range map[string]struct {
		handle func(w http.ResponseWriter, r *http.Request, path string)
		logs   []string
	}{
		"it is not allowed":   {refuses(http.StatusForbidden, "iam.denied"), []string{"bot=keeper", "status=403", "reason=iam.denied"}},
		"not in such a run":   {refuses(http.StatusForbidden, "bot.run_restricted"), nil},
		"a garam from before": {func(w http.ResponseWriter, r *http.Request, _ string) { http.NotFound(w, r) }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			var logged bytes.Buffer
			before := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
			t.Cleanup(func() { slog.SetDefault(before) })
			connections, _ := connectionsOver(t, tt.handle)

			_, err := connections.Tools(botrun.WithID(t.Context(), aRun), "keeper")

			require.NoError(t, err)
			for _, said := range tt.logs {
				assert.Contains(t, logged.String(), said)
			}
			assert.Equal(t, len(tt.logs) > 0, strings.Contains(logged.String(), "gives the bot no tools"), logged.String())
		})
	}
}

func TestBotConnections_CallsInTheRunAndAnswersHowItEnded(t *testing.T) {
	request := uuid.New()
	connections, garam := connectionsOver(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.JSONEq(t, `{"requestId":"`+request.String()+`","connection":"slack","tool":"post","arguments":{"ts":12345678901234567890}}`, string(body))
		assert.Contains(t, string(body), "12345678901234567890", "digit for digit")
		_, _ = io.WriteString(w, `{"id":"c1","bot":"b","connection":"slack","tool":"post","service":"Slack","revision":1,`+
			`"state":"failed","reason":"refused","answer":"a","words":"w","cut":true}`)
	})

	got, err := connections.Call(botrun.WithID(t.Context(), aRun), "keeper", bottool.ConnectionRequest{
		Request: request, Connection: "slack", Tool: "post", Arguments: json.RawMessage(`{"ts":12345678901234567890}`),
	})

	require.NoError(t, err)
	assert.Equal(t, hubtool.ConnectionCall{ID: "c1", Service: "Slack", State: "failed", Reason: "refused", Answer: "a", Words: "w", Cut: true}, got)
	assertScopes(t, garam, map[string]string{"POST " + callsRoute: "iam:bot.tool-call"})
	assert.Equal(t, aRun, garam.issuer.Exchanges[0].Run)
}

func TestBotConnections_TellsARefusedCallFromOneThatMayHaveBeenMade(t *testing.T) {
	for name, tt := range map[string]struct {
		handle func(w http.ResponseWriter, r *http.Request, path string)
		unsure bool
		says   string
	}{
		"taken back":         {refuses(http.StatusForbidden, "connection.not_given"), false, "you are not given that connection any more"},
		"by a rule":          {refuses(http.StatusForbidden, "connection.blocked"), false, "a rule of your organization"},
		"too often":          {refuses(http.StatusTooManyRequests, "connection.call_limit"), false, "Try again in a minute"},
		"the run is over":    {refuses(http.StatusForbidden, "bot.run_over"), false, "the work this belongs to has ended"},
		"for a newer reason": {refuses(http.StatusConflict, "connection.newer"), false, "garam's words"},
		"garam failed":       {refuses(http.StatusInternalServerError, ""), true, ""},
		"a gateway's page":   {func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusBadGateway) }, true, ""},
		"no answer": {func(w http.ResponseWriter, _ *http.Request, _ string) {
			conn, _, err := w.(http.Hijacker).Hijack()
			if assert.NoError(t, err) {
				_ = conn.Close()
			}
		}, true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			connections, _ := connectionsOver(t, tt.handle)

			_, err := connections.Call(botrun.WithID(t.Context(), aRun), "keeper", bottool.ConnectionRequest{
				Request: uuid.New(), Connection: "slack", Tool: "post", Arguments: json.RawMessage(`{}`),
			})

			require.Error(t, err)
			assert.Equal(t, tt.unsure, errors.Is(err, bottool.ErrUnsure), "%v", err)
			assert.Contains(t, err.Error(), tt.says)
		})
	}
}

func TestBotConnections_GivesWorkersNoToolWhereGaramCannotRefuseAnAsk(t *testing.T) {
	const tools = `"tools":[{"name":"slack__post","connection":"slack","tool":"post","service":"Slack","personOnly":true},` +
		`{"name":"slack__find","connection":"slack","tool":"find","service":"Slack"}]`
	for name, c := range map[string]struct {
		said       string
		given      int
		personOnly []string
	}{
		"a garam from before": {`{` + tools + `}`, 0, nil},
		"one that refuses":    {`{"refusesAsked":true,` + tools + `}`, 2, []string{"slack__post"}},
	} {
		t.Run(name, func(t *testing.T) {
			connections, _ := connectionsOver(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
				_, _ = io.WriteString(w, c.said)
			})

			got, err := connections.ForWorkers(botrun.WithID(t.Context(), aRun), "keeper")

			require.NoError(t, err)
			assert.Equal(t, "acme", got.Organization)
			assert.Len(t, got.Tools, c.given)
			assert.Equal(t, c.personOnly, got.PersonOnly)
		})
	}
}

func TestBotConnections_ACallThatMayAskNobodySaysSoAndIsToldApart(t *testing.T) {
	connections, _ := connectionsOver(t, func(w http.ResponseWriter, r *http.Request, path string) {
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.Contains(t, string(body), `"refuseAsked":true`)
		refuses(http.StatusConflict, "connection.asked_first")(w, r, path)
	})

	_, err := connections.Call(botrun.WithID(t.Context(), aRun), "keeper", bottool.ConnectionRequest{
		Request: uuid.New(), Connection: "slack", Tool: "post", Arguments: json.RawMessage(`{}`), RefuseAsked: true,
	})

	assert.ErrorIs(t, err, bottool.ErrAskedFirst)
}

func TestBotConnections_ReadsInTheRunHowACallEnded(t *testing.T) {
	connections, garam := connectionsOver(t, func(w http.ResponseWriter, _ *http.Request, _ string) {
		_, _ = io.WriteString(w, `{"id":"c1","bot":"b","connection":"slack","tool":"post","service":"Slack","revision":1,`+
			`"state":"done","answer":"a","cut":true}`)
	})

	got, err := connections.Read(botrun.WithID(t.Context(), aRun), "keeper", "c1")

	require.NoError(t, err)
	assert.Equal(t, hubtool.ConnectionCall{ID: "c1", Service: "Slack", State: "done", Answer: "a", Cut: true}, got)
	assertScopes(t, garam, map[string]string{"GET " + callsRoute + "/c1": "iam:bot.tool-call"})
	assert.Equal(t, aRun, garam.issuer.Exchanges[0].Run)
}

func TestBotConnections_ReadsNoCallGaramKeepsFromTheRun(t *testing.T) {
	connections, garam := connectionsOver(t, refuses(http.StatusNotFound, "connection.call_not_found"))
	ctx := botrun.WithID(t.Context(), aRun)

	_, err := connections.Read(ctx, "keeper", "c1")
	assert.ErrorContains(t, err, "there is no such call that you may read here")
	require.Len(t, garam.seen(), 1)

	for _, id := range []string{"", ".", ".."} {
		_, err := connections.Read(ctx, "keeper", id)
		assert.ErrorContains(t, err, "no identifier garam gave", id)
	}
	assert.Len(t, garam.seen(), 1, "no other route is asked")
}

func TestBotConnections_ACallOfARunThatIsOverIsNotMade(t *testing.T) {
	connections, garam := connectionsOver(t, refuses(http.StatusTeapot, ""))
	garam.issuer.Over = func(run string) bool { return run == aRun }

	_, err := connections.Call(botrun.WithID(t.Context(), aRun), "keeper", bottool.ConnectionRequest{
		Request: uuid.New(), Connection: "slack", Tool: "post", Arguments: json.RawMessage(`{}`),
	})

	require.Error(t, err)
	assert.False(t, errors.Is(err, bottool.ErrUnsure))
	assert.Contains(t, err.Error(), "the work this belongs to has ended")
	assert.Empty(t, garam.seen())
}
