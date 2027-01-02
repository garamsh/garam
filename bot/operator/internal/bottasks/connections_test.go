package bottasks_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/bot/operator/internal/bottasks"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

const (
	listRoute   = "GET /v1/orgs/acme/bots/keeper/connection-tools"
	emailRoute  = "GET /v1/orgs/acme/bots/keeper/email"
	callRoute   = "POST /v1/orgs/acme/bots/keeper/connection-calls"
	searchTool  = "notes__search"
	writeTool   = "notes__write"
	callDoneIs  = `{"id":"c-1","service":"Notion","state":"done","answer":"found <it>"}`
	callHandIs  = `{"id":"c-1","service":"Notion","state":"handing"}`
	foundIt     = "Done.\n\nmaterial: what the service answered\n> found <it>\n\n" + tasktool.Note
	notKnownYet = "Not known: nobody can tell whether it was done."
)

// connections is garam's routes of a bot's connections.
type connections struct {
	mu sync.Mutex
	// pages are the lists' pages and, where status is not zero, what the list is refused with.
	pages  []string
	status int
	// answers are what each call is answered, the last one again and again, and empty cuts the connection.
	answers []reply
	// slow is how long a list takes.
	slow time.Duration
	// asked is called as garam is asked for a list.
	asked  func()
	took   []string
	bodies []map[string]json.RawMessage
	read   reply
}

type reply struct {
	status int
	body   string
}

func (c *connections) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	route := r.Method + " " + r.URL.Path
	if route == listRoute && c.asked != nil {
		c.asked()
	}
	if route == emailRoute {
		_, _ = io.WriteString(w, `{"on":false}`)
		return
	}
	c.took = append(c.took, route)
	switch {
	case route == listRoute && c.status != 0:
		w.WriteHeader(c.status)
		_, _ = io.WriteString(w, `{"kind":"k","reason":"r","detail":"d"}`)
	case route == listRoute:
		select {
		case <-time.After(c.slow):
		case <-r.Context().Done():
			return
		}
		page := 0
		_, _ = fmt.Sscan(r.URL.Query().Get("pageToken"), &page)
		next := ""
		if page+1 < len(c.pages) {
			next = fmt.Sprintf(`,"nextPageToken":"%d"`, page+1)
		}
		_, _ = io.WriteString(w, `{"tools":[`+c.pages[page]+`]`+next+`}`)
	case route == callRoute:
		sent, _ := io.ReadAll(r.Body)
		var body map[string]json.RawMessage
		_ = json.Unmarshal(sent, &body)
		c.bodies = append(c.bodies, body)
		now := c.answers[0]
		if len(c.answers) > 1 {
			c.answers = c.answers[1:]
		}
		now.write(w)
	default:
		c.read.write(w)
	}
}

func (r reply) write(w http.ResponseWriter) {
	if r.status == 0 {
		panic(http.ErrAbortHandler)
	}
	w.WriteHeader(r.status)
	_, _ = io.WriteString(w, r.body)
}

// lists is how many lists garam was asked for.
func (c *connections) lists() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, route := range c.took {
		if route == listRoute {
			n++
		}
	}
	return n
}

// calls are the bodies of the calls garam was sent.
func (c *connections) calls() []map[string]json.RawMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.bodies)
}

// notes is garam with one connection of two tools, whose calls are answered answers.
func notes(answers ...reply) *connections {
	return &connections{answers: answers, pages: []string{
		`{"name":"notes__search","connection":"notes","tool":"search","description":"Finds pages.","reads":true,` +
			`"inputSchema":{"type":"object","properties":{"q":{"type":"string"}}}}`,
		`{"name":"notes__write","connection":"notes","tool":"write","inputSchema":{"type":"object"}}`,
	}}
}

// inRun is keeper's tools over garam, asked again at once where a call has no answer.
func inRun(t *testing.T, garam http.Handler, d *delegation, at *clock) *bottasks.Service {
	t.Helper()
	s := serve(t, garam, both(), d, at)
	s.WaitFor(time.Millisecond, time.Minute)
	return s
}

func toolsOf(t *testing.T, session *mcp.ClientSession) map[string]*mcp.Tool {
	t.Helper()
	listed, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	tools := map[string]*mcp.Tool{}
	for _, tool := range listed.Tools {
		tools[tool.Name] = tool
	}
	return tools
}

func TestService_ListsTheToolsOfConnectionsInARunAlone(t *testing.T) {
	garam, d := notes(), &delegation{}
	s := inRun(t, garam, d, &clock{now: time.Now()})
	own, err := s.ControllerTools(t.Context(), keeper, bottasks.Tool)
	require.NoError(t, err)

	tools := toolsOf(t, opened(t, s, aWay, "run-1"))

	require.Len(t, tools, len(own)+3)
	require.Contains(t, tools, searchTool)
	assert.Equal(t, "A tool of your organization's connection notes. Finds pages.", tools[searchTool].Description)
	schema, err := json.Marshal(tools[searchTool].InputSchema)
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"object","properties":{"q":{"type":"string"}}}`, string(schema))
	require.NotNil(t, tools[searchTool].Annotations)
	assert.True(t, tools[searchTool].Annotations.ReadOnlyHint)
	require.Contains(t, tools, writeTool)
	assert.Nil(t, tools[writeTool].Annotations)
	assert.Contains(t, tools, hubtool.ReadConnectionCall)
	scopes := map[string]bool{}
	for _, took := range d.exchanges() {
		assert.Equal(t, "run-1", took.run)
		scopes[strings.Join(took.scope, " ")] = true
	}
	assert.Equal(t, map[string]bool{"iam:bot.tool-call": true, "iam:message.send": true}, scopes, "its email is read beside them")

	asked := garam.lists()
	for _, way := range []string{aWay, ""} {
		assert.Len(t, toolsOf(t, opened(t, s, way, "")), len(own), "a token of no run, by the way %q", way)
	}
	assert.Equal(t, asked, garam.lists(), "garam was asked for a list of no run")
}

func TestService_ReadsTheToolsAgainInAnotherRunAndAMinuteLater(t *testing.T) {
	garam, at := notes(), &clock{now: time.Now()}
	garam.pages = garam.pages[:1]
	s := inRun(t, garam, &delegation{}, at)

	require.Contains(t, toolsOf(t, opened(t, s, "a", "run-1")), searchTool)
	assert.Equal(t, 1, garam.lists())
	opened(t, s, "b", "run-2")
	assert.Equal(t, 2, garam.lists())
	garam.pages = []string{""}
	assert.Contains(t, toolsOf(t, opened(t, s, "b", "run-2")), searchTool)
	at.now = at.now.Add(time.Minute)
	assert.NotContains(t, toolsOf(t, opened(t, s, "b", "run-2")), searchTool)
}

func TestService_ServesItsOwnToolsWhereTheRunHasNoConnections(t *testing.T) {
	for name, test := range map[string]struct {
		status int
		err    error
	}{
		"a run of a restricted kind": {status: http.StatusForbidden},
		"a garam of before":          {status: http.StatusNotFound},
		"an action not known":        {err: &machinetoken.DelegationError{Status: http.StatusBadRequest, Code: invalidScope}},
		"a run that ended": {err: &machinetoken.DelegationError{
			Status: http.StatusBadRequest, Code: "invalid_request", Reason: machinetoken.ReasonRunOver,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			garam := notes()
			garam.status = test.status
			s := inRun(t, garam, &delegation{err: test.err}, &clock{now: time.Now()})

			session := opened(t, s, aWay, "run-1")

			tools := toolsOf(t, session)
			assert.Contains(t, tools, hubtool.SendMail)
			assert.NotContains(t, tools, searchTool)
			assert.Contains(t, tools, hubtool.ReadConnectionCall, "a call made before is read all the same")
			assert.NotContains(t, session.InitializeResult().Instructions, "cannot be read now")
		})
	}
}

func TestService_TellsABotThatItsConnectionsCannotBeRead(t *testing.T) {
	garam, at := notes(), &clock{now: time.Now()}
	garam.status = http.StatusServiceUnavailable
	s := inRun(t, garam, &delegation{}, at)

	session := opened(t, s, aWay, "run-1")

	assert.Contains(t, toolsOf(t, session), hubtool.SendMail)
	assert.Contains(t, session.InitializeResult().Instructions, "connections cannot be read now")
	assert.Equal(t, 1, garam.lists(), "one that fails is not asked for at each request")
	garam.status = 0
	at.now = at.now.Add(10 * time.Second)
	session = opened(t, s, aWay, "run-1")
	assert.Contains(t, toolsOf(t, session), searchTool)
	assert.NotContains(t, session.InitializeResult().Instructions, "cannot be read now")

	garam.status = http.StatusServiceUnavailable
	at.now = at.now.Add(time.Minute)
	session = opened(t, s, aWay, "run-1")
	assert.Contains(t, toolsOf(t, session), searchTool, "those read before in the run stand")
	assert.NotContains(t, session.InitializeResult().Instructions, "cannot be read now")
}

// A garam that is long in not answering is not waited for again at once, which a call would have no time for.
func TestService_WaitsOnceForToolsThatCannotBeRead(t *testing.T) {
	garam, at := notes(), &clock{now: time.Now()}
	garam.status, garam.asked = http.StatusServiceUnavailable, func() { at.now = at.now.Add(15 * time.Second) }
	s := inRun(t, garam, &delegation{}, at)

	_, _ = calledBy(t, s, aWay, "run-1", writeTool, map[string]any{})

	assert.Equal(t, 1, garam.lists())
}

func TestService_CutsTheListAndLeavesOutAToolNoHarnessTakes(t *testing.T) {
	garam := notes()
	garam.pages = []string{`{"name":"notes__odd","connection":"notes","tool":"odd","inputSchema":{"type":"array"}}`}
	for page := range 2 {
		many := make([]string, 0, 100)
		for i := range 100 {
			many = append(many, fmt.Sprintf(`{"name":"notes__t%d_%d","connection":"notes","tool":"t","inputSchema":{"type":"object"}}`, page, i))
		}
		garam.pages = append(garam.pages, strings.Join(many, ","))
	}
	s := inRun(t, garam, &delegation{}, &clock{now: time.Now()})

	tools := toolsOf(t, opened(t, s, aWay, "run-1"))

	assert.Len(t, tools, daemon.MaxTools)
	assert.Contains(t, tools, hubtool.SendMail)
	assert.NotContains(t, tools, "notes__odd")
}

func TestService_CallsAConnectionsToolAsTheRun(t *testing.T) {
	garam, d := notes(reply{200, callDoneIs}), &delegation{}
	s := inRun(t, garam, d, &clock{now: time.Now()})
	session := opened(t, s, aWay, "run-1")

	got, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: searchTool, Arguments: json.RawMessage(`{"q":"<a>","n":12345678901234567890}`),
	})

	require.NoError(t, err)
	assert.False(t, got.IsError)
	assert.Equal(t, foundIt, got.Content[0].(*mcp.TextContent).Text) //nolint:forcetypeassert // it fails the test
	require.Len(t, garam.calls(), 1)
	sent := garam.calls()[0]
	assert.JSONEq(t, `"notes"`, string(sent["connection"]))
	assert.JSONEq(t, `"search"`, string(sent["tool"]))
	assert.Equal(t, `{"q":"<a>","n":12345678901234567890}`, string(sent["arguments"]))
	assert.Len(t, string(sent["requestId"]), 38)
	took := d.exchanges()
	assert.Equal(t, "run-1", took[len(took)-1].run)
	assert.Equal(t, []string{"iam:bot.tool-call"}, took[len(took)-1].scope)
}

// What garam had no answer for is asked again under the same name, for which it makes no second call.
func TestService_AsksAgainOfACallWithNoAnswerAndMakesNone(t *testing.T) {
	garam := notes(reply{}, reply{http.StatusBadGateway, "<html>"}, reply{200, callHandIs}, reply{200, callDoneIs})
	s := inRun(t, garam, &delegation{}, &clock{now: time.Now()})

	said, failed := calledBy(t, s, aWay, "run-1", writeTool, map[string]any{})

	assert.False(t, failed, said)
	assert.Equal(t, foundIt, said)
	require.Len(t, garam.calls(), 4)
	ids := map[string]bool{}
	for _, body := range garam.calls() {
		ids[string(body["requestId"])] = true
	}
	assert.Len(t, ids, 1)

	garam.answers = []reply{{200, callDoneIs}}
	_, _ = calledBy(t, s, aWay, "run-1", writeTool, map[string]any{})
	assert.NotContains(t, ids, string(garam.calls()[4]["requestId"]), "another call is another")
}

func TestService_TellsARefusedCallAndMakesItNoOtherWay(t *testing.T) {
	coded := func(kind, reason string) string {
		return `{"kind":"` + kind + `","reason":"` + reason + `","detail":"raw"}`
	}
	for name, test := range map[string]struct {
		answer reply
		want   string
	}{
		"a rule":                  {reply{403, coded("permission_denied", "connection.blocked")}, "a rule of your organization"},
		"nobody answers":          {reply{409, coded("failed_precondition", "connection.nobody_answers")}, "nobody is named who answers for you"},
		"the run ended":           {reply{403, coded("permission_denied", machinetoken.ReasonRunOver)}, runEnded},
		"no such tool":            {reply{404, coded("not_found", "connection.not_found")}, "the service has no such tool any more"},
		"garam cannot take it":    {reply{503, coded("unavailable", "connection.not_configured")}, "garam refused it: 503"},
		"it waits":                {reply{200, `{"id":"c-1","state":"waiting"}`}, "Waiting: nothing was sent yet"},
		"a person said no before": {reply{200, `{"id":"c-1","state":"denied"}`}, "Refused: the person who was asked said no"},
	} {
		t.Run(name, func(t *testing.T) {
			garam := notes(test.answer)
			s := inRun(t, garam, &delegation{}, &clock{now: time.Now()})

			said, failed := calledBy(t, s, aWay, "run-1", writeTool, map[string]any{})

			assert.Equal(t, name != "it waits", failed)
			assert.Contains(t, said, test.want)
			assert.NotContains(t, said, notKnownYet)
			assert.Len(t, garam.calls(), 1)
		})
	}
}

// away is garam until it is out of reach.
type away struct {
	base http.RoundTripper
	gone bool
}

func (a *away) RoundTrip(r *http.Request) (*http.Response, error) {
	if a.gone {
		r = r.Clone(r.Context())
		r.URL.Host = "127.0.0.1:1"
	}
	return a.base.RoundTrip(r)
}

func TestService_SaysThatGaramIsOutOfReach(t *testing.T) {
	garam, reach := notes(reply{200, callDoneIs}), &away{base: http.DefaultTransport}
	s := serveBy(t, garam, both(), &delegation{}, &clock{now: time.Now()}, reach)
	session := opened(t, s, aWay, "run-1")
	reach.gone = true

	got, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: writeTool, Arguments: map[string]any{}})

	require.NoError(t, err)
	assert.True(t, got.IsError)
	assert.Equal(t, "garam could not be reached, so nothing was done: try again shortly",
		got.Content[0].(*mcp.TextContent).Text) //nolint:forcetypeassert // it fails the test
	assert.Empty(t, garam.calls())
}

// A call garam may have taken is never told as one that was not made.
func TestService_TellsOfACallThatNothingSettles(t *testing.T) {
	for name, after := range map[string]reply{
		"never an answer":      {},
		"a refusal later":      {403, `{"kind":"permission_denied","reason":"` + machinetoken.ReasonRunOver + `"}`},
		"still at the service": {200, callHandIs},
	} {
		t.Run(name, func(t *testing.T) {
			garam := notes(reply{}, after)
			s := inRun(t, garam, &delegation{}, &clock{now: time.Now()})
			s.WaitFor(time.Millisecond, 100*time.Millisecond)

			said, failed := calledBy(t, s, aWay, "run-1", writeTool, map[string]any{})

			assert.True(t, failed)
			assert.Equal(t, notKnownYet+" Look in notes before you try again.", said)
			assert.Greater(t, len(garam.calls()), 1)
		})
	}
}

func TestService_ReadsACallThatWasAnswered(t *testing.T) {
	garam := notes()
	garam.read = reply{200, callDoneIs}
	s := inRun(t, garam, &delegation{}, &clock{now: time.Now()})

	said, failed := calledBy(t, s, aWay, "run-1", hubtool.ReadConnectionCall, map[string]any{"id": aCall})

	assert.False(t, failed, said)
	assert.Equal(t, foundIt, said)
	assert.Equal(t, callRoute[len("POST "):]+"/c-1", strings.TrimPrefix(garam.took[len(garam.took)-1], "GET "))
	garam.read = reply{404, `{"kind":"not_found","reason":"connection.call_not_found"}`}
	said, failed = calledBy(t, s, aWay, "run-1", hubtool.ReadConnectionCall, map[string]any{"id": "c-2"})
	assert.True(t, failed)
	assert.Contains(t, said, "there is no such call that you may read here")
	asked := len(garam.took)
	_, failed = calledBy(t, s, aWay, "run-1", hubtool.ReadConnectionCall, map[string]any{"id": ".."})
	assert.True(t, failed)
	assert.Len(t, garam.took, asked)
	assert.Empty(t, garam.calls())
}

// The turn that begins once a call was answered may have no tool of a connection any more, or not read them.
func TestService_ReadsACallInARunOfNoConnection(t *testing.T) {
	for name, garam := range map[string]*connections{
		"none is given any more":   {pages: []string{""}},
		"its tools cannot be read": {status: http.StatusServiceUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			garam.read = reply{200, callDoneIs}
			s := inRun(t, garam, &delegation{}, &clock{now: time.Now()})

			assert.Contains(t, toolsOf(t, opened(t, s, aWay, "run-1")), hubtool.ReadConnectionCall)
			said, failed := calledBy(t, s, aWay, "run-1", hubtool.ReadConnectionCall, map[string]any{"id": aCall})

			assert.False(t, failed, said)
			assert.Equal(t, foundIt, said)
		})
	}
}

// A connector that started again knows none of the tools it listed to the run.
func TestService_SaysThatToolsCannotBeReadWhereItKnewThemBefore(t *testing.T) {
	garam := notes(reply{200, callDoneIs})
	garam.status = http.StatusServiceUnavailable
	s := inRun(t, garam, &delegation{}, &clock{now: time.Now()})

	said, failed := calledBy(t, s, aWay, "run-1", writeTool, map[string]any{})

	assert.True(t, failed)
	assert.Contains(t, said, "nothing was sent: the tools of your organization's connections cannot be read now")
	assert.Empty(t, garam.calls())
	garam.status = 0
	_, err := opened(t, s, aWay, "run-2").CallTool(t.Context(), &mcp.CallToolParams{Name: "notes__gone"})
	assert.ErrorContains(t, err, "unknown tool", "one that is not there is told so")
}

// A call ends before the workspace's tool proxy gives it up, which a bot would take for one to make again: the
// time it takes to read the tools is part of its own.
func TestService_EndsACallInTimeWithTheReadingOfTheToolsInIt(t *testing.T) {
	garam := notes(reply{})
	garam.pages = garam.pages[1:]
	at := &clock{now: time.Now()}
	s := inRun(t, garam, &delegation{}, at)
	s.WaitFor(time.Millisecond, 700*time.Millisecond)
	session := opened(t, s, aWay, "run-1")
	// They are read again in the request of the call.
	at.now = at.now.Add(time.Hour)
	garam.mu.Lock()
	garam.slow = 400 * time.Millisecond
	garam.mu.Unlock()

	from := time.Now()
	got, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: writeTool, Arguments: map[string]any{}})

	require.NoError(t, err)
	took := time.Since(from)
	assert.Greater(t, took, 600*time.Millisecond)
	assert.Less(t, took, time.Second)
	assert.True(t, got.IsError)
	assert.Contains(t, got.Content[0].(*mcp.TextContent).Text, notKnownYet) //nolint:forcetypeassert // it fails the test
	ids := map[string]bool{}
	for _, body := range garam.calls() {
		ids[string(body["requestId"])] = true
	}
	assert.Greater(t, len(garam.calls()), 1)
	assert.Len(t, ids, 1, "asked again, a call is the same one")
}

func TestService_TakesNoConnectionsToolOfNoRun(t *testing.T) {
	garam := notes(reply{200, callDoneIs})
	s := inRun(t, garam, &delegation{}, &clock{now: time.Now()})

	for _, name := range []string{searchTool, hubtool.ReadConnectionCall} {
		_, err := s.CallControllerTool(t.Context(), keeper, bottasks.Tool, name, json.RawMessage(`{}`))
		assert.ErrorIs(t, err, toolproxy.ErrUnknownTool, name)
	}

	assert.Empty(t, garam.took)
	assert.False(t, slices.Contains(s.Kept(), keeperGRN))
}
