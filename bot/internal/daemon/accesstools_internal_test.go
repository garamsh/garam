package daemon

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
)

// hubBot declares the controller-mode entry hub.
const hubBot = `,"permissions":{"tools":[{"name":"hub"}]}`

// socketAccess is a server of a place of kind whose provider binds socket directories and that
// serves tool sockets, with the place's Bot "ada" put through the real service with permissions.
func socketAccess(t *testing.T, kind, permissions string) (s *accessServer, place *onePlace, provider *workspacefake.Provider, svc Service) {
	t.Helper()
	s, place, _ = newTestAccess(t, &bytes.Buffer{})
	place.kind = kind
	provider = workspacefake.New(workspace.Capabilities{Labels: true, Sockets: true})
	s.providers["container"].Provider = provider
	// A Unix socket's path is short: the test's own temporary directory may be too long for one.
	root, err := os.MkdirTemp("", "tools")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	s.tools = newToolSockets(filepath.Join(root, "sockets"), s.log)
	t.Cleanup(s.tools.closeAll)
	dir := t.TempDir()
	svc, err = NewService(Options{
		StateDir: filepath.Join(dir, "state"), DeclarationsDir: filepath.Join(dir, "declarations"),
		BindingsDir:        filepath.Join(dir, "bindings"),
		WorkspaceProviders: map[string]map[string]string{"container": {"claude-code": "registry.example/claude-code@sha256:0000"}},
	})
	require.NoError(t, err)
	place.Service = svc
	_, _, err = svc.PutObject(v1alpha1.KindWorkspaceClass, "standard", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
		`"metadata":{"name":"standard"},"spec":{"provider":"container","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`), Precondition{})
	require.NoError(t, err)
	putAdaWith(t, svc, permissions)
	held, ok, err := svc.AccessBot("ada")
	require.NoError(t, err)
	require.True(t, ok)
	place.uid = held.UID
	return s, place, provider, svc
}

func putAdaWith(t *testing.T, svc Service, permissions string) {
	t.Helper()
	_, _, err := svc.PutObject(v1alpha1.KindBot, "ada", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},`+
		`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]`+permissions+`}}`), Precondition{})
	require.NoError(t, err)
}

// acquired acquires ada's workspace, proven by key, and answers it.
func acquired(t *testing.T, s *accessServer, place *onePlace, key *ecdsa.PrivateKey) access.Workspace {
	t.Helper()
	response := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")
	require.Equal(t, http.StatusOK, response.Code, "acquire: %s", response.Body)
	var ws access.Workspace
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &ws))
	return ws
}

// sessionTokens asks ada's session tokens, proven by key.
func sessionTokens(t *testing.T, s *accessServer, place *onePlace, key *ecdsa.PrivateKey) (int, []byte) {
	t.Helper()
	response := send(t, s, place, key, http.MethodPost, access.WorkspacesPath+"main"+access.TokensSuffix)
	return response.Code, response.Body.Bytes()
}

// rpc sends one JSON-RPC request to the root of the socket at socket with token, as MCP's Streamable
// HTTP transport does, and answers its status and its JSON.
func rpc(t *testing.T, socket, token, method string, params any) (int, json.RawMessage) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://garam/", bytes.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	request.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	require.NoError(t, err, "reach the tool socket")
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	for line := range strings.SplitSeq(string(raw), "\n") {
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			raw = []byte(strings.TrimSpace(data))
			break
		}
	}
	var answer struct {
		Result json.RawMessage `json:"result"`
	}
	if response.StatusCode == http.StatusOK {
		require.NoError(t, json.Unmarshal(raw, &answer), "a JSON-RPC answer: %s", raw)
	}
	return response.StatusCode, answer.Result
}

// A Bot's controller-mode entries are answered in order of name, whatever order it declares them in,
// as the cluster's connector answers its tools, so the harness is given the same MCP servers in the
// same order at a PC and at a cluster (bot ADR 0099 decision 6, interface 7 release 0.13.0).
func TestAccessServer_AnswersControllerModeEntriesInOrderOfName(t *testing.T) {
	s, place, _, _ := socketAccess(t, v1alpha1.PlacePC, `,"permissions":{"tools":[{"name":"search"},{"name":"github"},{"name":"hub"}]}`)
	ws := acquired(t, s, place, newKey(t))
	assert.Equal(t, []access.Tool{
		{Name: "github", Socket: "/run/garam-tools/github"},
		{Name: "hub", Socket: "/run/garam-tools/hub"},
		{Name: "search", Socket: "/run/garam-tools/search"},
	}, ws.Tools)
}

// A Bot's controller-mode entry is answered at its socket in the workspace, the workspace binds the
// socket's directory there, and the socket serves the entry to a harness holding its token: a Bot
// with no network reaches the client's tools (ADR 0063).
func TestAccessServer_ServesAControllerModeEntryAtASocketTheWorkspaceBinds(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, hubBot)
	_, err := svc.PutToolList("ada", "hub", v1alpha1.ToolList{Tools: []v1alpha1.Tool{{Name: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)}}})
	require.NoError(t, err)
	key := newKey(t)

	ws := acquired(t, s, place, key)
	assert.Equal(t, []access.Tool{{Name: "hub", Socket: "/run/garam-tools/hub"}}, ws.Tools)
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1)
	require.Len(t, made[0].Spec.SocketDirs, 1)
	dir := made[0].Spec.SocketDirs[0]
	assert.Equal(t, ToolSocketDir, dir.Path)
	socket := filepath.Join(dir.Host, "hub")
	info, err := os.Stat(socket)
	require.NoError(t, err)
	assert.Equal(t, os.ModeSocket|0o666, info.Mode()&(os.ModeType|os.ModePerm), "any account of the workspace connects")

	status, body := sessionTokens(t, s, place, key)
	require.Equal(t, http.StatusOK, status, "tokens: %s", body)
	var tokens map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(body, &tokens))
	assert.NotContains(t, tokens, "model", "a PC's harness reaches its model by the owner's login")
	var session access.SessionTokens
	require.NoError(t, json.Unmarshal(body, &session))
	require.Contains(t, session.Tools, "hub")

	status, _ = rpc(t, socket, "not-a-token", "initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test", "version": "1"},
	})
	assert.Equal(t, http.StatusUnauthorized, status, "control: the socket admits the token alone")
	status, result := rpc(t, socket, session.Tools["hub"].Token, "tools/list", map[string]any{})
	require.Equal(t, http.StatusOK, status)
	var list struct {
		Tools json.RawMessage `json:"tools"`
	}
	require.NoError(t, json.Unmarshal(result, &list))
	assert.JSONEq(t, `[{"name":"echo","inputSchema":{"type":"object"}}]`, string(list.Tools))
}

// A call no client takes ends with a tool error (CALL-6), which reaches the harness at the socket.
func TestAccessServer_EndsACallAtASocketThatNoClientTakesWithAToolError(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, hubBot)
	_, err := svc.PutToolList("ada", "hub", v1alpha1.ToolList{Tools: []v1alpha1.Tool{{Name: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)}}})
	require.NoError(t, err)
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	require.NoError(t, svc.ReportTask("child-1", "ada", "t-1", hosting.Task{Summary: "Uses a tool", Message: "m-1"}))
	key := newKey(t)
	acquired(t, s, place, key)
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	_, body := sessionTokens(t, s, place, key)
	var session access.SessionTokens
	require.NoError(t, json.Unmarshal(body, &session))

	status, result := rpc(t, filepath.Join(made[0].Spec.SocketDirs[0].Host, "hub"), session.Tools["hub"].Token,
		"tools/call", map[string]any{"name": "echo", "arguments": map[string]any{}})
	require.Equal(t, http.StatusOK, status)
	var answer struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	require.NoError(t, json.Unmarshal(result, &answer), "%s", result)
	assert.True(t, answer.IsError, "a tool error: %s", result)
	require.NotEmpty(t, answer.Content)
	assert.Contains(t, answer.Content[0].Text, v1alpha1.ToolErrNoClient)
}

// Away from a PC the daemon has no model gateway, so the session's tokens wait, controller-mode tools or none.
func TestAccessServer_WaitsForTheTokensOfASessionAwayFromAPC(t *testing.T) {
	s, place, _, _ := socketAccess(t, v1alpha1.PlaceMvmdHost, hubBot)
	key := newKey(t)
	acquired(t, s, place, key)

	status, body := sessionTokens(t, s, place, key)
	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.Contains(t, string(body), string(access.CodeWaitingForGateway))
}

// A Bot that declares a tool with a server still waits: the daemon has no tool proxy.
func TestAccessServer_WaitsForABotThatDeclaresAToolWithAServer(t *testing.T) {
	s, place, _, _ := socketAccess(t, v1alpha1.PlacePC, `,"permissions":{"tools":[{"name":"hub"},`+
		`{"name":"web","server":"https://tools.example.com/mcp","federated":{"tokenURL":"https://id.example.com/token","audience":"tools"}}]}`)

	status, code := acquire(t, s, place, newKey(t))
	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.Equal(t, access.CodeWaitingForGateway, code)
}

// A workspace the provider holds without the socket directory, made before the daemon served tool
// sockets, is replaced at the first acquire after the upgrade with its data kept, so its Bot
// reaches its controller-mode tools at once; a later acquire keeps it.
func TestAccessServer_ReplacesAWorkspaceMadeWithoutTheSocketDirectoryOnce(t *testing.T) {
	s, place, provider, _ := socketAccess(t, v1alpha1.PlacePC, hubBot)
	tools := s.tools
	s.tools = nil
	key := newKey(t)
	acquired(t, s, place, key)
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1)
	require.Empty(t, made[0].Spec.SocketDirs)
	name := made[0].Name
	require.NoError(t, provider.WriteFile(t.Context(), name, "/workspace/notes.txt", []byte("before")))
	var log bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&log, nil))
	s.tools = tools

	ws := acquired(t, s, place, key)
	assert.Equal(t, []access.Tool{{Name: "hub", Socket: ToolSocketDir + "/hub"}}, ws.Tools)
	made, err = provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1, "the workspace is replaced, not added")
	assert.Equal(t, []workspace.SocketDir{{Host: s.tools.dirOf(name), Path: ToolSocketDir}}, made[0].Spec.SocketDirs)
	content, err := provider.ReadFile(t.Context(), name, "/workspace/notes.txt")
	require.NoError(t, err, "the replacement keeps the data volume")
	assert.Equal(t, "before", string(content))
	assert.NotContains(t, log.String(), "made again", "an in-place replacement is no remake")

	require.NoError(t, provider.WriteFile(t.Context(), name, "/workspace/notes.txt", []byte("after")))
	acquired(t, s, place, key)
	content, err = provider.ReadFile(t.Context(), name, "/workspace/notes.txt")
	require.NoError(t, err, "a workspace that binds the directory is kept")
	assert.Equal(t, "after", string(content))
	assert.NotContains(t, log.String(), "made again", "%s", log.String())
	status, body := sessionTokens(t, s, place, key)
	require.Equal(t, http.StatusOK, status, "tokens: %s", body)
	var session access.SessionTokens
	require.NoError(t, json.Unmarshal(body, &session))
	assert.Contains(t, session.Tools, "hub")
}

// refusingProvider is a workspacefake whose Create refuses a Create that would change the workload
// of a workspace it holds with ErrConflict, as naru does: naru's Machine API changes no Machine
// (the refusal naruworkspace's conformance names). Get and Delete answer through, so the daemon
// can re-Get the held workspace to judge its data volume, and delete it.
type refusingProvider struct {
	*workspacefake.Provider
}

func (p *refusingProvider) Create(ctx context.Context, name workspace.Name, spec workspace.Spec) (workspace.Workspace, bool, error) {
	held, err := p.Get(ctx, name)
	if err == nil && !workspace.SameSpec(held.Spec, spec) && workspace.DataDifference(held.Spec, spec) == "" {
		return workspace.Workspace{}, false, workspace.ErrConflict
	}
	return p.Provider.Create(ctx, name, spec)
}

// A provider that refuses the replacement of a held workload has its workspace deleted and made
// again, its data deleted and the remake logged, at the acquire where the Bot's socket directory
// first appears (garamsh/garam#2934).
func TestAccessServer_MakesAgainTheWorkspaceOfAProviderThatRefusesReplacement(t *testing.T) {
	s, place, provider, _ := socketAccess(t, v1alpha1.PlacePC, hubBot)
	s.providers["container"].Provider = &refusingProvider{provider}
	tools := s.tools
	s.tools = nil
	key := newKey(t)
	acquired(t, s, place, key)
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1)
	require.Empty(t, made[0].Spec.SocketDirs)
	name := made[0].Name
	require.NoError(t, provider.WriteFile(t.Context(), name, "/workspace/notes.txt", []byte("before")))
	var log bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&log, nil))
	s.tools = tools

	ws := acquired(t, s, place, key)
	assert.Equal(t, []access.Tool{{Name: "hub", Socket: ToolSocketDir + "/hub"}}, ws.Tools)
	made, err = provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1, "the workspace is made again, not added")
	assert.Equal(t, []workspace.SocketDir{{Host: s.tools.dirOf(name), Path: ToolSocketDir}}, made[0].Spec.SocketDirs)
	_, err = provider.ReadFile(t.Context(), name, "/workspace/notes.txt")
	require.ErrorIs(t, err, workspace.ErrFileNotFound, "the remake deletes the data, the provider's refusal leaving no data volume to keep")
	assert.Contains(t, log.String(), "a workspace made without the tool socket directory is made again, and its data is deleted", "%s", log.String())
	assert.Contains(t, log.String(), "bot=ada")
	assert.Contains(t, log.String(), "workspace="+string(name))
	assert.Contains(t, log.String(), "provider=container")
}

// A workspace made while the daemon served tool sockets is kept, with its data and the directory it
// binds, when the daemon serves none.
func TestAccessServer_KeepsAWorkspaceThatBindsTheSocketDirectoryWhereNoneIsServed(t *testing.T) {
	s, place, provider, _ := socketAccess(t, v1alpha1.PlacePC, hubBot)
	key := newKey(t)
	acquired(t, s, place, key)
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1)
	bound := made[0].Spec.SocketDirs
	require.NotEmpty(t, bound)
	require.NoError(t, provider.WriteFile(t.Context(), made[0].Name, "/workspace/notes.txt", []byte("kept")))
	s.tools = nil

	ws := acquired(t, s, place, key)
	assert.Empty(t, ws.Tools)
	made, err = provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1)
	assert.Equal(t, bound, made[0].Spec.SocketDirs)
	content, err := provider.ReadFile(t.Context(), made[0].Name, "/workspace/notes.txt")
	require.NoError(t, err)
	assert.Equal(t, "kept", string(content))
}

// The sockets of an entry no longer declared close, and those of a Bot that is gone close with their
// directory.
func TestToolSockets_PruneClosesTheSocketsOfAnEntryOrBotGone(t *testing.T) {
	s, place, provider, svc := socketAccess(t, v1alpha1.PlacePC, `,"permissions":{"tools":[{"name":"hub"},{"name":"mail"}]}`)
	acquired(t, s, place, newKey(t))
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	dir := made[0].Spec.SocketDirs[0].Host
	require.FileExists(t, filepath.Join(dir, "hub"))
	require.FileExists(t, filepath.Join(dir, "mail"))

	putAdaWith(t, svc, hubBot)
	s.tools.prune()
	assert.FileExists(t, filepath.Join(dir, "hub"))
	assert.NoFileExists(t, filepath.Join(dir, "mail"), "an entry no longer declared")

	require.NoError(t, svc.DeleteObject(v1alpha1.KindBot, "ada", "", Precondition{}))
	s.tools.prune()
	assert.NoDirExists(t, dir, "a Bot gone")
}
