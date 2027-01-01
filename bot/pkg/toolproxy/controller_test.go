package toolproxy_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	toolproxyapi "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// memorySink is a Sink holding one bot's controller-mode entries hub and mail, which records each call
// and answers the text it was given.
type memorySink struct {
	// listed counts the reads of the tools.
	listed atomic.Int32
	bot    toolproxy.Bot
	list   []daemon.Tool

	mu    sync.Mutex
	calls []sinkCall
}

// sinkCall is one call a memorySink took.
type sinkCall struct {
	bot        toolproxy.Bot
	tool, name string
	run        string
	way        bool
	arguments  json.RawMessage
}

func (s *memorySink) ControllerTools(_ context.Context, bot toolproxy.Bot, tool string) ([]daemon.Tool, error) {
	s.listed.Add(1)
	if bot != s.bot || tool != "hub" && tool != "mail" {
		return nil, toolproxy.ErrUnknown
	}
	return s.list, nil
}

func (s *memorySink) CallControllerTool(ctx context.Context, bot toolproxy.Bot, tool, name string, arguments json.RawMessage) (daemon.ToolAnswer, error) {
	if _, err := s.ControllerTools(context.Background(), bot, tool); err != nil {
		return daemon.ToolAnswer{}, err
	}
	if name != "echo" {
		return daemon.ToolAnswer{}, toolproxy.ErrUnknownTool
	}
	s.mu.Lock()
	run, way := toolproxy.CallRun(ctx)
	s.calls = append(s.calls, sinkCall{bot: bot, tool: tool, name: name, run: run, way: way, arguments: arguments})
	s.mu.Unlock()
	var args struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return daemon.ToolAnswer{}, err
	}
	text, _ := json.Marshal(map[string]string{"type": "text", "text": args.Text})
	return daemon.ToolAnswer{Content: []json.RawMessage{text}}, nil
}

func (s *memorySink) taken() []sinkCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sinkCall(nil), s.calls...)
}

// controllerRig is a Controller over a memorySink, served by an httptest server.
type controllerRig struct {
	sink   *memorySink
	mode   *toolproxy.Controller
	server *httptest.Server
	// ahead is how far the mode's clock is past the wall clock, in nanoseconds.
	ahead *atomic.Int64
}

func newControllerRig(t *testing.T, alwaysLoaded ...string) *controllerRig {
	t.Helper()
	sink := &memorySink{
		bot: toolproxy.Bot{Name: "ada", UID: "uid-ada"},
		list: []daemon.Tool{{
			Name: "echo", Description: "Says the text back",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`),
		}, {
			// gone is listed, but the client no longer holds it, as when its list moved between the
			// list a call was checked against and the call.
			Name: "gone", Description: "Was dropped by the client",
			InputSchema: json.RawMessage(`{"type":"object"}`),
		}},
	}
	ahead := &atomic.Int64{}
	now := time.Now()
	mode, err := toolproxy.NewController(toolproxy.ControllerConfig{Sink: sink, SigningKey: newKey(t), AlwaysLoaded: alwaysLoaded,
		Now: func() time.Time { return now.Add(time.Duration(ahead.Load())) }})
	require.NoError(t, err)
	server := httptest.NewServer(mode.Surface())
	t.Cleanup(server.Close)
	return &controllerRig{sink: sink, mode: mode, server: server, ahead: ahead}
}

// instructedSink is a memorySink that also has words about its entries.
type instructedSink struct {
	*memorySink
	said string
	err  error
}

func (s instructedSink) ControllerInstructions(context.Context, toolproxy.Bot, string) (string, error) {
	return s.said, s.err
}

// bearer adds a tool token to each request it sends.
type bearer struct {
	token string
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

// connect opens an MCP session to tool's path under token.
func (g *controllerRig) connect(t *testing.T, tool, token string) (*mcp.ClientSession, error) {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "garam-test", Version: "0"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:   g.server.URL + toolproxyapi.ToolsPath + tool,
		HTTPClient: &http.Client{Transport: bearer{token: token}},
	}, nil)
	if err == nil {
		t.Cleanup(func() { _ = session.Close() })
	}
	return session, err
}

// post sends one JSON-RPC body to tool's path under token, and answers the status and the error code.
func (g *controllerRig) post(t *testing.T, tool, token string) (int, toolproxyapi.Code) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, g.server.URL+toolproxyapi.ToolsPath+tool,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	var body toolproxyapi.ErrorBody
	_ = json.NewDecoder(res.Body).Decode(&body)
	return res.StatusCode, body.Error
}

func TestController_IssueRefusesABotOrEntryTheSinkDoesNotHold(t *testing.T) {
	g := newControllerRig(t)

	_, _, err := g.mode.Issue(t.Context(), toolproxy.Bot{Name: "ada", UID: "uid-other"}, "hub")
	require.ErrorIs(t, err, toolproxy.ErrUnknown)
	_, _, err = g.mode.Issue(t.Context(), g.sink.bot, "news")
	require.ErrorIs(t, err, toolproxy.ErrUnknown)

	token, life, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	assert.NotEmpty(t, token)
	assert.Equal(t, toolproxyapi.MaxTokenLife, life)
}

func TestController_RefusesARequestWithoutTheTokenOfItsTool(t *testing.T) {
	g := newControllerRig(t)
	token, _, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)

	tests := []struct {
		name   string
		tool   string
		token  string
		status int
		code   toolproxyapi.Code
	}{
		{name: "no token", tool: "hub", status: http.StatusUnauthorized, code: toolproxyapi.CodeInvalidToken},
		{name: "a token Controller did not sign", tool: "hub", token: "e30.e30.e30", status: http.StatusUnauthorized, code: toolproxyapi.CodeInvalidToken},
		{name: "the token of another tool", tool: "mail", token: token, status: http.StatusForbidden, code: toolproxyapi.CodeForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, code := g.post(t, tt.tool, tt.token)
			assert.Equal(t, tt.status, status)
			assert.Equal(t, tt.code, code)
		})
	}
	assert.Empty(t, g.sink.taken())
}

// A token stays valid after its bot loses the entry, so the surface reads the sink on each request.
func TestController_RefusesATokenWhoseBotNoLongerDeclaresTheTool(t *testing.T) {
	g := newControllerRig(t)
	token, _, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	g.sink.bot.UID = "uid-later"

	status, code := g.post(t, "hub", token)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, toolproxyapi.CodeForbidden, code)
}

func TestController_ListsTheSinksToolsAndHandsACallToItAsTheTokensBot(t *testing.T) {
	g := newControllerRig(t)
	token, _, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	session, err := g.connect(t, "hub", token)
	require.NoError(t, err)

	listed, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, listed.Tools, 2)
	assert.Equal(t, "echo", listed.Tools[0].Name)
	assert.Equal(t, "Says the text back", listed.Tools[0].Description)
	assert.Equal(t, "gone", listed.Tools[1].Name)

	got, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"text": "hi"}})
	require.NoError(t, err)
	assert.False(t, got.IsError)
	require.Len(t, got.Content, 1)
	text, ok := got.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	assert.Equal(t, "hi", text.Text)

	taken := g.sink.taken()
	require.Len(t, taken, 1)
	assert.Equal(t, g.sink.bot, taken[0].bot, "the bot is the token's, never the request's")
	assert.Equal(t, "hub", taken[0].tool)
	assert.JSONEq(t, `{"text":"hi"}`, string(taken[0].arguments))
}

// A tool named as always loaded carries the _meta Claude Code reads, and no other does.
func TestController_AsksForTheAlwaysLoadedToolsToBeSentWithEveryRequest(t *testing.T) {
	g := newControllerRig(t, "echo")
	token, _, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	session, err := g.connect(t, "hub", token)
	require.NoError(t, err)

	listed, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)

	require.Len(t, listed.Tools, 2)
	assert.Equal(t, true, listed.Tools[0].Meta["anthropic/alwaysLoad"])
	assert.NotContains(t, listed.Tools[1].Meta, "anthropic/alwaysLoad")
}

func TestController_AnswersAToolAbsentFromTheListAsMCPAnswersAnUnknownTool(t *testing.T) {
	g := newControllerRig(t)
	token, _, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	session, err := g.connect(t, "hub", token)
	require.NoError(t, err)

	_, err = session.CallTool(t.Context(), &mcp.CallToolParams{Name: "shout", Arguments: map[string]any{}})
	var rpc *jsonrpc.Error
	require.True(t, errors.As(err, &rpc), "a JSON-RPC error, got %v", err)
	assert.Equal(t, int64(toolproxy.UnknownToolCode), rpc.Code)
	assert.Empty(t, g.sink.taken())
}

func TestController_AnswersAListedToolTheClientNoLongerHoldsAsAnUnknownTool(t *testing.T) {
	g := newControllerRig(t)
	token, _, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)
	session, err := g.connect(t, "hub", token)
	require.NoError(t, err)

	_, err = session.CallTool(t.Context(), &mcp.CallToolParams{Name: "gone", Arguments: map[string]any{}})
	var rpc *jsonrpc.Error
	require.True(t, errors.As(err, &rpc), "a JSON-RPC error, got %v", err)
	assert.Equal(t, int64(toolproxy.UnknownToolCode), rpc.Code)
	assert.Empty(t, g.sink.taken())
}

// A place that signs with a new key at each start says to try again while it issues its bots new
// tokens, and takes a new token at once.
func TestController_AsksATokenFromBeforeAStartToTryAgainWhileWarming(t *testing.T) {
	sink := &memorySink{bot: toolproxy.Bot{Name: "ada", UID: "uid-ada"}}
	now := time.Now()
	clock := func() time.Time { return now }
	start := func() *controllerRig {
		mode, err := toolproxy.NewController(toolproxy.ControllerConfig{
			Sink: sink, SigningKey: newKey(t), Now: clock, Warming: 10 * time.Minute,
		})
		require.NoError(t, err)
		server := httptest.NewServer(mode.Surface())
		t.Cleanup(server.Close)
		return &controllerRig{sink: sink, mode: mode, server: server}
	}
	old, _, err := start().mode.Issue(t.Context(), sink.bot, "hub")
	require.NoError(t, err)
	restarted := start()

	status, code := restarted.post(t, "hub", old)
	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.Equal(t, toolproxyapi.CodeTemporarilyUnavailable, code)
	status, _ = restarted.post(t, "hub", "")
	assert.Equal(t, http.StatusUnauthorized, status, "a request with no token is not one from before the start")
	token, _, err := restarted.mode.Issue(t.Context(), sink.bot, "hub")
	require.NoError(t, err)
	_, err = restarted.connect(t, "hub", token)
	require.NoError(t, err)

	now = now.Add(10 * time.Minute)
	status, code = restarted.post(t, "hub", old)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, toolproxyapi.CodeInvalidToken, code)
}

// DMN-9 and CTRL-3: initialize answers what the sink says of the entry, and a sink that fails to say it
// still has its tools served.
func TestController_AnswersInitializeWithTheSinksInstructions(t *testing.T) {
	for name, c := range map[string]struct {
		said, want string
		err        error
	}{
		"said":   {said: "You are kim.", want: "You are kim."},
		"failed": {said: "half", err: errors.New("not read"), want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			g := newControllerRig(t)
			mode, err := toolproxy.NewController(toolproxy.ControllerConfig{
				Sink: instructedSink{memorySink: g.sink, said: c.said, err: c.err}, SigningKey: newKey(t),
			})
			require.NoError(t, err)
			server := httptest.NewServer(mode.Surface())
			t.Cleanup(server.Close)
			g.mode, g.server = mode, server
			token, _, err := mode.Issue(t.Context(), g.sink.bot, "hub")
			require.NoError(t, err)

			session, err := g.connect(t, "hub", token)

			require.NoError(t, err)
			assert.Equal(t, c.want, session.InitializeResult().Instructions)
			listed, err := session.ListTools(t.Context(), nil)
			require.NoError(t, err)
			assert.NotEmpty(t, listed.Tools)
		})
	}
}

// runSink is a memorySink that keeps the run of each list it is asked for.
type runSink struct {
	*memorySink
	runs []string
}

func (s *runSink) ControllerTools(ctx context.Context, bot toolproxy.Bot, tool string) ([]daemon.Tool, error) {
	run, _ := toolproxy.CallRun(ctx)
	s.runs = append(s.runs, run)
	return s.memorySink.ControllerTools(ctx, bot, tool)
}

func TestController_TellsTheSinkTheRunItListsTheToolsFor(t *testing.T) {
	g := newControllerRig(t)
	sink := &runSink{memorySink: g.sink}
	mode, err := toolproxy.NewController(toolproxy.ControllerConfig{Sink: sink, SigningKey: newKey(t)})
	require.NoError(t, err)
	server := httptest.NewServer(mode.Surface())
	t.Cleanup(server.Close)
	g.server = server
	token, _, err := mode.IssueOf(t.Context(), sink.bot, "hub", "way", "run-1")
	require.NoError(t, err)
	open, _, err := mode.Issue(t.Context(), sink.bot, "hub")
	require.NoError(t, err)
	sink.runs = nil

	g.post(t, "hub", token)
	g.post(t, "hub", open)

	assert.Equal(t, []string{"run-1", ""}, sink.runs)
}

// A connected service writes its tools' schemas, and the MCP library panics at some of them.
func TestController_ServesTheOthersWhereTheLibraryTakesNotOneToolsSchema(t *testing.T) {
	g := newControllerRig(t)
	g.sink.list = append([]daemon.Tool{
		{Name: "odd", InputSchema: json.RawMessage(`{"type":"object","x-mcp-header":"X"}`)},
		{Name: "listless", InputSchema: json.RawMessage(`{"type":"array"}`)},
	}, g.sink.list...)
	token, _, err := g.mode.Issue(t.Context(), g.sink.bot, "hub")
	require.NoError(t, err)

	session, err := g.connect(t, "hub", token)

	require.NoError(t, err)
	listed, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	assert.Equal(t, []string{"echo", "gone"}, names)
}
