package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
)

// GaramBot is one bot a place of the garam mode holds: its identity and its garam-mode entries,
// each with the MCP tools the place's client offers for it (GARAM-3). An entry with a nil list is
// one the client gave no list for.
type GaramBot struct {
	Namespace, Name, UID string
	Entries              map[string][]GaramTool
}

// GaramTool is one MCP tool a client offers.
type GaramTool struct {
	Name, Description string
	InputSchema       json.RawMessage
}

// GaramCall is one call the place hands its client: the bot its token names, the entry and the MCP
// tool called, and the arguments as the harness sent them.
type GaramCall struct {
	Bot       GaramBot
	Entry     string
	Name      string
	Arguments json.RawMessage
}

// GaramAnswer is a client's answer to a call: the one text of a CallToolResult, and whether it is a
// tool error.
type GaramAnswer struct {
	Text    string
	IsError bool
}

// GaramPlace is a place serving the garam mode, as its GaramSubject started it for one case.
type GaramPlace struct {
	// Issue issues a tool token of bot's garam-mode entry, as the place's issuer does, and answers its
	// life in seconds (GARAM-1). It fails for a bot or entry the place does not hold.
	Issue func(bot GaramBot, entry string) (token string, expiresIn int64, err error)
	// Socket is the path of the Unix socket the entry's tool surface is served on (GARAM-2).
	Socket func(entry string) string
	// SetBot holds b at the place, replacing the bot of its UID. RemoveBot drops it.
	SetBot    func(b GaramBot)
	RemoveBot func(uid string)
}

// GaramSubject starts a place of the garam mode for one case, whose client answers each call by
// answer.
type GaramSubject struct {
	Start func(t *testing.T, answer func(GaramCall) GaramAnswer) *GaramPlace
}

// GaramCase is one case of the garam suite.
type GaramCase struct {
	Requirement, Name string
	run               func(t *testing.T, g *garamEnv)
}

// RunGaram runs every case of the garam mode against subject, each a subtest named
// <requirement>/<case>.
func RunGaram(t *testing.T, subject GaramSubject) {
	t.Helper()
	for _, c := range GaramCases() {
		t.Run(c.Requirement+"/"+c.Name, func(t *testing.T) {
			g := &garamEnv{}
			g.place = subject.Start(t, g.answer)
			c.run(t, g)
		})
	}
}

// GaramCases are the cases of the garam mode (README.md §The garam mode).
func GaramCases() []GaramCase {
	return []GaramCase{
		{"GARAM-1", "the place issues a token of a garam-mode entry it holds, and none of another", garamIssue},
		{"GARAM-2", "an entry's socket serves its root alone", garamRootOnly},
		{"GARAM-2", "a call without the token of its entry is refused, as CALL-2 refuses it", garamToken},
		{"GARAM-3", "the surface answers initialize and lists exactly the client's tools", garamList},
		{"GARAM-3", "a call reaches the client as the token's bot, and its answer reaches the harness", garamCall},
		{"GARAM-3", "a call of a tool absent from the list is an unknown tool, and reaches no client", garamUnknown},
	}
}

// garamEnv is one case's place and the calls its client took.
type garamEnv struct {
	place *GaramPlace

	mu    sync.Mutex
	calls []GaramCall
}

// answer is the case's client: it records each call and answers its arguments' text, a tool error
// where they say so.
func (g *garamEnv) answer(call GaramCall) GaramAnswer {
	g.mu.Lock()
	g.calls = append(g.calls, call)
	g.mu.Unlock()
	var args struct {
		Text string `json:"text"`
		Fail bool   `json:"fail"`
	}
	_ = json.Unmarshal(call.Arguments, &args)

	return GaramAnswer{Text: args.Text, IsError: args.Fail}
}

func (g *garamEnv) taken() []GaramCall {
	g.mu.Lock()
	defer g.mu.Unlock()

	return slices.Clone(g.calls)
}

// garamBot is the bot each case holds: entry hub offers echo, entry mail no list.
func garamBot() GaramBot {
	return GaramBot{
		Namespace: "default", Name: "ada", UID: "2f9c4d0e-6a51-4d8e-9a77-3b1c0e5f7a10",
		Entries: map[string][]GaramTool{
			"hub": {{
				Name: "echo", Description: "answers its text",
				InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`),
			}},
			"mail": nil,
		},
	}
}

// held holds the case's bot and answers it with a token of entry.
func (g *garamEnv) held(t *testing.T, entry string) (GaramBot, string) {
	t.Helper()
	bot := garamBot()
	g.place.SetBot(bot)
	token, _, err := g.place.Issue(bot, entry)
	require.NoError(t, err, "issue a token of the held bot's entry %s", entry)

	return bot, token
}

// rpcAnswer is the answer to one JSON-RPC request the suite sends.
type rpcAnswer struct {
	status int
	header http.Header
	body   []byte
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code int `json:"code"`
	} `json:"error"`
}

// post sends one JSON-RPC request to path on entry's socket, as MCP's Streamable HTTP transport
// does, with token, and reads its answer.
func (g *garamEnv) post(t *testing.T, entry, path, token, method string, params any) rpcAnswer {
	t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://garam"+path, bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", mcpVersion)
	if token != "" {
		req.Header.Set(v1alpha1.HeaderAuthorization, "Bearer "+token)
	}
	socket := g.place.Socket(entry)
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	require.NoError(t, err, "reach the entry's socket")
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	a := rpcAnswer{status: resp.StatusCode, header: resp.Header, body: raw}
	if resp.StatusCode == http.StatusOK {
		require.NoError(t, json.Unmarshal(jsonOf(raw), &a), "the answer is a JSON-RPC message: %s", raw)
	}

	return a
}

// jsonOf is the JSON of an answer, read out of its one event where it came as a stream.
func jsonOf(raw []byte) []byte {
	for line := range strings.SplitSeq(string(raw), "\n") {
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			return []byte(strings.TrimSpace(data))
		}
	}

	return raw
}

// mcpVersion is the MCP protocol version the suite speaks.
const mcpVersion = "2025-06-18"

func initializeParams() map[string]any {
	return map[string]any{
		"protocolVersion": mcpVersion, "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "conformance", "version": "1"},
	}
}

func garamIssue(t *testing.T, g *garamEnv) {
	bot, token := g.held(t, "hub")
	assert.NotEmpty(t, token)
	_, expiresIn, err := g.place.Issue(bot, "mail")
	require.NoError(t, err, "an entry the client gave no list for still has a token")
	assert.Positive(t, expiresIn)
	assert.LessOrEqual(t, expiresIn, int64(v1alpha1.MaxTokenLife/time.Second), "TOKEN-1's hour")

	_, _, err = g.place.Issue(bot, "calendar")
	require.Error(t, err, "an entry the bot does not declare")
	other := bot
	other.UID = "9d0a3b1c-0e5f-4a7d-8b6c-2e4f6a8c0b1d"
	_, _, err = g.place.Issue(other, "hub")
	require.Error(t, err, "a bot of the name the place does not hold")
}

func garamRootOnly(t *testing.T, g *garamEnv) {
	_, token := g.held(t, "hub")
	for _, path := range []string{"/mcp", v1alpha1.ToolsPath + "hub", "/%2F"} {
		a := g.post(t, "hub", path, token, "initialize", initializeParams())
		assert.Equal(t, http.StatusNotFound, a.status, "path %s", path)
		assertCode(t, a.body, v1alpha1.CodeNotFound)
	}
	a := g.post(t, "hub", "/", token, "initialize", initializeParams())
	assert.Equal(t, http.StatusOK, a.status, "control: the root is served: %s", a.body)
	assert.Empty(t, g.taken(), "nothing reached the client")
}

func garamToken(t *testing.T, g *garamEnv) {
	bot, hub := g.held(t, "hub")
	mail, _, err := g.place.Issue(bot, "mail")
	require.NoError(t, err)

	a := g.post(t, "hub", "/", "", "initialize", initializeParams())
	assert.Equal(t, http.StatusUnauthorized, a.status, "no token")
	assertCode(t, a.body, v1alpha1.CodeInvalidToken)
	assert.True(t, strings.HasPrefix(a.header.Get(v1alpha1.HeaderAuthenticate), "Bearer"), "the challenge is Bearer")
	a = g.post(t, "hub", "/", hub+"x", "initialize", initializeParams())
	assert.Equal(t, http.StatusUnauthorized, a.status, "an altered token")
	a = g.post(t, "hub", "/", mail, "initialize", initializeParams())
	assert.Equal(t, http.StatusForbidden, a.status, "the token of another entry")
	assertCode(t, a.body, v1alpha1.CodeForbidden)

	g.place.RemoveBot(bot.UID)
	a = g.post(t, "hub", "/", hub, "initialize", initializeParams())
	assert.Equal(t, http.StatusForbidden, a.status, "the token of a bot the place no longer holds")
	g.place.SetBot(bot)
	a = g.post(t, "hub", "/", hub, "initialize", initializeParams())
	assert.Equal(t, http.StatusOK, a.status, "control: the bot held again: %s", a.body)
	assert.Empty(t, g.taken(), "nothing reached the client")
}

func garamList(t *testing.T, g *garamEnv) {
	bot, hub := g.held(t, "hub")
	a := g.post(t, "hub", "/", hub, "initialize", initializeParams())
	require.Equal(t, http.StatusOK, a.status, "initialize: %s", a.body)
	var init struct {
		ProtocolVersion string `json:"protocolVersion"`
		Capabilities    struct {
			Tools *json.RawMessage `json:"tools"`
		} `json:"capabilities"`
	}
	require.NoError(t, json.Unmarshal(a.Result, &init))
	assert.NotEmpty(t, init.ProtocolVersion)
	assert.NotNil(t, init.Capabilities.Tools, "the server offers tools")

	names := func(entry, token string) []string {
		a := g.post(t, entry, "/", token, "tools/list", map[string]any{})
		require.Equal(t, http.StatusOK, a.status, "tools/list: %s", a.body)
		var list struct {
			Tools []struct {
				Name        string          `json:"name"`
				Description string          `json:"description"`
				InputSchema json.RawMessage `json:"inputSchema"`
			} `json:"tools"`
		}
		require.NoError(t, json.Unmarshal(a.Result, &list))
		out := []string{}
		for _, tool := range list.Tools {
			out = append(out, tool.Name)
			if tool.Name == "echo" {
				assert.Equal(t, "answers its text", tool.Description)
				assert.JSONEq(t, `{"type":"object","properties":{"text":{"type":"string"}}}`, string(tool.InputSchema))
			}
		}
		return out
	}
	assert.Equal(t, []string{"echo"}, names("hub", hub))
	mail, _, err := g.place.Issue(bot, "mail")
	require.NoError(t, err)
	assert.Equal(t, []string{}, names("mail", mail), "an entry the client gave no list for lists none")
}

func garamCall(t *testing.T, g *garamEnv) {
	bot, hub := g.held(t, "hub")
	call := func(arguments string) (string, bool) {
		a := g.post(t, "hub", "/", hub, "tools/call", map[string]any{"name": "echo", "arguments": json.RawMessage(arguments)})
		require.Equal(t, http.StatusOK, a.status, "tools/call: %s", a.body)
		require.Nil(t, a.Error, "tools/call answered an error: %s", a.body)
		var result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		}
		require.NoError(t, json.Unmarshal(a.Result, &result))
		require.Len(t, result.Content, 1, "%s", a.Result)
		assert.Equal(t, "text", result.Content[0].Type)

		return result.Content[0].Text, result.IsError
	}
	text, failed := call(`{"text":"hello"}`)
	assert.Equal(t, "hello", text)
	assert.False(t, failed)
	text, failed = call(`{"text":"no","fail":true}`)
	assert.Equal(t, "no", text)
	assert.True(t, failed, "the client's tool error reaches the harness as one")

	taken := g.taken()
	require.Len(t, taken, 2)
	got := taken[0]
	assert.Equal(t, [3]string{bot.Namespace, bot.Name, bot.UID}, [3]string{got.Bot.Namespace, got.Bot.Name, got.Bot.UID}, "the bot is the token's")
	assert.Equal(t, "hub", got.Entry)
	assert.Equal(t, "echo", got.Name)
	assert.JSONEq(t, `{"text":"hello"}`, string(got.Arguments))
}

func garamUnknown(t *testing.T, g *garamEnv) {
	_, hub := g.held(t, "hub")
	a := g.post(t, "hub", "/", hub, "tools/call", map[string]any{"name": "absent", "arguments": map[string]any{}})
	require.Equal(t, http.StatusOK, a.status, "%s", a.body)
	require.NotNil(t, a.Error, "an unknown tool is a JSON-RPC error: %s", a.body)
	assert.Equal(t, UnknownToolCode, a.Error.Code, "MCP's answer to an unknown tool")
	assert.Empty(t, g.taken(), "nothing reached the client")
}

// UnknownToolCode is the JSON-RPC code MCP answers a call of an unknown tool with, invalid params.
const UnknownToolCode = -32602

// assertCode asserts body is ErrorBody of code.
func assertCode(t *testing.T, body []byte, code v1alpha1.Code) {
	t.Helper()
	var refused v1alpha1.ErrorBody
	if err := json.Unmarshal(body, &refused); err != nil {
		t.Errorf("the refusal is no ErrorBody: %s", body)
		return
	}
	assert.Equal(t, code, refused.Error)
}
