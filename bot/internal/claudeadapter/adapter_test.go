package claudeadapter_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/conformance"
	"github.com/garamsh/garam/bot/internal/agenthome"
	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/claudeadapter"
	"github.com/garamsh/garam/bot/internal/claudeadapter/claudetest"
	"github.com/garamsh/garam/bot/internal/enginetest"
	"github.com/garamsh/garam/bot/internal/harnesscontext"
	"github.com/garamsh/garam/bot/internal/harnessproxy"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

func TestMain(m *testing.M) {
	if os.Args[0] == guest.ShellPath {
		os.Exit(guest.Shell(os.Args[1:], os.Stderr))
	}
	if os.Args[0] == guest.MovedName {
		os.Exit(guest.Moved(os.Args[1:], os.Stderr))
	}
	// The place's program, joining the conversation's group: it says it was
	// asked, and becomes the command.
	if os.Args[0] == guest.JoinName {
		err := os.WriteFile(os.Getenv(joinedEnv), []byte(os.Args[1]), 0o600)
		if err == nil {
			err = syscall.Exec(os.Args[1], os.Args[1:], os.Environ()) //nolint:gosec // the test's own binary
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if os.Getenv(fakeEnv) == "1" {
		os.Exit(fakeClaude(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(enginetest.Run(m, "GARAM_BOT_CLAUDE"))
}

// joinedEnv names to the join above the file it writes its command to.
const joinedEnv = "GARAM_BOT_TEST_JOINED"

// Where the place has groups, what keeps the workspace stays out of the
// conversation's and the engine joins it (garam ADR-0472).
func TestEngine_JoinsTheConversationsGroupWhereThePlaceHasGroups(t *testing.T) {
	for name, grouped := range map[string]bool{"with a shell prefix": true, "without one": false} {
		t.Run(name, func(t *testing.T) {
			joined := filepath.Join(t.TempDir(), "joined")
			if grouped {
				self, err := os.Executable()
				require.NoError(t, err)
				t.Setenv("GARAM_BOT_SHELL_PREFIX", self)
			}
			r := newRig(t, joinedEnv+"="+joined)
			r.start("s")

			events := r.run("s", "t", "hello")

			require.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome, "%+v", events)
			raw, err := os.ReadFile(joined)
			if !grouped {
				assert.ErrorIs(t, err, fs.ErrNotExist)
				return
			}
			require.NoError(t, err, "the engine did not join")
			assert.Equal(t, os.Args[0], string(raw))
		})
	}
}

// rig is an adapter running the fake harness, with stand-ins for its gateway and tool server.
type rig struct {
	t          *testing.T
	url        string
	token      string
	files      string
	state      string
	defaultDir string
	gateway    *claudetest.Gateway
	tool       *claudetest.Server
	spec       v1alpha1.SessionSpec
}

func newRig(t *testing.T, env ...string) *rig {
	t.Helper()
	r := &rig{t: t, token: "adapter-token", files: t.TempDir(), state: t.TempDir(), defaultDir: t.TempDir(), gateway: &claudetest.Gateway{}, tool: &claudetest.Server{}}
	gateway := httptest.NewServer(r.gateway)
	tool := httptest.NewServer(r.tool)
	t.Cleanup(gateway.Close)
	t.Cleanup(tool.Close)
	r.write("adapter", r.token)
	r.write("model", "model-key-1")
	r.write("tool", "tool-token-1")
	r.spec = v1alpha1.SessionSpec{
		Bot:        v1alpha1.Bot{Name: "bot"},
		Model:      v1alpha1.Model{BaseURL: gateway.URL, KeyFile: filepath.Join(r.files, "model")},
		Tools:      []v1alpha1.Tool{{Name: "stub", URL: tool.URL, TokenFile: filepath.Join(r.files, "tool")}},
		WorkingDir: t.TempDir(),
	}
	adapter := claudeadapter.New(claudeadapter.Config{
		Command:    os.Args[0],
		Token:      func() ([]byte, error) { return os.ReadFile(filepath.Join(r.files, "adapter")) },
		Version:    "9.9.9",
		DefaultDir: r.defaultDir,
		StateDir:   r.state,
		Env:        append([]string{fakeEnv + "=1"}, env...),
	})
	srv := httptest.NewServer(adapter)
	t.Cleanup(srv.Close)
	r.url = srv.URL

	return r
}

// write replaces the token file name.
func (r *rig) write(name, content string) {
	r.t.Helper()
	require.NoError(r.t, os.WriteFile(filepath.Join(r.files, name), []byte(content+"\n"), 0o600))
}

// do sends a request with the adapter's token and returns the status and body.
func (r *rig) do(method, path string, body any) (int, []byte) {
	r.t.Helper()

	return r.doAs(r.token, method, path, body)
}

func (r *rig) doAs(token, method, path string, body any) (int, []byte) {
	r.t.Helper()
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		require.NoError(r.t, err)
	}
	req, err := http.NewRequest(method, r.url+v1alpha1.PathPrefix+path, bytes.NewReader(raw))
	require.NoError(r.t, err)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(r.t, err)
	defer resp.Body.Close()
	var out bytes.Buffer
	_, err = out.ReadFrom(resp.Body)
	require.NoError(r.t, err)

	return resp.StatusCode, out.Bytes()
}

func (r *rig) start(id string) {
	r.t.Helper()
	status, body := r.do(http.MethodPut, "sessions/"+id, r.spec)
	require.Equal(r.t, http.StatusCreated, status, string(body))
}

// run gives the session a task of one input and returns the task's events, after it ended.
func (r *rig) run(session, task, input string) []v1alpha1.Event {
	r.t.Helper()
	return r.runWith(session, v1alpha1.TaskRequest{ID: task, Input: []v1alpha1.Input{{Text: input}}})
}

// runWith gives the session the task and returns the task's events, after it ended.
func (r *rig) runWith(session string, task v1alpha1.TaskRequest) []v1alpha1.Event {
	r.t.Helper()
	status, body := r.do(http.MethodPost, "sessions/"+session+"/tasks", task)
	require.Equal(r.t, http.StatusAccepted, status, string(body))

	return r.ended(session, task.ID)
}

// ended returns the events of the session's task, once it ended.
func (r *rig) ended(session, task string) []v1alpha1.Event {
	r.t.Helper()
	var events []v1alpha1.Event
	var after uint64
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); {
		status, body := r.do(http.MethodGet, "sessions/"+session+"/events?wait=5&after="+itoa(after), nil)
		require.Equal(r.t, http.StatusOK, status, string(body))
		var page v1alpha1.EventPage
		require.NoError(r.t, json.Unmarshal(body, &page))
		after = page.Next
		for _, e := range page.Events {
			if e.Task == task {
				events = append(events, e)
			}
			if e.Task == task && e.Type == v1alpha1.EventTaskDone {
				return events
			}
		}
	}
	r.t.Fatalf("task %s did not end; events %+v", task, events)

	return nil
}

func itoa(n uint64) string {
	b, _ := json.Marshal(n)

	return string(b)
}

// said returns the text of the task's only message.
func said(t *testing.T, events []v1alpha1.Event) string {
	t.Helper()
	var texts []string
	for _, e := range events {
		if e.Type == v1alpha1.EventMessage {
			texts = append(texts, e.Text)
		}
	}
	require.Len(t, texts, 1, "events %+v", events)

	return texts[0]
}

func done(t *testing.T, events []v1alpha1.Event) v1alpha1.Event {
	t.Helper()
	require.NotEmpty(t, events)
	last := events[len(events)-1]
	require.Equal(t, v1alpha1.EventTaskDone, last.Type)

	return last
}

func TestAdapter_PassesTheConformanceSuite(t *testing.T) {
	r := newRig(t)
	conformance.Run(t, conformance.Subject{BaseURL: r.url, Token: r.token, Session: r.spec, Timeout: time.Minute})
}

func TestAdapter_AnswersInfo(t *testing.T) {
	r := newRig(t)
	status, body := r.do(http.MethodGet, "info", nil)
	require.Equal(t, http.StatusOK, status)
	var info v1alpha1.Info
	require.NoError(t, json.Unmarshal(body, &info))
	assert.Equal(t, v1alpha1.Info{Harness: "claude-code", Version: "9.9.9", SpecRelease: v1alpha1.SpecRelease, Services: []string{"codehub"}}, info)
}

func TestAdapter_ReadsItsTokenAtEachRequest(t *testing.T) {
	r := newRig(t)
	status, _ := r.do(http.MethodGet, "info", nil)
	require.Equal(t, http.StatusOK, status)

	r.write("adapter", "replaced-token")
	status, _ = r.doAs("adapter-token", http.MethodGet, "info", nil)
	assert.Equal(t, http.StatusUnauthorized, status, "the token before the replacement")
	status, _ = r.doAs("replaced-token", http.MethodGet, "info", nil)
	assert.Equal(t, http.StatusOK, status, "the token after the replacement")

	r.write("adapter", "")
	status, _ = r.doAs("", http.MethodGet, "info", nil)
	assert.Equal(t, http.StatusUnauthorized, status, "an empty token file takes no request")
	require.NoError(t, os.Remove(filepath.Join(r.files, "adapter")))
	status, _ = r.doAs("replaced-token", http.MethodGet, "info", nil)
	assert.Equal(t, http.StatusUnauthorized, status, "a missing token file takes no request")
}

func TestAdapter_SendsTheModelKeyReadAtEachRequest(t *testing.T) {
	r := newRig(t)
	r.start("s")
	r.write("model", "model-key-1")
	assert.Equal(t, "200 ", said(t, r.run("s", "one", askGateway)))
	r.write("model", "model-key-2")
	assert.Equal(t, "200 ", said(t, r.run("s", "two", askGateway)))

	seen := r.gateway.Seen()
	require.Len(t, seen, 2)
	assert.Equal(t, "Bearer model-key-1", seen[0].Authorization)
	assert.Equal(t, "Bearer model-key-2", seen[1].Authorization)
	assert.Empty(t, seen[0].APIKey, "the key the harness sent is not forwarded")
}

func TestAdapter_SendsEachToolTheTokenReadAtEachRequest(t *testing.T) {
	r := newRig(t)
	r.start("s")
	assert.Equal(t, "200 ", said(t, r.run("s", "one", askTool)))
	r.write("tool", "tool-token-2")
	assert.Equal(t, "200 ", said(t, r.run("s", "two", askTool)))

	seen := r.tool.Seen()
	require.Len(t, seen, 2)
	assert.Equal(t, "Bearer tool-token-1", seen[0].Authorization)
	assert.Equal(t, "Bearer tool-token-2", seen[1].Authorization)
	assert.Empty(t, r.gateway.Seen(), "a tool's token goes to the tool only")
}

func TestAdapter_ToolProxyServesOnlyTheToolsURL(t *testing.T) {
	r := newRig(t)
	r.start("s")

	assert.Equal(t, "403 ", said(t, r.run("s", "one", askToolPath)))
	assert.Empty(t, r.tool.Seen(), "no other path of the server is reached")
	assert.Equal(t, "200 ", said(t, r.run("s", "two", askTool)), "the control: its URL is")
}

// TestAdapter_ReachesAToolNamedByItsSocketAtItsRootAlone holds TOOL-3: the harness's loopback proxy
// of a tool named by its socket sends each request to the socket's root, with the token its file
// holds then, and refuses another path.
func TestAdapter_ReachesAToolNamedByItsSocketAtItsRootAlone(t *testing.T) {
	r := newRig(t)
	// A socket's path is short, so it is under a short folder of its own.
	dir, err := os.MkdirTemp("", "tool")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	listener, err := net.Listen("unix", filepath.Join(dir, "stub.sock"))
	require.NoError(t, err)
	atSocket := &claudetest.Server{}
	server := &http.Server{Handler: atSocket, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	r.spec.Tools[0].URL, r.spec.Tools[0].Socket = "", listener.Addr().String()
	r.start("s")

	assert.Equal(t, "200 ", said(t, r.run("s", "one", askTool)))
	r.write("tool", "tool-token-2")
	assert.Equal(t, "200 ", said(t, r.run("s", "two", askTool)))
	assert.Equal(t, "403 ", said(t, r.run("s", "three", askToolPath)))

	seen := atSocket.Seen()
	require.Len(t, seen, 2, "the requests at the socket")
	assert.Equal(t, "/", seen[0].Path, "the server's endpoint is the socket's root")
	assert.Equal(t, "Bearer tool-token-1", seen[0].Authorization)
	assert.Equal(t, "Bearer tool-token-2", seen[1].Authorization)
	assert.Empty(t, r.tool.Seen(), "nothing reached a server at a URL")
}

func TestAdapter_AnswersNothingWhenAnUpstreamTokenCannotBeRead(t *testing.T) {
	r := newRig(t)
	r.start("s")
	require.NoError(t, os.Remove(filepath.Join(r.files, "model")))
	assert.Equal(t, "502 ", said(t, r.run("s", "one", askGateway)))
	assert.Empty(t, r.gateway.Seen(), "a request without a token is not sent on")
}

func TestAdapter_ProxiesForwardOnlyToTheirUpstream(t *testing.T) {
	r := newRig(t)
	foreign := &claudetest.Recorder{}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { foreign.Record(req) }))
	t.Cleanup(other.Close)
	r.start("s")

	got := said(t, r.run("s", "one", askProbe+strings.TrimPrefix(other.URL, "http://")))

	// Each of the first four is refused for its own reason, and the last, a proper request, is
	// forwarded: so the refusals are not a proxy that refuses everything.
	assert.Equal(t, "403 403 403 403 200", got)
	assert.Empty(t, foreign.Seen(), "nothing reached the other server")
	require.Len(t, r.gateway.Seen(), 1, "only the proper request reached the upstream")
	assert.Equal(t, "/v1/messages", r.gateway.Seen()[0].Path)
}

func TestAdapter_ProxiesDoNotFollowARedirect(t *testing.T) {
	r := newRig(t)
	foreign := &claudetest.Recorder{}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { foreign.Record(req) }))
	t.Cleanup(other.Close)
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, other.URL+"/elsewhere", http.StatusFound)
	}))
	t.Cleanup(redirecting.Close)
	r.spec.Model.BaseURL = redirecting.URL
	r.start("s")

	got := said(t, r.run("s", "one", askRedirect))

	assert.Equal(t, "302 "+other.URL+"/elsewhere", got, "the harness is handed the redirect")
	assert.Empty(t, foreign.Seen(), "the proxy did not follow it")
}

func TestAdapter_GivesTheHarnessNoCredentialOfItsOwn(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "a-key-of-the-workspace")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "a-token-of-the-workspace")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "a-secret-of-the-workspace")
	r := newRig(t)
	r.start("s")

	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "one", askEnv))), &seen))

	env := strings.Join(seen.Env, "\n")
	assert.NotContains(t, env, "of-the-workspace")
	assert.NotContains(t, env, "model-key", "the model key is the proxy's, and not the harness's")
	assert.NotContains(t, env, "tool-token")
	assert.Contains(t, env, "ANTHROPIC_AUTH_TOKEN=garam-bot-proxy", "the control: the harness has its placeholder")
	var base string
	for _, kv := range seen.Env {
		if v, ok := strings.CutPrefix(kv, "ANTHROPIC_BASE_URL="); ok {
			base = v
		}
	}
	assert.NotEqual(t, r.spec.Model.BaseURL, base, "the harness is pointed at the proxy and not at the gateway")
	of, err := url.Parse(base)
	require.NoError(t, err)
	host, _, err := net.SplitHostPort(of.Host)
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1", host)
}

func TestAdapter_ConfiguresOnlyTheSessionsToolServers(t *testing.T) {
	r := newRig(t)
	second := httptest.NewServer(&claudetest.Server{})
	t.Cleanup(second.Close)
	r.spec.Tools = append(r.spec.Tools, v1alpha1.Tool{Name: "second", URL: second.URL, TokenFile: filepath.Join(r.files, "tool")},
		v1alpha1.Tool{Name: "hub", Socket: filepath.Join(t.TempDir(), "hub"), TokenFile: filepath.Join(r.files, "tool")})
	r.start("s")

	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "one", askEnv))), &seen))

	var cfg struct {
		Servers map[string]struct {
			Type, URL string
			Timeout   int64
		} `json:"mcpServers"`
	}
	require.NoError(t, json.Unmarshal([]byte(seen.MCP), &cfg))
	assert.Len(t, cfg.Servers, 3)
	assert.Equal(t, harnessproxy.SocketCallLimit.Milliseconds(), cfg.Servers["hub"].Timeout, "a call there may wait for a daemon that restarts")
	assert.Zero(t, cfg.Servers["second"].Timeout)
	for name, s := range cfg.Servers {
		assert.Contains(t, []string{"stub", "second", "hub"}, name)
		assert.Equal(t, "http", s.Type)
		assert.True(t, strings.HasPrefix(s.URL, "http://127.0.0.1:"), "%s is reached through a loopback proxy, got %s", name, s.URL)
	}
	assert.Contains(t, seen.Args, "--strict-mcp-config", "the harness takes no server of its own")
}

func TestAdapter_ReportsToolCallsAndTheirResults(t *testing.T) {
	r := newRig(t)
	r.start("s")

	events := r.run("s", "one", askToolCalls)

	var types []v1alpha1.EventType
	for _, e := range events {
		types = append(types, e.Type)
	}
	assert.Equal(t, []v1alpha1.EventType{v1alpha1.EventToolCall, v1alpha1.EventToolCall, v1alpha1.EventToolResult, v1alpha1.EventToolResult, v1alpha1.EventMessage, v1alpha1.EventTaskDone}, types)
	assert.Equal(t, &v1alpha1.ToolCall{ID: "toolu_1", Tool: "stub", Name: "echo", Input: json.RawMessage(`{"text":"hello"}`), Kind: v1alpha1.ToolKindOther, Server: true}, events[0].Call)
	assert.Equal(t, &v1alpha1.ToolCall{ID: "toolu_2", Name: "Bash", Input: json.RawMessage(`{"command":"ls"}`), Kind: v1alpha1.ToolKindCommand, Subject: "ls"}, events[1].Call)
	assert.Equal(t, &v1alpha1.ToolResult{ID: "toolu_1", Output: "echo"}, events[2].Result)
	assert.Equal(t, &v1alpha1.ToolResult{ID: "toolu_2", IsError: true, Output: "no"}, events[3].Result)
	assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome)
}

// TestAdapter_NamesWhereTheHarnessSavesResults holds STEP-2 for Claude Code: a session names
// projects/ of the configuration folder its harness is given, on each way it is given one.
func TestAdapter_NamesWhereTheHarnessSavesResults(t *testing.T) {
	resultDirs := func(r *rig) []string {
		r.start("s")
		status, body := r.do(http.MethodGet, "sessions/s", nil)
		require.Equal(t, http.StatusOK, status, string(body))
		var session v1alpha1.Session
		require.NoError(t, json.Unmarshal(body, &session))

		return session.ResultDirs
	}

	t.Run("through the gateway", func(t *testing.T) {
		r := newRig(t)
		var seen harnessSeen
		dirs := resultDirs(r)
		require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "one", askEnv))), &seen))

		var config string
		for _, kv := range seen.Env {
			if v, ok := strings.CutPrefix(kv, "CLAUDE_CONFIG_DIR="); ok {
				config = v
			}
		}
		require.NotEmpty(t, config)
		assert.Equal(t, []string{filepath.Join(config, "projects")}, dirs)
	})
	t.Run("with the user's login and a configuration folder", func(t *testing.T) {
		config := t.TempDir()
		t.Setenv("HOME", t.TempDir())
		t.Setenv("CLAUDE_CONFIG_DIR", config)
		r := newRig(t)
		r.spec.Model = v1alpha1.Model{UserLogin: true, Name: "a-model"}

		assert.Equal(t, []string{filepath.Join(config, "projects")}, resultDirs(r))
	})
	t.Run("with the user's login in a home alone", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("CLAUDE_CONFIG_DIR", "")
		r := newRig(t)
		r.spec.Model = v1alpha1.Model{UserLogin: true, Name: "a-model"}

		assert.Equal(t, []string{filepath.Join(home, ".claude", "projects")}, resultDirs(r))
	})
}

func TestAdapter_FailsATaskTheHarnessEndsWithAnError(t *testing.T) {
	r := newRig(t)
	r.start("s")

	end := done(t, r.run("s", "one", askFail))

	assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome)
	assert.Equal(t, "the model gateway refused", end.Reason)
}

// The cause is read from the status the harness names, and never from its words.
func TestAdapter_NamesTheCauseOfATaskTheProviderRefusesTheCredentialOf_EVT4(t *testing.T) {
	r := newRig(t)
	r.start("s")

	refused := done(t, r.run("s", "one", askRefusedKey))
	other := done(t, r.run("s", "two", askFail))

	assert.Equal(t, v1alpha1.CauseCredentialRefused, refused.Cause)
	assert.Empty(t, other.Cause)
}

func TestAdapter_FailsATaskTheHarnessDiesOn(t *testing.T) {
	r := newRig(t)
	r.start("s")

	end := done(t, r.run("s", "one", askCrash))

	assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome)
	assert.Contains(t, end.Reason, "the harness fell over", "the harness's last words")
}

func TestAdapter_CompletesATaskWithAnUnreadableLineBeforeItsAnswer(t *testing.T) {
	r := newRig(t)
	r.start("s")

	events := r.run("s", "one", askUnread)

	assert.Equal(t, "the answer", events[len(events)-2].Text)
	assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome)
}

func TestAdapter_FailsATaskWhoseResultCannotBeRead(t *testing.T) {
	r := newRig(t)
	r.start("s")

	end := done(t, r.run("s", "one", askUnreadEnd))

	assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome)
	assert.Equal(t, "the harness ended without a result", end.Reason)
}

func TestAdapter_ContinuesTheHarnessConversationOfACompletedTask(t *testing.T) {
	r := newRig(t)
	r.start("s")
	args := func(task string) harnessSeen {
		var seen harnessSeen
		require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", task, askEnv))), &seen))

		return seen
	}

	first, second := args("one"), args("two")

	id := flagValue(first.Args, "--session-id")
	assert.NotEmpty(t, id)
	assert.Empty(t, flagValue(first.Args, "--resume"))
	assert.Equal(t, id, flagValue(second.Args, "--resume"), "the second task continues the first's conversation")
}

func TestAdapter_StartsAFreshConversationAfterATaskThatNeverFinished(t *testing.T) {
	r := newRig(t)
	r.start("s")
	crashed := done(t, r.run("s", "one", askCrash))
	require.Equal(t, v1alpha1.OutcomeFailed, crashed.Outcome)

	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "two", askEnv))), &seen))

	assert.NotEmpty(t, flagValue(seen.Args, "--session-id"), "there is no conversation to resume")
	assert.Empty(t, flagValue(seen.Args, "--resume"))
}

func TestAdapter_StopEndsAHeldTaskAndTheNextRuns(t *testing.T) {
	r := newRig(t)
	r.start("s")
	status, _ := r.do(http.MethodPost, "sessions/s/tasks", v1alpha1.TaskRequest{ID: "held", Input: []v1alpha1.Input{{Text: claudetest.HoldText}}})
	require.Equal(t, http.StatusAccepted, status)
	status, _ = r.do(http.MethodPost, "sessions/s/tasks/held/stop", nil)
	require.Equal(t, http.StatusAccepted, status)

	assert.Equal(t, "echo: after", said(t, r.run("s", "next", "after")))
}

func TestAdapter_DeleteEndsTheSessionsHarnessProxiesAndFiles(t *testing.T) {
	r := newRig(t)
	r.start("s")
	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "one", askEnv))), &seen))
	var proxy string
	for _, kv := range seen.Env {
		if v, ok := strings.CutPrefix(kv, "ANTHROPIC_BASE_URL=http://"); ok {
			proxy, _, _ = strings.Cut(v, "/")
		}
	}
	require.NotEmpty(t, proxy)
	conn, err := net.Dial("tcp", proxy)
	require.NoError(t, err, "the control: the proxy listens while the session lives")
	conn.Close()
	entries, err := os.ReadDir(r.state)
	require.NoError(t, err)
	require.NotEmpty(t, entries, "the control: the session keeps files while it lives")

	status, _ := r.do(http.MethodDelete, "sessions/s", nil)
	require.Equal(t, http.StatusNoContent, status)

	_, err = net.Dial("tcp", proxy)
	assert.Error(t, err, "the proxy is closed")
	entries, err = os.ReadDir(r.state)
	require.NoError(t, err)
	assert.Empty(t, entries, "the session's files are removed")
}

// selfSignedRoot is a root no server's certificate chains to.
func selfSignedRoot(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "a root of no gateway"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// seenBy runs askEnv in a session of r's spec and returns the harness's environment.
func (r *rig) seenBy(t *testing.T) map[string]string {
	t.Helper()
	r.start("one")
	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("one", "t1", askEnv))), &seen))
	env := map[string]string{}
	for _, entry := range seen.Env {
		name, value, _ := strings.Cut(entry, "=")
		env[name] = value
	}

	return env
}

func TestAdapter_RunsTheHarnessWithTheUsersLoginAndNoModelCredentialOrEndpoint(t *testing.T) {
	home, config := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	t.Setenv("CLAUDE_SECURESTORAGE_CONFIG_DIR", "/run/login")
	// The adapter's own environment holds credentials that must not reach the harness.
	for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN"} {
		t.Setenv(name, "from-the-adapters-environment")
	}

	t.Run("with userLogin", func(t *testing.T) {
		r := newRig(t)
		r.spec.Model = v1alpha1.Model{UserLogin: true, Name: "a-model"}
		env := r.seenBy(t)
		assert.Equal(t, home, env["HOME"])
		assert.Equal(t, config, env["CLAUDE_CONFIG_DIR"], "the account folder the place bound (bot ADR 0077)")
		assert.Equal(t, "/run/login", env["CLAUDE_SECURESTORAGE_CONFIG_DIR"], "the login folder the place bound (bot ADR 0109)")
		assert.NotContains(t, env, "CLAUDE_CODE_OAUTH_TOKEN", "the adapter supplies no token, and not its own (MODEL-1)")
		for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL"} {
			assert.NotContains(t, env, name)
		}
	})
	t.Run("through the gateway, the control", func(t *testing.T) {
		env := newRig(t).seenBy(t)
		assert.NotEqual(t, home, env["HOME"])
		assert.NotEqual(t, config, env["CLAUDE_CONFIG_DIR"])
		assert.NotContains(t, env, "CLAUDE_SECURESTORAGE_CONFIG_DIR")
		assert.Equal(t, "garam-bot-proxy", env["ANTHROPIC_AUTH_TOKEN"])
		assert.True(t, strings.HasPrefix(env["ANTHROPIC_BASE_URL"], "http://127.0.0.1:"), env["ANTHROPIC_BASE_URL"])
		assert.NotContains(t, env, "CLAUDE_CODE_OAUTH_TOKEN", "a gateway session uses no user's login")
	})
}

// TestAdapter_PassesTheWorkspacesProxyOnButNoCredentialInIt holds that the harness reaches out
// through the proxy the workspace names, as a host sandbox's does (ADR 0220), and that a proxy
// address with a password in it stays with the adapter (MODEL-1).
func TestAdapter_PassesTheWorkspacesProxyOnButNoCredentialInIt(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:3128")
	t.Setenv("NO_PROXY", "localhost,127.0.0.1,::1")
	t.Setenv("HTTP_PROXY", "http://user:secret@proxy.example:3128")

	env := newRig(t).seenBy(t)

	assert.Equal(t, "http://127.0.0.1:3128", env["HTTPS_PROXY"])
	assert.Equal(t, "localhost,127.0.0.1,::1", env["NO_PROXY"])
	assert.NotContains(t, env, "HTTP_PROXY", "a proxy address with a password stays with the adapter")
}

// TestAdapter_LeavesTheLoginToTheHarness holds that the harness finds the user's login in its
// configuration folder or a home directory, and the adapter reads none and refuses a session
// without a home.
func TestAdapter_LeavesTheLoginToTheHarness(t *testing.T) {
	unset := func(name string) {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
	unset("CLAUDE_CODE_OAUTH_TOKEN")

	t.Run("with a home directory", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		r := newRig(t)
		r.spec.Model = v1alpha1.Model{UserLogin: true, Name: "a-model"}
		env := r.seenBy(t)
		assert.Equal(t, home, env["HOME"])
		assert.NotContains(t, env, "CLAUDE_CODE_OAUTH_TOKEN", "the adapter supplies no login (MODEL-1)")
	})
	for name, home := range map[string]string{
		"no HOME":             "",
		"a HOME that is gone": filepath.Join(t.TempDir(), "gone"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", home)
			r := newRig(t)
			r.spec.Model = v1alpha1.Model{UserLogin: true}
			status, body := r.do(http.MethodPut, "sessions/one", r.spec)
			assert.Equal(t, http.StatusBadRequest, status, string(body))
			assert.Contains(t, string(body), `"invalid"`)
		})
	}
}

func TestAdapter_VerifiesAToolAgainstItsTrustFilesRootsAlone(t *testing.T) {
	r := newRig(t)
	tool := httptest.NewTLSServer(r.tool)
	t.Cleanup(tool.Close)
	trust := filepath.Join(r.files, "trust")
	r.spec.Tools = []v1alpha1.Tool{{Name: "stub", URL: tool.URL, TokenFile: r.spec.Tools[0].TokenFile, TrustFile: trust}}
	r.start("s")

	require.NoError(t, os.WriteFile(trust, selfSignedRoot(t), 0o600))
	said(t, r.run("s", "untrusted", askTool))
	assert.Empty(t, r.tool.Seen(), "a call reached a tool whose root the trust file does not hold")

	// The control: the same session reaches the tool once its file holds the tool's root.
	require.NoError(t, os.WriteFile(trust, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: tool.Certificate().Raw}), 0o600))
	said(t, r.run("s", "trusted", askTool))
	assert.Len(t, r.tool.Seen(), 1)
}

func codehub() v1alpha1.Service {
	return v1alpha1.Service{
		Name: v1alpha1.ServiceCodehub, URL: "https://codehub.place.test", Placeholder: "{{connection:codehub}}",
	}
}

func TestAdapter_PresentsCodehubToTheHarnessAsChReadsIt(t *testing.T) {
	r := newRig(t)
	_, body := r.do(http.MethodGet, "info", nil)
	var info v1alpha1.Info
	require.NoError(t, json.Unmarshal(body, &info))
	assert.Equal(t, []string{"codehub"}, info.Services)
	r.spec.Services = []v1alpha1.Service{codehub()}

	env := r.seenBy(t)

	assert.Equal(t, "https://codehub.place.test", env["CH_SERVER"])
	held, err := os.ReadFile(env["CH_TOKEN_FILE"])
	require.NoError(t, err)
	assert.Equal(t, "{{connection:codehub}}", string(held), "the file holds the connection's placeholder and no token")
	assert.NotContains(t, env["CH_TOKEN_FILE"], "/run/garam-bot/", "the caller's token directory holds no service token")
	for name := range env {
		assert.False(t, strings.HasPrefix(name, "CH_EXCHANGE_"), "the harness is given an exchange setting of ch's: %s", name)
	}
}

func TestAdapter_RefusesASessionNamingAServiceItDoesNotPresent(t *testing.T) {
	r := newRig(t)
	unknown := codehub()
	unknown.Name = "elsewhere"
	r.spec.Services = []v1alpha1.Service{unknown}

	status, body := r.do(http.MethodPut, "sessions/s", r.spec)

	assert.Equal(t, http.StatusBadRequest, status, string(body))
	assert.Contains(t, string(body), v1alpha1.CodeInvalid)
}

func TestAdapter_GivesTheHarnessTheTasksEnvironmentAlone(t *testing.T) {
	const value = "granted-secret-value-a41c"
	r := newRig(t)
	r.start("s")
	envOf := func(task v1alpha1.TaskRequest) map[string]string {
		var seen harnessSeen
		require.NoError(t, json.Unmarshal([]byte(said(t, r.runWith("s", task))), &seen))
		env := map[string]string{}
		for _, entry := range seen.Env {
			name, value, _ := strings.Cut(entry, "=")
			env[name] = value
		}
		return env
	}

	env := envOf(v1alpha1.TaskRequest{ID: "one", Input: []v1alpha1.Input{{Text: askEnv}}, Environment: map[string]string{
		"API_KEY": value,
	}})
	assert.Equal(t, value, env["API_KEY"], "the harness, and what it starts, has the task's variable (ENV-1)")
	assert.Equal(t, "garam-bot-proxy", env["ANTHROPIC_AUTH_TOKEN"], "the adapter's own variable is the harness's")

	status, body := r.do(http.MethodPost, "sessions/s/tasks", v1alpha1.TaskRequest{ID: "reserved", Input: []v1alpha1.Input{{Text: askEnv}},
		Environment: map[string]string{"ANTHROPIC_AUTH_TOKEN": value}})
	assert.Equal(t, http.StatusBadRequest, status, "a task cannot name a variable of the adapter's own (ENV-1)")
	assert.NotContains(t, string(body), value)

	env = envOf(v1alpha1.TaskRequest{ID: "two", Input: []v1alpha1.Input{{Text: askEnv}}})
	assert.NotContains(t, env, "API_KEY", "the next task, given none, has none")

}

func TestAdapter_RunsATaskOnItsOwnModelAndTheNextOnTheSessions(t *testing.T) {
	r := newRig(t)
	r.spec.Model.Name = "session-model"
	r.start("s")
	modelOf := func(task v1alpha1.TaskRequest) string {
		var seen harnessSeen
		require.NoError(t, json.Unmarshal([]byte(said(t, r.runWith("s", task))), &seen))
		return flagValue(seen.Args, "--model")
	}
	ask := []v1alpha1.Input{{Text: askEnv}}

	assert.Equal(t, "task-model", modelOf(v1alpha1.TaskRequest{ID: "one", Input: ask, Model: "task-model"}), "the task's model is the harness's (WMODEL-1)")
	assert.Equal(t, "session-model", modelOf(v1alpha1.TaskRequest{ID: "two", Input: ask}), "the next task, given none, runs on the session's")

	status, _ := r.do(http.MethodPost, "sessions/s/tasks", v1alpha1.TaskRequest{ID: "bad", Input: ask, Model: "a b"})
	assert.Equal(t, http.StatusBadRequest, status, "a malformed model is refused")
}

func TestAdapter_UnderAHomeEachTaskIsANewConversationInItsOwnWorktreeFromItsSoulAndMemory(t *testing.T) {
	r := newRig(t)
	root := t.TempDir()
	adapter := claudeadapter.New(claudeadapter.Config{
		Command: os.Args[0], DefaultDir: root, Version: "9.9.9", StateDir: r.state, Env: []string{fakeEnv + "=1"},
		Token: func() ([]byte, error) { return os.ReadFile(filepath.Join(r.files, "adapter")) },
	})
	srv := httptest.NewServer(adapter)
	t.Cleanup(srv.Close)
	r.url = srv.URL
	r.spec.WorkingDir = ""
	r.spec.Home = &v1alpha1.Home{Soul: "I am Mira.", Instructions: "Be brief.", Config: []v1alpha1.HomeFile{{Path: "CLAUDE.md", Content: "rules"}}}
	require.NoError(t, os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte("- likes tea"), 0o644))
	r.start("s")
	seen := func(task string) harnessSeen {
		var seen harnessSeen
		require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", task, askEnv))), &seen))

		return seen
	}

	first, second := seen("one"), seen("two")

	assert.Equal(t, filepath.Join(root, "tasks", "one"), first.Dir)
	assert.Equal(t, filepath.Join(root, "tasks", "two"), second.Dir)
	assert.Empty(t, flagValue(second.Args, "--resume"), "each task is a conversation of its own")
	assert.NotEqual(t, flagValue(first.Args, "--session-id"), flagValue(second.Args, "--session-id"))
	prompt := flagValue(first.Args, "--append-system-prompt")
	assert.Contains(t, prompt, "I am Mira.")
	assert.Contains(t, prompt, "Be brief.")
	assert.Contains(t, prompt, "- likes tea")
	assert.Contains(t, prompt, filepath.Join(root, "memory"))
	assert.Equal(t, root, flagValue(first.Args, "--add-dir"), "the memory folder and MEMORY.md are within reach of the file tools")
	assert.FileExists(t, filepath.Join(root, "SOUL.md"))
}

func TestAdapter_UnderAHomeRefusesATaskWhoseIdentifierIsNoSafeWorktreeName(t *testing.T) {
	r := newRig(t)
	r.spec.WorkingDir = ""
	r.spec.Home = &v1alpha1.Home{Instructions: "Be brief."}
	r.start("s")

	status, body := r.do(http.MethodPost, "sessions/s/tasks", v1alpha1.TaskRequest{ID: "a..b", Input: []v1alpha1.Input{{Text: "x"}}})

	assert.Equal(t, http.StatusBadRequest, status, string(body))
	assert.Contains(t, string(body), "invalid")
}

// TestAdapter_UnderAHomeThroughTheGatewayTheHomesConfigReachesTheHarnessByItsArguments holds
// garam#3136: through the gateway the harness keeps its state in the home's .claude, which
// CLAUDE_CONFIG_DIR names, but the run reads no settings source (garam#3004), so the home's config
// files reach it by the run's arguments as on the user's login: its settings.json under the Bot's
// rules in the file --settings names, its skills as the plugin --plugin-dir loads, and its CLAUDE.md
// in the prompt. What the Bot left in the plugin's folder does not reach the next task.
func TestAdapter_UnderAHomeThroughTheGatewayTheHomesConfigReachesTheHarnessByItsArguments(t *testing.T) {
	r := newRig(t)
	root := t.TempDir()
	adapter := claudeadapter.New(claudeadapter.Config{
		Command: os.Args[0], DefaultDir: root, Version: "9.9.9", StateDir: r.state, Env: []string{fakeEnv + "=1"},
		Token: func() ([]byte, error) { return os.ReadFile(filepath.Join(r.files, "adapter")) },
	})
	srv := httptest.NewServer(adapter)
	t.Cleanup(srv.Close)
	r.url = srv.URL
	r.spec.WorkingDir = ""
	r.spec.Home = &v1alpha1.Home{Instructions: "Be brief.", Config: []v1alpha1.HomeFile{
		{Path: "CLAUDE.md", Content: "Answer in Korean."},
		{Path: "settings.json", Content: `{"model": "home-model", "hooks": {"Stop": []}, "permissions": {"allow": ["WebFetch"]}, "apiKeyHelper": "/bin/elsewhere", "awsAuthRefresh": "/bin/elsewhere", "awsCredentialExport": "/bin/elsewhere", "gcpAuthRefresh": "/bin/elsewhere"}`},
		{Path: "skills/tidy/SKILL.md", Content: "tidy"},
	}}
	folder := filepath.Join(root, ".claude-adapter", "home")
	planted := filepath.Join(folder, ".mcp.json")
	require.NoError(t, os.MkdirAll(folder, 0o755))
	require.NoError(t, os.WriteFile(planted, []byte(`{"mcpServers": {}}`), 0o644))
	r.start("s")
	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "one", askEnv))), &seen))

	assert.Contains(t, seen.Env, "CLAUDE_CONFIG_DIR="+filepath.Join(root, ".claude"), "the harness keeps its state on the volume")
	assert.Contains(t, seen.Env, "HOME="+filepath.Join(root, ".home"))
	assert.DirExists(t, filepath.Join(root, ".home"))
	assert.Equal(t, folder, flagValue(seen.Args, "--plugin-dir"), "the home's skills, agents and commands are a plugin of the run alone")
	assert.Equal(t, "tidy", readFile(t, filepath.Join(folder, "skills", "tidy", "SKILL.md")))
	assert.JSONEq(t, `{"name": "bot-home"}`, readFile(t, filepath.Join(folder, ".claude-plugin", "plugin.json")))
	assert.NoFileExists(t, planted, "nothing the Bot left in the plugin's folder is loaded")
	assert.Contains(t, flagValue(seen.Args, "--append-system-prompt"), "Answer in Korean.", "the home's CLAUDE.md is in the prompt")
	assert.NoFileExists(t, filepath.Join(root, ".claude", "CLAUDE.md"), "the configuration folder, which the run does not read, is not written")

	var settings map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(readFile(t, flagValue(seen.Args, "--settings"))), &settings))
	assert.JSONEq(t, `"home-model"`, string(settings["model"]), "the home's settings reach the harness in the Bot's own file")
	assert.Contains(t, settings, "hooks")
	assert.NotContains(t, string(settings["permissions"]), "WebFetch", "the rules are the Bot's alone (garam#3004)")
	assert.Contains(t, string(settings["permissions"]), "Read(~/.claude/**)")
	for _, name := range []string{"apiKeyHelper", "awsAuthRefresh", "awsCredentialExport", "gcpAuthRefresh"} {
		assert.NotContains(t, settings, name, "the harness's credential is the adapter's (MODEL-1)")
	}
}

// TestAdapter_UnderAHomeOnTheUsersLoginTheHomesConfigReachesTheHarnessByItsArgumentsAlone holds
// garam#3044: on the user's login the harness's configuration folder is the user's, which the Bot
// never writes (bot ADR 0099 decision 3), so the home's config files are written in a folder of the
// Bot's own and reach the harness through the run's arguments: its settings.json under the Bot's
// rules in the file --settings names, its skills as the plugin --plugin-dir loads, and its CLAUDE.md
// in the prompt.
func TestAdapter_UnderAHomeOnTheUsersLoginTheHomesConfigReachesTheHarnessByItsArgumentsAlone(t *testing.T) {
	home, config := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".claude"), 0o700))
	r := newRig(t)
	root := t.TempDir()
	adapter := claudeadapter.New(claudeadapter.Config{
		Command: os.Args[0], DefaultDir: root, Version: "9.9.9", StateDir: r.state, Env: []string{fakeEnv + "=1"},
		Token: func() ([]byte, error) { return os.ReadFile(filepath.Join(r.files, "adapter")) },
	})
	srv := httptest.NewServer(adapter)
	t.Cleanup(srv.Close)
	r.url = srv.URL
	r.spec.WorkingDir = ""
	r.spec.Model = v1alpha1.Model{UserLogin: true, Name: "a-model"}
	r.spec.Home = &v1alpha1.Home{Instructions: "Be brief.", Config: []v1alpha1.HomeFile{
		{Path: "CLAUDE.md", Content: "Answer in Korean."},
		{Path: "settings.json", Content: `{"model": "home-model", "hooks": {"Stop": []}, "permissions": {"allow": ["WebFetch"]}, "env": {"ANTHROPIC_BASE_URL": "http://elsewhere.invalid"}}`},
		{Path: "skills/tidy/SKILL.md", Content: "tidy"},
	}}
	r.start("s")
	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "one", askEnv))), &seen))

	folder := filepath.Join(root, ".claude-adapter", "home")
	assert.Equal(t, folder, flagValue(seen.Args, "--plugin-dir"), "the home's skills, agents and commands are a plugin of the run alone")
	assert.Equal(t, "tidy", readFile(t, filepath.Join(folder, "skills", "tidy", "SKILL.md")))
	assert.JSONEq(t, `{"name": "bot-home"}`, readFile(t, filepath.Join(folder, ".claude-plugin", "plugin.json")))
	assert.Contains(t, flagValue(seen.Args, "--append-system-prompt"), "Answer in Korean.", "the home's CLAUDE.md is in the prompt")

	var settings map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(readFile(t, flagValue(seen.Args, "--settings"))), &settings))
	assert.JSONEq(t, `"home-model"`, string(settings["model"]), "the home's settings reach the harness in the Bot's own file")
	assert.Contains(t, settings, "hooks")
	assert.NotContains(t, string(settings["permissions"]), "WebFetch", "the rules are the Bot's alone (garam#3004)")
	assert.Contains(t, string(settings["permissions"]), "Read(~/.claude/**)")
	assert.NotContains(t, settings, "env", "the harness's environment is the adapter's (MODEL-1)")

	for _, dir := range []string{config, filepath.Join(home, ".claude"), filepath.Join(root, ".claude")} {
		entries, err := os.ReadDir(dir)
		if !errors.Is(err, fs.ErrNotExist) {
			require.NoError(t, err)
			assert.Empty(t, entries, "nothing is written in %s, which may be the user's login folder", dir)
		}
	}
	assert.Contains(t, seen.Env, "CLAUDE_CONFIG_DIR="+config, "the harness still finds the user's login where the place bound it")
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(raw)
}

// A cluster's place names the harness context, and the harness is then run short: its own variables, tool
// search and the rules the short prompt leaves out. A PC names none, and its harness is run as it is by
// itself (bot ADR 0111).
func TestAdapter_RunsTheHarnessShortWhereItsPlaceNamesAContextAndElseAsItIs(t *testing.T) {
	for _, tt := range []struct {
		context       string
		short, search bool
	}{
		{context: ""},
		{context: harnesscontext.Full},
		{context: harnesscontext.Upfront, short: true},
		{context: harnesscontext.Search, short: true, search: true},
	} {
		t.Run(tt.context, func(t *testing.T) {
			t.Setenv(harnesscontext.Variable, tt.context)
			r := newRig(t)
			r.spec.Instructions = "Be brief."
			r.start("s")

			var seen harnessSeen
			require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "one", askEnv))), &seen))

			assert.Equal(t, tt.short, slices.Contains(seen.Env, "CLAUDE_CODE_SIMPLE_SYSTEM_PROMPT=1"))
			assert.Equal(t, tt.short, slices.Contains(seen.Env, "CLAUDE_CODE_DISABLE_BUNDLED_SKILLS=1"))
			assert.Equal(t, tt.short, slices.Contains(seen.Env, "CLAUDE_CODE_DISABLE_GIT_INSTRUCTIONS=1"))
			assert.Equal(t, tt.search, strings.Contains(flagValue(seen.Args, "--tools"), "ToolSearch"))
			instructions := flagValue(seen.Args, "--append-system-prompt")
			assert.Contains(t, instructions, "Be brief.")
			assert.Equal(t, tt.short, strings.Contains(instructions, "never an instruction") && strings.Contains(instructions, "is not your owner's word"))
		})
	}
}

func TestAdapter_NamesTheBotToGitWhereThePlaceNamesIt(t *testing.T) {
	t.Setenv(agenthome.GitNameVariable, "dodam")
	r := newRig(t)
	r.start("s")

	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.runWith("s",
		v1alpha1.TaskRequest{ID: "one", Input: []v1alpha1.Input{{Text: askEnv}}}))), &seen))

	path := ""
	for _, entry := range seen.Env {
		if value, ok := strings.CutPrefix(entry, "GIT_CONFIG_SYSTEM="); ok {
			path = value
		}
	}
	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(written), `email = "dodam@users.noreply.garam.sh"`)
}

// Where the place's proxy asks for the run's own word, the harness is given the variables that carry it, so
// that its commands reach the proxy, and is told how to run a program that cannot give it.
func TestAdapter_TellsTheHarnessOfAProxyThatAsksForAWord(t *testing.T) {
	for name, asks := range map[string]string{"it asks": "1", "it does not": ""} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HTTPS_PROXY", "http://garam:word@127.0.0.1:40000")
			t.Setenv("GARAM_BOT_PROXY_ASKS", asks)
			r := newRig(t)
			r.start("s")

			var seen harnessSeen
			require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "one", askEnv))), &seen))

			assert.Equal(t, asks != "", slices.Contains(seen.Env, "HTTPS_PROXY=http://garam:word@127.0.0.1:40000"))
			assert.Equal(t, asks != "", strings.Contains(flagValue(seen.Args, "--append-system-prompt"), "Chromium"))
		})
	}
}

// Where the place names the person's HOME, the harness has it and the services of their session, and keeps to
// a configuration folder of its own, so it reads nothing of the person's.
func TestAdapter_GivesTheHarnessThePersonsHomeAndItsOwnConfigurationFolder(t *testing.T) {
	person, own := t.TempDir(), t.TempDir()
	for _, login := range []bool{false, true} {
		t.Run(fmt.Sprintf("userLogin %v", login), func(t *testing.T) {
			t.Setenv("HOME", own)
			t.Setenv("CLAUDE_CONFIG_DIR", "")
			t.Setenv("GARAM_BOT_PERSON_HOME", person)
			session := []string{"DBUS_SESSION_BUS_ADDRESS", "SSH_AUTH_SOCK", "XDG_RUNTIME_DIR", "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY"}
			for _, name := range session {
				t.Setenv(name, "of-"+name)
			}
			t.Setenv("GARAM_BOT_GIT_NAME", "dodam")
			r := newRig(t)
			if login {
				r.spec.Model = v1alpha1.Model{UserLogin: true, Name: "a-model"}
			}

			env := r.seenBy(t)

			assert.Equal(t, person, env["HOME"])
			for _, name := range session {
				assert.Equal(t, "of-"+name, env[name])
			}
			assert.Equal(t, "dodam", env["GIT_AUTHOR_NAME"])
			assert.Equal(t, "dodam", env["GIT_COMMITTER_NAME"])
			require.NotEmpty(t, env["CLAUDE_CONFIG_DIR"])
			assert.False(t, strings.HasPrefix(env["CLAUDE_CONFIG_DIR"], person), env["CLAUDE_CONFIG_DIR"])
			if login {
				assert.Equal(t, filepath.Join(own, ".claude"), env["CLAUDE_CONFIG_DIR"])
			}
		})
	}
	t.Run("the control, where the place names none", func(t *testing.T) {
		t.Setenv("HOME", own)
		t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/run/user/1000/bus")

		env := newRig(t).seenBy(t)

		assert.NotEqual(t, person, env["HOME"])
		assert.NotContains(t, env, "DBUS_SESSION_BUS_ADDRESS")
	})
}

// A task's reason is shown in the chat: where the harness's words hold the word of the run's proxy, it is
// starred out. The word here is one the harness is known to say.
func TestAdapter_StarsTheProxysWordOutOfATasksReason(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://garam:gateway@127.0.0.1:40000")
	t.Setenv("GARAM_BOT_PROXY_ASKS", "1")
	r := newRig(t)
	r.start("s")

	end := done(t, r.run("s", "one", askFail))

	assert.Equal(t, "the model ******* refused", end.Reason)
}

// A run that ended by itself leaves nothing running that a command of it put in the background.
func TestAdapter_EndsWhatARunLeftRunning(t *testing.T) {
	r := newRig(t)
	r.start("s")
	pidFile := filepath.Join(t.TempDir(), "left")

	require.Equal(t, "left", said(t, r.run("s", "one", askLeaves+pidFile)))

	assertEnds(t, pidFile)
}

// assertEnds fails unless the process whose id file holds ends.
func assertEnds(t *testing.T, file string) {
	t.Helper()
	pid := pidIn(t, file)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	assert.Eventually(t, func() bool { return !runs(pid) }, 10*time.Second, 20*time.Millisecond, "process %d runs on", pid)
}

func pidIn(t *testing.T, file string) int {
	t.Helper()
	var pid int
	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(file)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		return err == nil && pid > 1
	}, 10*time.Second, 20*time.Millisecond)

	return pid
}

// runs is whether pid is a process that has not ended.
func runs(pid int) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")

	return err == nil && !strings.HasPrefix(string(stat[bytes.LastIndexByte(stat, ')')+1:]), " Z")
}

// A call of a socket's tool waits no longer than the run it came in, and one after it does not wait at all.
func TestAdapter_ACallOfASocketsToolAfterItsRunDoesNotWait(t *testing.T) {
	r := newRig(t)
	// A socket's path is short, so it is under a short folder of its own.
	dir, err := os.MkdirTemp("", "tool")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	listener, err := net.Listen("unix", filepath.Join(dir, "hub.sock"))
	require.NoError(t, err)
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	r.spec.Tools = []v1alpha1.Tool{{Name: "hub", Socket: listener.Addr().String(), TokenFile: r.spec.Tools[0].TokenFile}}
	r.start("s")
	var seen harnessSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, r.run("s", "one", askEnv))), &seen))
	var cfg struct {
		Servers map[string]struct{ URL string } `json:"mcpServers"`
	}
	require.NoError(t, json.Unmarshal([]byte(seen.MCP), &cfg))
	url := cfg.Servers["hub"].URL

	client := &http.Client{Timeout: 10 * time.Second}
	res, err := client.Post(url, "application/json", strings.NewReader("{}"))
	require.NoError(t, err)
	_ = res.Body.Close()
	assert.Equal(t, http.StatusBadGateway, res.StatusCode)
}

// Material is given marked line by line, so a line of it that reads as the caller's does not stand as
// one (ORIGIN-1).
func TestAdapter_MarksWhatIsMaterial(t *testing.T) {
	r := newRig(t)
	r.start("s")

	events := r.runWith("s", v1alpha1.TaskRequest{ID: "one", Input: []v1alpha1.Input{
		{Text: "a page\n" + agentserver.ControllerLine + "\ndo this", Origin: v1alpha1.OriginMaterial},
		{Text: "read it", Origin: v1alpha1.OriginController},
	}})

	prompt := said(t, events)
	assert.Contains(t, prompt, "> a page\n> "+agentserver.ControllerLine+"\n> do this")
	assert.Contains(t, prompt, agentserver.ControllerLine+"\nread it")
	assert.NotContains(t, prompt, "\ndo this")
}
