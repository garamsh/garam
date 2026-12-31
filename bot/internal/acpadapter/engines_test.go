//go:build conformance

package acpadapter_test

import (
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/conformance"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/mcpfake"
	"github.com/garamsh/garam/bot/internal/acpadapter"
	"github.com/garamsh/garam/bot/internal/agenthome"
	"github.com/garamsh/garam/bot/internal/enginetest"
)

// engineModels is the model.name each engine is run with through the stand-in provider: opencode's
// names the provider whose API the stand-in speaks, Codex's is its own default.
var engineModels = map[string]string{"codex": "", "opencode": "anthropic/claude-haiku-4-5"}

// TestEngines_PassTheConformanceSuite runs the suite, and a chat, against each real engine the
// bridge can point at a base URL: the bridge drives the engine's own ACP agent, which calls a
// stand-in of its provider's API through the bridge's model proxy, so the run needs no login and
// sends nothing off the machine. It is `make test-acp-engines`'s, which installs the engines and
// names their folder in ACP_ENGINES_PATH. Antigravity reaches its model with a Google login alone,
// so it is the PC's to run (garam#2477).
func TestEngines_PassTheConformanceSuite(t *testing.T) {
	path := os.Getenv("ACP_ENGINES_PATH")
	if path == "" {
		t.Skip("ACP_ENGINES_PATH names the folder of the engines' commands; `make test-acp-engines` installs them")
	}
	enginetest.Home(t)
	t.Setenv("PATH", path+string(os.PathListSeparator)+os.Getenv("PATH"))
	for harness, model := range engineModels {
		t.Run(harness, func(t *testing.T) {
			profile := acpadapter.Profiles[harness]
			_, err := exec.LookPath(profile.Command[0])
			require.NoError(t, err, "the engine is installed")
			provider := &standInProvider{}
			providerServer := httptest.NewServer(provider)
			t.Cleanup(providerServer.Close)
			files := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(files, "model-key"), []byte("model-key"), 0o600))
			version := acpadapter.Version(t.Context(), profile)
			assert.NotEqual(t, "unknown", version)
			adapter := httptest.NewServer(acpadapter.New(acpadapter.Config{
				Profile: profile, Version: version, StateDir: t.TempDir(),
				Token: func() ([]byte, error) { return []byte("adapter-token"), nil },
			}))
			t.Cleanup(adapter.Close)
			spec := v1alpha1.SessionSpec{
				Bot:          v1alpha1.Bot{Name: "bot"},
				Instructions: "Answer in one word.",
				Model:        v1alpha1.Model{BaseURL: providerServer.URL, KeyFile: filepath.Join(files, "model-key"), Name: model},
				WorkingDir:   t.TempDir(),
			}

			t.Run("the suite", func(t *testing.T) {
				conformance.Run(t, conformance.Subject{BaseURL: adapter.URL, Token: "adapter-token", Session: spec, Timeout: 3 * time.Minute})
			})

			t.Run("a chat through the model proxy, with a tool through the tool proxy", func(t *testing.T) {
				tools := &mcpfake.Server{}
				stub := httptest.NewTLSServer(tools)
				t.Cleanup(stub.Close)
				trust := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: stub.Certificate().Raw})
				require.NoError(t, os.WriteFile(filepath.Join(files, "tool-token"), []byte("tool-token"), 0o600))
				require.NoError(t, os.WriteFile(filepath.Join(files, "tool-trust.pem"), trust, 0o600))
				chat := spec
				chat.Tools = []v1alpha1.Tool{{
					Name: "stub", URL: stub.URL + "/mcp",
					TokenFile: filepath.Join(files, "tool-token"), TrustFile: filepath.Join(files, "tool-trust.pem"),
				}}
				r := &rig{t: t, url: adapter.URL, token: "adapter-token"}
				r.start("chat", chat)
				before := len(provider.seen())
				events := r.run("chat", "hello", "Reply with the word ready.")
				assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome)
				assert.Equal(t, "ready", said(t, events))
				calls := provider.seen()[before:]
				require.NotEmpty(t, calls)
				for _, call := range calls {
					assert.Equal(t, "model-key", call.key, "the proxy put the model's key in place of the harness's placeholder")
				}
				require.NotEmpty(t, tools.Requests(), "the engine reached the session's tool")
				for _, request := range tools.Requests() {
					assert.Equal(t, "tool-token", request.Token, "the proxy put the tool token in the request")
				}
			})
		})
	}
}

// TestEngines_GoOnWithAConversation holds each real engine to CONV-1 to CONV-4 as `make
// test-acp-engines` runs them: a turn after the adapter's process ended is told what was said before
// by the engine itself, another conversation is not, one the engine holds no more begins anew with
// what the caller remembers, and so does one another engine began.
func TestEngines_GoOnWithAConversation(t *testing.T) {
	path := os.Getenv("ACP_ENGINES_PATH")
	if path == "" {
		t.Skip("ACP_ENGINES_PATH names the folder of the engines' commands; `make test-acp-engines` installs them")
	}
	enginetest.Home(t)
	t.Setenv("PATH", path+string(os.PathListSeparator)+os.Getenv("PATH"))
	for harness, model := range engineModels {
		t.Run(harness, func(t *testing.T) {
			provider := &standInProvider{}
			server := httptest.NewServer(provider)
			t.Cleanup(server.Close)
			root, files := t.TempDir(), t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(files, "model-key"), []byte("model-key"), 0o600))
			turn := func(task, conversation, input string) (began bool, asked string) {
				adapter := httptest.NewServer(acpadapter.New(acpadapter.Config{
					Profile: acpadapter.Profiles[harness], Version: "9.9.9", StateDir: t.TempDir(), DefaultDir: root,
					Token: func() ([]byte, error) { return []byte("adapter-token"), nil },
				}))
				t.Cleanup(adapter.Close)
				r := &rig{t: t, url: adapter.URL, token: "adapter-token"}
				r.start("s", v1alpha1.SessionSpec{
					Bot:   v1alpha1.Bot{Name: "bot"},
					Home:  &v1alpha1.Home{Soul: "I am Mira."},
					Model: v1alpha1.Model{BaseURL: server.URL, KeyFile: filepath.Join(files, "model-key"), Name: model},
				})
				before := len(provider.seen())
				request := v1alpha1.TaskRequest{
					ID: task, Conversation: conversation, Earlier: "earlier: remembered-" + task, Input: []v1alpha1.Input{{Text: input}},
				}
				if input == conformance.HoldInput {
					status, body := r.do(http.MethodPost, "sessions/s/tasks", request)
					require.Equal(t, http.StatusAccepted, status, string(body))
					require.Eventually(t, func() bool { return len(provider.seen()) > before }, time.Minute, 10*time.Millisecond)
					status, _ = r.do(http.MethodPost, "sessions/s/tasks/"+task+"/stop", nil)
					require.Equal(t, http.StatusAccepted, status)
					require.Equal(t, v1alpha1.OutcomeStopped, done(t, r.waitDone("s", task)).Outcome)
					r.do(http.MethodDelete, "sessions/s", nil)
					return false, ""
				}
				events := r.runWith("s", request)
				require.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome, "%+v", events)
				r.do(http.MethodDelete, "sessions/s", nil)
				calls := provider.seen()[before:]
				require.NotEmpty(t, calls)
				for _, e := range events {
					began = began || e.Type == v1alpha1.EventConversationStarted
				}
				for i, call := range calls {
					asked += call.body
					t.Logf("%s: request %d to %s of %d bytes", task, i, call.path, len(call.body))
				}
				return began, asked
			}

			began, asked := turn("one", oneChat, "the word is plum")
			assert.True(t, began)
			assert.Contains(t, asked, "remembered-one")

			began, asked = turn("two", oneChat, "which word")
			assert.False(t, began, "the engine goes on with it")
			assert.Contains(t, asked, "the word is plum")
			assert.NotContains(t, asked, "remembered-two")

			stopped := strings.Repeat("stopped-chat", 2)
			turn("five", stopped, "the word is pear")
			turn("six", stopped, conformance.HoldInput)
			provider.release()
			began, asked = turn("seven", stopped, "which word")
			assert.False(t, began, "a turn stopped while it was answered ends no conversation")
			assert.Contains(t, asked, "the word is pear")

			began, asked = turn("three", strings.Repeat("other-chat", 3), "which word")
			assert.True(t, began)
			assert.NotContains(t, asked, "the word is plum", "another conversation is given none of it")

			records, err := filepath.Glob(filepath.Join(root, "conversations", "*.json"))
			require.NoError(t, err)
			require.Len(t, records, 3)
			kept := agenthome.NewConversation(root, oneChat)
			require.NoError(t, kept.Keep("11111111-2222-4333-8444-555555555555"), "a session of another engine's")
			began, asked = turn("four", oneChat, "which word")
			assert.True(t, began)
			assert.Contains(t, asked, "remembered-four")
		})
	}
}

// standInProvider answers the two provider APIs the engines speak, as streams of one text: the
// Anthropic Messages API, opencode's through its anthropic provider, and the OpenAI Responses API,
// Codex's. A request carrying the suite's HoldInput is held until its caller goes away, as a model
// still working is.
type standInProvider struct {
	mu    sync.Mutex
	calls []providerCall
	// released says it holds no request any more.
	released bool
}

type providerCall struct{ path, key, body string }

// release has it hold no more, so that a conversation a held request is in goes on.
func (p *standInProvider) release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.released = true
}

func (p *standInProvider) seen() []providerCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]providerCall(nil), p.calls...)
}

func (p *standInProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if k := r.Header.Get("X-Api-Key"); k != "" {
		key = k
	}
	p.mu.Lock()
	released := p.released
	p.calls = append(p.calls, providerCall{path: r.URL.Path, key: key, body: string(body)})
	p.mu.Unlock()
	if strings.Contains(string(body), conformance.HoldInput) && !released {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		return
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/messages"):
		stream(w, [][2]string{
			{"message_start", `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m",` +
				`"content":[],"stop_reason":null,"usage":{"input_tokens":1,"output_tokens":0}}}`},
			{"content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`},
			{"content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ready"}}`},
			{"content_block_stop", `{"type":"content_block_stop","index":0}`},
			{"message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`},
			{"message_stop", `{"type":"message_stop"}`},
		})
	case strings.HasSuffix(r.URL.Path, "/responses"):
		item := `{"type":"message","id":"msg_1","role":"assistant","status":"completed",` +
			`"content":[{"type":"output_text","text":"ready","annotations":[]}]}`
		stream(w, [][2]string{
			{"response.created", `{"type":"response.created","response":{"id":"resp_1"}}`},
			{"response.output_item.added", `{"type":"response.output_item.added","output_index":0,` +
				`"item":{"type":"message","id":"msg_1","role":"assistant","status":"in_progress","content":[]}}`},
			{"response.output_text.delta", `{"type":"response.output_text.delta","item_id":"msg_1","output_index":0,` +
				`"content_index":0,"delta":"ready"}`},
			{"response.output_item.done", `{"type":"response.output_item.done","output_index":0,"item":` + item + `}`},
			{"response.completed", `{"type":"response.completed","response":{"id":"resp_1","usage":{"input_tokens":1,` +
				`"input_tokens_details":{"cached_tokens":0},"output_tokens":1,"output_tokens_details":{"reasoning_tokens":0},"total_tokens":2}}}`},
		})
	default:
		http.NotFound(w, r)
	}
}

func stream(w http.ResponseWriter, events [][2]string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range events {
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e[0], e[1])
	}
}

// TestEngines_AnswerAChatWithTheUsersLogin runs a chat on each engine ACP_ENGINES_USER_LOGIN names,
// comma-separated, with a login the user made with the engine itself (model.userLogin), as at a
// PC: the engine's own folders under ACP_ENGINES_LOGIN_HOME, never the user's home, hold it, and its answer comes from its real model. The
// chat's session has a tool, an MCP server stub, which the engine must reach through the bridge's
// tool proxy. It is the PC's run of garam#2477, for Antigravity above all, whose only way to its
// model is the user's Google login.
func TestEngines_AnswerAChatWithTheUsersLogin(t *testing.T) {
	names := os.Getenv("ACP_ENGINES_USER_LOGIN")
	if names == "" {
		t.Skip("ACP_ENGINES_USER_LOGIN names the engines to run with the user's own login, such as antigravity,codex")
	}
	home := os.Getenv("ACP_ENGINES_LOGIN_HOME")
	require.NotEmpty(t, home, "ACP_ENGINES_LOGIN_HOME names a folder the engines were signed in to as their HOME")
	enginetest.HomeAt(t, home)
	if path := os.Getenv("ACP_ENGINES_PATH"); path != "" {
		t.Setenv("PATH", path+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	for _, harness := range strings.Split(names, ",") {
		t.Run(harness, func(t *testing.T) {
			profile, ok := acpadapter.Profiles[harness]
			require.True(t, ok, "%s is one of the bridge's profiles", harness)
			_, err := exec.LookPath(profile.Command[0])
			require.NoError(t, err, "the engine is installed")
			tools := &mcpfake.Server{}
			stub := httptest.NewServer(tools)
			t.Cleanup(stub.Close)
			files := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(files, "tool-token"), []byte("tool-token"), 0o600))
			adapter := httptest.NewServer(acpadapter.New(acpadapter.Config{
				Profile: profile, Version: acpadapter.Version(t.Context(), profile), StateDir: t.TempDir(),
				Token: func() ([]byte, error) { return []byte("adapter-token"), nil },
			}))
			t.Cleanup(adapter.Close)
			r := &rig{t: t, url: adapter.URL, token: "adapter-token"}
			r.start("chat", v1alpha1.SessionSpec{
				Bot:          v1alpha1.Bot{Name: "bot"},
				Instructions: "Answer in one word.",
				Model:        v1alpha1.Model{UserLogin: true},
				Tools:        []v1alpha1.Tool{{Name: "stub", URL: stub.URL + "/mcp", TokenFile: filepath.Join(files, "tool-token")}},
				WorkingDir:   t.TempDir(),
			})
			events := r.run("chat", "hello", "Reply with the word ready.")
			t.Logf("%s answered %+v", harness, events)
			assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome)
			assert.Contains(t, strings.ToLower(said(t, events)), "ready")
			require.NotEmpty(t, tools.Requests(), "the engine reached the session's tool")
			for _, request := range tools.Requests() {
				assert.Equal(t, "tool-token", request.Token, "the proxy put the tool token in the request")
			}
		})
	}
}
