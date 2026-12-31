package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/mcp"
)

const token connectors.Token = "ghp_s3cret-token-value"

type echoIn struct {
	Say string `json:"say" jsonschema:"what to say back"`
}

type echoOut struct {
	Said string `json:"said"`
}

type sizeIn struct {
	Bytes int `json:"bytes"`
}

// server is a local MCP server that answers only the token it was
// given, and notes the Authorization of every request it receives.
type server struct {
	*httptest.Server
	mu      sync.Mutex
	headers []string
}

func (s *server) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.headers...)
}

// serve starts the fake server. Its tools are echo, which says back
// its argument, fail, which reports failing, size, which answers that
// many bytes, and wait, which answers once the test ends.
func serve(t *testing.T, want connectors.Token) *server {
	t.Helper()
	released := make(chan struct{})
	tools := sdk.NewServer(&sdk.Implementation{Name: "fake", Version: "1"}, nil)
	sdk.AddTool(tools, &sdk.Tool{Name: "echo", Description: "Says back what it is given.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true}},
		func(_ context.Context, _ *sdk.CallToolRequest, in echoIn) (*sdk.CallToolResult, echoOut, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "said " + in.Say}}},
				echoOut{Said: in.Say}, nil
		})
	sdk.AddTool(tools, &sdk.Tool{Name: "fail", Description: "Fails."},
		func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
			return nil, nil, errors.New("the repository is archived")
		})
	sdk.AddTool(tools, &sdk.Tool{Name: "size", Description: "Answers that many bytes."},
		func(_ context.Context, _ *sdk.CallToolRequest, in sizeIn) (*sdk.CallToolResult, any, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{
				&sdk.TextContent{Text: strings.Repeat("x", in.Bytes)},
			}}, nil, nil
		})
	sdk.AddTool(tools, &sdk.Tool{Name: "wait", Description: "Answers once the test ends."},
		func(ctx context.Context, _ *sdk.CallToolRequest, _ struct{}) (*sdk.CallToolResult, any, error) {
			select {
			case <-released:
			case <-ctx.Done():
			}
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "late"}}}, nil, nil
		})
	mcpHandler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return tools }, nil)
	s := &server{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.headers = append(s.headers, r.Header.Get("Authorization"))
		s.mu.Unlock()
		if want != "" && r.Header.Get("Authorization") != "Bearer "+string(want) {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
			http.Error(w, "bad credentials", http.StatusUnauthorized)
			return
		}
		mcpHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(func() {
		close(released)
		s.Close()
	})
	return s
}

func TestTools_ListsTheServersToolsSendingItsToken(t *testing.T) {
	s := serve(t, token)

	tools, err := mcp.New().Tools(t.Context(), s.URL, token)

	require.NoError(t, err)
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	assert.ElementsMatch(t, []string{"echo", "fail", "size", "wait"}, names)
	for _, tool := range tools {
		if tool.Name != "echo" {
			continue
		}
		assert.Equal(t, "Says back what it is given.", tool.Description)
		var schema struct {
			Type       string                     `json:"type"`
			Properties map[string]json.RawMessage `json:"properties"`
		}
		require.NoError(t, json.Unmarshal(tool.Schema, &schema))
		assert.Equal(t, "object", schema.Type)
		assert.Contains(t, schema.Properties, "say")
	}
	assert.NotEmpty(t, s.seen())
	for _, header := range s.seen() {
		assert.Equal(t, "Bearer "+string(token), header)
	}
}

func TestTools_ReadsWhatAToolSaysOfOnlyReading(t *testing.T) {
	s := serve(t, "")

	tools, err := mcp.New().Tools(t.Context(), s.URL, "")

	require.NoError(t, err)
	readOnly := map[string]bool{}
	for _, tool := range tools {
		readOnly[tool.Name] = tool.ReadOnly
	}
	assert.Equal(t, map[string]bool{"echo": true, "fail": false, "size": false, "wait": false}, readOnly)
}

func TestTools_WithoutATokenSendsNoAuthorization(t *testing.T) {
	s := serve(t, "")

	_, err := mcp.New().Tools(t.Context(), s.URL, "")

	require.NoError(t, err)
	for _, header := range s.seen() {
		assert.Empty(t, header)
	}
}

func TestCall_CallsAToolWithArguments(t *testing.T) {
	s := serve(t, token)

	answer, err := mcp.New().Call(t.Context(), s.URL, token, connectors.Call{
		Tool: "echo", Arguments: json.RawMessage(`{"say":"hello"}`),
	})

	require.NoError(t, err)
	assert.Equal(t, "said hello", answer.Text)
	assert.JSONEq(t, `{"said":"hello"}`, string(answer.Structured))
	assert.False(t, answer.Failed)
}

func TestCall_AToolThatFailsIsAFailedAnswer(t *testing.T) {
	s := serve(t, token)

	answer, err := mcp.New().Call(t.Context(), s.URL, token, connectors.Call{Tool: "fail"})

	require.NoError(t, err)
	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, "the repository is archived")
}

func TestCall_AToolTheServerLacksIsRefused(t *testing.T) {
	s := serve(t, token)

	_, err := mcp.New().Call(t.Context(), s.URL, token, connectors.Call{Tool: "nothing"})

	require.ErrorIs(t, err, connectors.ErrCallRefused)
	assert.Contains(t, err.Error(), "nothing")
}

// A refused token says to sign in again; the right one, to the same
// server, is answered.
func TestTools_ARefusedTokenSaysToSignInAgain(t *testing.T) {
	s := serve(t, token)
	const wrong connectors.Token = "ghp_wrong-token-value"

	_, err := mcp.New().Tools(t.Context(), s.URL, wrong)

	require.ErrorIs(t, err, connectors.ErrSignInAgain)
	assert.Contains(t, err.Error(), "signing in again")
	assert.NotContains(t, err.Error(), string(wrong))
	_, err = mcp.New().Tools(t.Context(), s.URL, token)
	require.NoError(t, err)
}

// A call is cut at the timeout; a quick one through the same client is
// answered.
func TestCall_IsBoundedInTime(t *testing.T) {
	s := serve(t, token)
	client := mcp.New()
	client.Timeout = 300 * time.Millisecond

	started := time.Now()
	_, err := client.Call(t.Context(), s.URL, token, connectors.Call{Tool: "wait"})

	require.ErrorIs(t, err, connectors.ErrTimeout)
	assert.Less(t, time.Since(started), 5*time.Second)
	_, err = client.Call(t.Context(), s.URL, token, connectors.Call{
		Tool: "echo", Arguments: json.RawMessage(`{"say":"quick"}`),
	})
	require.NoError(t, err)
}

// An answer past MaxAnswer is refused; one under it, through the same
// client, is read.
func TestCall_IsBoundedInTheSizeOfItsAnswer(t *testing.T) {
	s := serve(t, token)
	client := mcp.New()
	client.MaxAnswer = 64 << 10

	_, err := client.Call(t.Context(), s.URL, token, connectors.Call{
		Tool: "size", Arguments: json.RawMessage(`{"bytes":262144}`),
	})
	require.ErrorIs(t, err, connectors.ErrTooLarge)

	answer, err := client.Call(t.Context(), s.URL, token, connectors.Call{
		Tool: "size", Arguments: json.RawMessage(`{"bytes":1024}`),
	})
	require.NoError(t, err)
	assert.Len(t, answer.Text, 1024)
}

// A redirect to another origin is not followed, so the token never
// reaches it; one within the server's origin is followed with it.
func TestTools_ARedirectToAnotherOriginGetsNothing(t *testing.T) {
	elsewhere := serve(t, "")
	away := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(away.Close)

	_, err := mcp.New().Tools(t.Context(), away.URL+"/mcp", token)

	require.ErrorIs(t, err, connectors.ErrRedirected)
	assert.Empty(t, elsewhere.seen(), "the other origin received a request")

	s := serve(t, token)
	moved := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusTemporaryRedirect)
			return
		}
		s.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(moved.Close)
	tools, err := mcp.New().Tools(t.Context(), moved.URL+"/old", token)
	require.NoError(t, err)
	assert.NotEmpty(t, tools)
}

// A server that echoes the token in its refusal does not get it into
// the error.
func TestCall_AnErrorHoldsNoToken(t *testing.T) {
	s := serve(t, token)
	echoing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(body, &request) == nil && request.Method == "tools/call" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32602,"message":"no tool for %s"}}`,
				request.ID, r.Header.Get("Authorization"))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		s.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(echoing.Close)

	_, err := mcp.New().Call(t.Context(), echoing.URL, token, connectors.Call{Tool: "echo"})

	require.ErrorIs(t, err, connectors.ErrCallRefused)
	assert.Contains(t, err.Error(), "[token]", "the refusal reached the error")
	assert.NotContains(t, err.Error(), string(token))
}
