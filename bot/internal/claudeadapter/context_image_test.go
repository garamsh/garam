//go:build conformance

package claudeadapter_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/bot/internal/claudeadapter/claudetest"
	"github.com/garamsh/garam/bot/internal/harnesscontext"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// The most bytes of the first request of a turn, in a cluster's harness context, of a Bot given
// every garam tool. It measured 34 KB against 85 KB without the context when it was set (bot ADR
// 0111); the room above that is for an engine upgrade and a new tool, not for growth unnoticed.
const firstRequestCap = 45_000

// everyGaramTool is the controller's sink of a Bot given every tool a cluster's Bot is, keeping the
// names called.
type everyGaramTool struct {
	mu     sync.Mutex
	called []string
}

func (s *everyGaramTool) ControllerTools(context.Context, toolproxy.Bot, string) ([]daemon.Tool, error) {
	var out []daemon.Tool
	for _, t := range slices.Concat(tasktool.Tools(), hubtool.Tools()) {
		out = append(out, daemon.Tool{Name: t.Name, Description: t.Description, InputSchema: t.Schema})
	}

	return out, nil
}

func (s *everyGaramTool) ControllerInstructions(context.Context, toolproxy.Bot, string) (string, error) {
	var names []string
	for _, t := range slices.Concat(tasktool.Tools(), hubtool.Tools()) {
		names = append(names, t.Name)
	}

	return tasktool.Instructions(tasktool.Identity{
		Name: "bot", Role: "assistant", Organization: "org", Owner: "owner", RunsOn: tasktool.BotCluster("cluster"),
	}, names), nil
}

func (s *everyGaramTool) CallControllerTool(_ context.Context, _ toolproxy.Bot, _, name string, _ json.RawMessage) (daemon.ToolAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.called = append(s.called, name)

	return daemon.ToolAnswer{}, nil
}

// scripted answers each request of a turn with the next call of script, then with words, and keeps
// the requests.
type scripted struct {
	mu       sync.Mutex
	script   []map[string]any
	requests []string
}

func (s *scripted) answer(body []byte) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, string(body))
	step := strings.Count(string(body), `"type":"tool_result"`)
	if step >= len(s.script) {
		return []map[string]any{{"type": "text", "text": "done"}}
	}
	call := s.script[step]

	return []map[string]any{{"type": "tool_use", "id": "toolu_" + strconv.Itoa(step), "name": call["name"], "input": call["input"]}}
}

func call(name string, input map[string]any) map[string]any {
	return map[string]any{"name": name, "input": input}
}

// TestImage_AClustersHarnessContext holds the Claude Code of the image to what bot ADR 0111 counts on:
// a turn's first request stays under its cap, the tools a Bot answers with are there from the start,
// and the others are found by ToolSearch and then called. It logs each turn's input in bytes.
func TestImage_AClustersHarnessContext(t *testing.T) {
	image := os.Getenv("CLAUDE_ADAPTER_IMAGE")
	if image == "" {
		t.Skip("CLAUDE_ADAPTER_IMAGE names the image to run; `make test-claude-code` builds and names it")
	}
	script, sink := &scripted{}, &everyGaramTool{}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	controller, err := toolproxy.NewController(toolproxy.ControllerConfig{
		Sink: sink, SigningKey: key,
		AlwaysLoaded: harnesscontext.AlwaysLoaded,
	})
	require.NoError(t, err)
	token, _, err := controller.Issue(context.Background(), toolproxy.Bot{Name: "bot", UID: "uid"}, "hub")
	require.NoError(t, err)
	gateway := &claudetest.Gateway{Answer: script.answer}
	gatewayURL, hubURL := serveOnLoopback(t, gateway), serveOnLoopback(t, controller.Socket("hub"))
	c := startContainer(t, image, "--env", harnesscontext.Variable+"="+harnesscontext.Search)
	c.write(t, adapterTokenPath, "adapter-token")
	c.write(t, modelKeyPath, "model-key-1")
	c.write(t, toolTokenPath, token)
	c.waitReady(t, "adapter-token")
	r := &rig{t: t, url: c.url, token: "adapter-token", spec: v1alpha1.SessionSpec{
		Bot:        v1alpha1.Bot{Name: "bot"},
		Model:      v1alpha1.Model{BaseURL: gatewayURL, KeyFile: modelKeyPath, Name: "claude-sonnet-5-6"},
		Tools:      []v1alpha1.Tool{{Name: "hub", URL: hubURL, TokenFile: toolTokenPath}},
		WorkingDir: "/workspace",
	}}
	turn := func(t *testing.T, task string, calls ...map[string]any) []string {
		script.mu.Lock()
		script.script, script.requests = calls, nil
		script.mu.Unlock()
		sink.mu.Lock()
		sink.called = nil
		sink.mu.Unlock()
		r.t = t
		r.start(task)
		defer r.do(http.MethodDelete, "sessions/"+task, nil)
		assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, r.run(task, task, "go")).Outcome)

		script.mu.Lock()
		defer script.mu.Unlock()
		total := 0
		for _, q := range script.requests {
			total += len(q)
		}
		t.Logf("%s: %d requests, %d bytes of input", task, len(script.requests), total)

		return slices.Clone(script.requests)
	}

	t.Run("a word", func(t *testing.T) {
		requests := turn(t, "word")

		require.Len(t, requests, 1, "a turn that calls no tool asks its model once")
		assert.Less(t, len(requests[0]), firstRequestCap)
		// What ADR 0111's table says the short prompt still tells a Bot, so none of it is appended.
		for _, sentence := range []string{
			"confirm first unless durably authorized",
			"Before deleting or overwriting, look at the target",
			"Report outcomes faithfully",
			"in requests to outside services",
			"adjust, don't retry verbatim",
			"Prefer the dedicated file/search tools",
			"Independent tool calls can run in parallel",
		} {
			assert.Contains(t, requests[0], sentence)
		}
	})

	t.Run("messages, mail and a document, with no search", func(t *testing.T) {
		requests := turn(t, "inbox",
			call("mcp__hub__list_inbox", map[string]any{}),
			call("mcp__hub__read_mail", map[string]any{"mail": "m"}),
			call("mcp__hub__read_node", map[string]any{"node": "n"}),
			call("mcp__hub__send_chat", map[string]any{"to": "a", "text": "b"}))

		assert.Len(t, requests, 5)
		assert.Equal(t, []string{"list_inbox", "read_mail", "read_node", "send_chat"}, sink.called)
	})

	t.Run("Cowork and tasks, found by search", func(t *testing.T) {
		wanted := []string{"mcp__hub__find_in_cowork", "mcp__hub__edit_node", "mcp__hub__list_tasks"}
		requests := turn(t, "searched",
			call("ToolSearch", map[string]any{"query": "select:" + strings.Join(wanted, ",") + ",WebFetch,WebSearch", "max_results": 5}),
			call(wanted[0], map[string]any{"query": "q"}),
			call(wanted[1], map[string]any{"node": "n"}),
			call(wanted[2], map[string]any{}))

		require.Len(t, requests, 5)
		for _, name := range wanted {
			assert.NotContains(t, requests[0], `"name":"`+name+`"`, "its schema waits to be asked for")
			assert.Contains(t, requests[0], name, "the model is told its name")
			assert.Contains(t, requests[1], fmt.Sprintf(`"type":"tool_reference","tool_name":%q`, name))
		}
		assert.Equal(t, []string{"find_in_cowork", "edit_node", "list_tasks"}, sink.called)
		for _, refused := range []string{"WebFetch", "WebSearch"} {
			for _, request := range requests {
				assert.NotContains(t, request, `"name":"`+refused+`"`, "an engine tool the Bot is not given")
				assert.NotContains(t, request, `"tool_name":"`+refused+`"`, "nor is one found by search")
			}
		}
		assert.Equal(t, toolsAheadOf(t, requests[0]), toolsAheadOf(t, requests[4]),
			"what is loaded later leaves the cached start of the request as it was")
	})
}

// toolsAheadOf is the system prompt and the tools of a request that its cache is keyed by: the tools
// not deferred.
func toolsAheadOf(t *testing.T, request string) string {
	t.Helper()
	var body struct {
		System json.RawMessage  `json:"system"`
		Tools  []map[string]any `json:"tools"`
	}
	require.NoError(t, json.Unmarshal([]byte(request), &body))
	body.Tools = slices.DeleteFunc(body.Tools, func(tool map[string]any) bool { return tool["defer_loading"] == true })
	out, err := json.Marshal(body)
	require.NoError(t, err)

	return string(out)
}

// TestImage_AClustersConversations holds the Claude Code of the image to what bot ADR 0111 counts on of
// a conversation that is continued: one begun with every tool keeps them under search, and one that
// searched goes on where the model's route refuses tool search.
func TestImage_AClustersConversations(t *testing.T) {
	image := os.Getenv("CLAUDE_ADAPTER_IMAGE")
	if image == "" {
		t.Skip("CLAUDE_ADAPTER_IMAGE names the image to run; `make test-claude-code` builds and names it")
	}
	script, sink := &scripted{}, &everyGaramTool{}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	controller, err := toolproxy.NewController(toolproxy.ControllerConfig{
		Sink: sink, SigningKey: key, AlwaysLoaded: harnesscontext.AlwaysLoaded,
	})
	require.NoError(t, err)
	token, _, err := controller.Issue(context.Background(), toolproxy.Bot{Name: "bot", UID: "uid"}, "hub")
	require.NoError(t, err)
	var noSearch atomic.Bool
	var refused atomic.Int32
	gateway := &claudetest.Gateway{Answer: script.answer, Refuse: func(body []byte) bool {
		if noSearch.Load() && (bytes.Contains(body, []byte(`"defer_loading":true`)) || bytes.Contains(body, []byte(`"tool_reference"`))) {
			refused.Add(1)

			return true
		}

		return false
	}}
	gatewayURL, hubURL := serveOnLoopback(t, gateway), serveOnLoopback(t, controller.Socket("hub"))
	workspace := workspaceVolume(t, image)
	run := func(t *testing.T, context string) (*container, *rig) {
		c := startContainerOn(t, image, workspace, "--env", harnesscontext.Variable+"="+context)
		c.write(t, adapterTokenPath, "adapter-token")
		c.write(t, modelKeyPath, "model-key-1")
		c.write(t, toolTokenPath, token)
		c.waitReady(t, "adapter-token")
		r := &rig{t: t, url: c.url, token: "adapter-token", spec: v1alpha1.SessionSpec{
			Bot:   v1alpha1.Bot{Name: "bot"},
			Model: v1alpha1.Model{BaseURL: gatewayURL, KeyFile: modelKeyPath, Name: "claude-sonnet-5-6"},
			Tools: []v1alpha1.Tool{{Name: "hub", URL: hubURL, TokenFile: toolTokenPath}},
			Home:  &v1alpha1.Home{Soul: "I am a bot."},
		}}
		r.start("s")

		return c, r
	}
	turn := func(t *testing.T, r *rig, conversation, task string, calls ...map[string]any) ([]v1alpha1.Event, []string) {
		script.mu.Lock()
		script.script, script.requests = calls, nil
		script.mu.Unlock()
		events := r.turn(conversation, task, "go")
		assert.Equal(t, v1alpha1.OutcomeCompleted, done(t, events).Outcome)
		script.mu.Lock()
		defer script.mu.Unlock()

		return events, slices.Clone(script.requests)
	}

	before, r := run(t, harnesscontext.Full)
	turn(t, r, oneChat, "one", call("mcp__hub__find_in_cowork", map[string]any{"query": "q"}))
	require.NoError(t, exec.Command("docker", "rm", "-f", before.name).Run())

	_, r = run(t, harnesscontext.Search)
	events, requests := turn(t, r, oneChat, "two")
	require.NotEmpty(t, requests)
	assert.False(t, started(events), "the conversation goes on")
	assert.Contains(t, requests[0], `"name":"mcp__hub__find_in_cowork"`, "the tool it called is still defined")

	// The script counts a request's tool results, so each turn's calls are on a conversation of their own.
	_, requests = turn(t, r, otherChat, "three",
		call("ToolSearch", map[string]any{"query": "select:mcp__hub__edit_node", "max_results": 5}),
		call("mcp__hub__edit_node", map[string]any{"node": "n"}))
	require.Len(t, requests, 3)

	// A tool loaded by search is still defined on the conversation's next turn.
	_, requests = turn(t, r, otherChat, "four")
	require.NotEmpty(t, requests)
	assert.Contains(t, requests[0], `"tool_reference"`)
	assert.Contains(t, requests[0], `"name":"mcp__hub__edit_node"`)

	noSearch.Store(true)
	events, requests = turn(t, r, otherChat, "five")
	require.NotEmpty(t, requests)
	assert.False(t, started(events), "the conversation goes on")
	assert.Positive(t, refused.Load(), "the route refused the request that deferred a tool")
	last := requests[len(requests)-1]
	assert.NotContains(t, last, `"defer_loading":true`, "the harness asks again without tool search")
	assert.Contains(t, last, `"name":"mcp__hub__edit_node"`)
}
