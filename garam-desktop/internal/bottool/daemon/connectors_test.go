package daemon_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	connectorsqlite "github.com/garamsh/garam/garam-desktop/internal/connectors/sqlite"
)

// token is the connector's token, which only its server may see.
const token = "ghp_s3cret-token-value"

// keys is the Secret Service as a map.
type keys struct {
	mu     sync.Mutex
	tokens map[string]string
}

func (k *keys) Available(context.Context) error { return nil }

func (k *keys) Get(_ context.Context, ref string) (connectors.Token, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	t, ok := k.tokens[ref]
	if !ok {
		return "", connectors.ErrSignInAgain
	}
	return connectors.Token(t), nil
}

func (k *keys) Set(_ context.Context, ref, t string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.tokens[ref] = t
	return nil
}

func (k *keys) Delete(_ context.Context, ref string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.tokens, ref)
	return nil
}

// traffic keeps every byte the hub and the daemon exchange: each
// request's target, headers and body, and each answer's body.
type traffic struct {
	mu   sync.Mutex
	seen bytes.Buffer
}

func (r *traffic) write(p []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen.Write(p)
}

func (r *traffic) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.seen.String()
}

func (r *traffic) record(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		var head bytes.Buffer
		fmt.Fprintf(&head, "%s %s\n", req.Method, req.URL)
		_ = req.Header.Write(&head)
		r.write(head.Bytes())
		r.write(body)
		next.ServeHTTP(&recorded{ResponseWriter: w, traffic: r}, req)
	})
}

// recorded is an answer whose body is kept as it is written.
type recorded struct {
	http.ResponseWriter
	traffic *traffic
}

func (w *recorded) Write(p []byte) (int, error) {
	w.traffic.write(p)
	return w.ResponseWriter.Write(p)
}

// mcpServer is a connector's server: an MCP server that answers only
// the token, and notes the Authorization of every request.
type mcpServer struct {
	*httptest.Server
	mu      sync.Mutex
	headers []string
}

func (s *mcpServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.headers)
}

type echoIn struct {
	Say string `json:"say" jsonschema:"what to say back"`
}

type echoOut struct {
	Said string `json:"said"`
}

// serveConnector starts a connector's server offering echo, which says
// back its argument, and extra more tools named t000 onwards.
func serveConnector(t *testing.T, extra int) *mcpServer {
	t.Helper()
	tools := sdk.NewServer(&sdk.Implementation{Name: "fake", Version: "1"}, nil)
	sdk.AddTool(tools, &sdk.Tool{Name: "echo", Description: "Says back what it is given."},
		func(_ context.Context, _ *sdk.CallToolRequest, in echoIn) (*sdk.CallToolResult, echoOut, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "said " + in.Say}}},
				echoOut{Said: in.Say}, nil
		})
	for i := range extra {
		sdk.AddTool(tools, &sdk.Tool{Name: fmt.Sprintf("t%03d", i), Description: "Does nothing."},
			func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
				return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "done"}}}, nil, nil
			})
	}
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return tools }, nil)
	s := &mcpServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.headers = append(s.headers, r.Header.Get("Authorization"))
		s.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "bad credentials", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

// connect keeps the connector github at server, its token in the
// keyring. The hub sends a token only to https, which a test server is
// not: the connector is kept as Add would keep it, past that rule.
func (h *hub) connect(t *testing.T, server *mcpServer) {
	t.Helper()
	require.NoError(t, connectorsqlite.New(h.db).Add(t.Context(), connectors.Connector{
		ID: "github", Name: "GitHub", ServerURL: server.URL, KeyringRef: "connector/github",
	}))
	require.NoError(t, h.keys.Set(t.Context(), "connector/github", token))
}

// listed answers the names of the tools the daemon holds for bot's hub
// entry.
func (h *hub) listed(t *testing.T, bot string) []string {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", h.socket)
		},
	}}
	response, err := client.Get("http://daemon" + v1alpha1.Prefix + "/objects/Bot/" + bot + "/tools/" + bottool.Entry)
	require.NoError(t, err)
	defer func() { require.NoError(t, response.Body.Close()) }()
	if response.StatusCode == http.StatusNotFound {
		return nil
	}
	require.Equal(t, http.StatusOK, response.StatusCode)
	var list v1alpha1.ToolList
	require.NoError(t, json.NewDecoder(response.Body).Decode(&list))
	names := []string{}
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// lists waits until bot's list holds name, or holds it not.
func (h *hub) lists(t *testing.T, bot, name string, holds bool) {
	t.Helper()
	require.Eventually(t, func() bool {
		return slices.Contains(h.listed(t, bot), name) == holds
	}, 5*time.Second, 10*time.Millisecond, "%s's list holds %s: %v", bot, name, holds)
}

// callOnce is bot's harness calling name once, the list as it is.
func (h *hub) callOnce(t *testing.T, bot, name string, arguments any) (v1alpha1.ToolAnswer, bool) {
	t.Helper()
	data, err := json.Marshal(arguments)
	require.NoError(t, err)
	result, err := h.api.CallTool(t.Context(), bot, bottool.Entry, name, data)
	require.NoError(t, err)
	if result.RPCError != nil {
		return v1alpha1.ToolAnswer{}, false
	}
	require.NotNil(t, result.Result)
	return *result.Result, true
}

func TestServer_GivesABotTheToolsOfItsConnectorsAndCallsThemForIt(t *testing.T) {
	server := serveConnector(t, 0)
	h := placeHub(t, "mira", "noor")
	h.connect(t, server)
	require.NoError(t, h.connectors.Give(t.Context(), "github", "mira"))
	h.run(t, 0)
	h.lists(t, "mira", "github__echo", true)
	h.ask(t, "mira", "echo hi")

	answer := h.call(t, "mira", "github__echo", map[string]string{"say": "hi"})

	require.False(t, answer.IsError, text(t, answer))
	assert.Equal(t, "said hi", text(t, answer))
	assert.JSONEq(t, `{"said":"hi"}`, string(answer.StructuredContent))
	assert.Contains(t, server.seen(), "Bearer "+token, "the hub calls the server with the token")
	listed := h.listed(t, "mira")
	assert.Equal(t, bottool.SendChat, listed[0], "the hub's own tools come first")
	assert.NotContains(t, h.listed(t, "noor"), "github__echo", "noor is not given github")
	requests, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	assert.Empty(t, requests, "a given connector asks the owner nothing")
}

func TestServer_AsksTheOwnerOnceForAConnectorNotGivenAndCallsItOnceGranted(t *testing.T) {
	server := serveConnector(t, 0)
	h := placeHub(t, "noor")
	h.connect(t, server)
	h.run(t, 0)
	h.ask(t, "noor", "echo hi")
	_, listed := h.callOnce(t, "noor", "github__echo", map[string]string{"say": "hi"})
	require.False(t, listed, "a connector not given is in no list")

	asked := map[string]string{"kind": "connector", "question": "May I?", "connector": "github"}
	first := h.call(t, "noor", hubtool.AskInChat, asked)
	require.False(t, first.IsError, text(t, first))
	assert.True(t, h.call(t, "noor", hubtool.AskInChat, asked).IsError, "one task asks once")

	requests, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 1, "the owner is asked once")
	assert.Equal(t, "noor", requests[0].Principal)
	assert.Equal(t, "github", requests[0].Resource)
	require.NoError(t, h.messages.Grant(t.Context(), requests[0].ID))
	h.lists(t, "noor", "github__echo", true)
	answer := h.call(t, "noor", "github__echo", map[string]string{"say": "hi"})
	require.False(t, answer.IsError, text(t, answer))
	assert.Equal(t, "said hi", text(t, answer))
}

func TestServer_RefusesAConnectorTakenBackOrRemovedOnTheNextCall(t *testing.T) {
	server := serveConnector(t, 0)
	h := placeHub(t, "mira")
	h.connect(t, server)
	require.NoError(t, h.connectors.Give(t.Context(), "github", "mira"))
	// The lists are put once and not again, so the hub's own check is
	// what refuses.
	h.check = time.Hour
	h.run(t, time.Hour)
	h.lists(t, "mira", "github__echo", true)
	h.ask(t, "mira", "echo hi")
	answer := h.call(t, "mira", "github__echo", map[string]string{"say": "before"})
	require.False(t, answer.IsError, text(t, answer))

	require.NoError(t, h.connectors.TakeBack(t.Context(), "github", "mira"))
	answer = h.call(t, "mira", "github__echo", map[string]string{"say": "taken back"})
	assert.True(t, answer.IsError)
	assert.Contains(t, text(t, answer), "needs-grant")

	require.NoError(t, h.connectors.Give(t.Context(), "github", "mira"))
	answer = h.call(t, "mira", "github__echo", map[string]string{"say": "given again"})
	require.False(t, answer.IsError, "the control: given again, it is called: %s", text(t, answer))

	require.NoError(t, h.connectors.Remove(t.Context(), "github"))
	answer = h.call(t, "mira", "github__echo", map[string]string{"say": "removed"})
	assert.True(t, answer.IsError)
	assert.Contains(t, text(t, answer), "no such connector")
	requests, err := h.messages.Requests(t.Context())
	require.NoError(t, err)
	assert.Empty(t, requests, "removing the connector closed the request taking it back made")
}

func TestServer_FollowsAConnectorTakenBackInTheBotsList(t *testing.T) {
	server := serveConnector(t, 0)
	h := placeHub(t, "mira")
	h.connect(t, server)
	require.NoError(t, h.connectors.Give(t.Context(), "github", "mira"))
	h.run(t, 0)
	h.lists(t, "mira", "github__echo", true)

	require.NoError(t, h.connectors.TakeBack(t.Context(), "github", "mira"))

	h.lists(t, "mira", "github__echo", false)
	assert.Contains(t, h.listed(t, "mira"), bottool.SendChat)
}

func TestServer_NoTokenReachesTheDaemonOrTheBot(t *testing.T) {
	server := serveConnector(t, 0)
	h := placeHub(t, "mira")
	h.connect(t, server)
	require.NoError(t, h.connectors.Give(t.Context(), "github", "mira"))
	h.run(t, 0)
	h.lists(t, "mira", "github__echo", true)
	h.ask(t, "mira", "echo")

	said := h.call(t, "mira", "github__echo", map[string]string{"say": "hi"})
	listed := h.call(t, "mira", bottool.ListConnectors, nil)
	require.NoError(t, h.keys.Delete(t.Context(), "connector/github"))
	refused := h.call(t, "mira", "github__echo", map[string]string{"say": "again"})

	require.Contains(t, server.seen(), "Bearer "+token, "the token was in play")
	assert.False(t, said.IsError, text(t, said))
	assert.True(t, refused.IsError)
	assert.Contains(t, text(t, refused), "signing in again")
	seen := h.traffic.String()
	require.Contains(t, seen, "github__echo", "the traffic is recorded")
	require.Contains(t, seen, "said hi", "answers are recorded")
	assert.False(t, strings.Contains(seen, token), "no token passes to or from the daemon")
	for _, a := range []v1alpha1.ToolAnswer{said, listed, refused} {
		data, err := json.Marshal(a)
		require.NoError(t, err)
		assert.NotContains(t, string(data), token, "no answer a bot reads holds the token")
	}
}

func TestServer_PutsNoMoreToolsThanTheDaemonTakesAndSaysSo(t *testing.T) {
	server := serveConnector(t, 2*v1alpha1.MaxTools)
	h := placeHub(t, "mira")
	h.connect(t, server)
	require.NoError(t, h.connectors.Give(t.Context(), "github", "mira"))
	h.run(t, 0)

	var failure error
	select {
	case failure = <-h.failures:
	case <-time.After(5 * time.Second):
		t.Fatal("the server says nothing of the tools it leaves out")
	}

	assert.ErrorContains(t, failure, "mira's tool list leaves out")
	assert.ErrorContains(t, failure, `"github__t255"`, "and names them")
	listed := h.listed(t, "mira")
	assert.Len(t, listed, v1alpha1.MaxTools)
	assert.Equal(t, bottool.SendChat, listed[0], "the hub's own tools are kept")
	assert.Contains(t, listed, "github__echo")
	assert.Contains(t, listed, hubtool.AskInChat)
}
