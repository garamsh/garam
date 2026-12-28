package acpadapter_test

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// fakeEnv makes the test binary act as an ACP agent: the bridge runs it as its harness and speaks
// ACP v1 to it over stdio, which is the part of an agent the bridge depends on. What a real agent
// does is the PC's to show (garam#2477).
//
//go:embed testdata/codex-updates.jsonl
var codexShapes string

//go:embed testdata/opencode-updates.jsonl
var opencodeShapes string

//go:embed testdata/codex-2.17-updates.jsonl
var codex217Shapes string

//go:embed testdata/opencode-2-updates.jsonl
var opencode2Shapes string

const fakeEnv = "ACPADAPTER_FAKE_AGENT"

// The switches of the fake agent, set in its environment.
const (
	// fakeProtocol, where set, is the protocol version it answers initialize with.
	fakeProtocol = "FAKE_PROTOCOL"
	// fakeNoHTTP has it take no MCP server over HTTP.
	fakeNoHTTP = "FAKE_NO_HTTP"
	// fakeNoSystemPrompt has it take no system prompt at session/new.
	fakeNoSystemPrompt = "FAKE_NO_SYSTEM_PROMPT"
	// fakeNoModel has it offer no model to choose.
	fakeNoModel = "FAKE_NO_MODEL"
	// fakeNoDefault has its model option name no current value.
	fakeNoDefault = "FAKE_NO_DEFAULT"
	// fakeNeedsLogin has it answer session/new that a login is required.
	fakeNeedsLogin = "FAKE_NEEDS_LOGIN"
	// fakeBase and fakeKey are the model's base URL and key, which the test profile's gateway
	// sets: each prompt then first makes one model call, as a harness through the gateway does.
	fakeBase = "FAKE_BASE"
	fakeKey  = "FAKE_KEY"
)

// The prompts the fake agent acts on, at the end of the prompt's last block. Any other it answers
// with an echo of that block, after its model call and its tools' initialize.
const (
	askEnv        = "ask: environment"
	askToolCalls  = "ask: tool calls"
	askShapes     = "shapes of "
	askEdges      = "the edges"
	askGrowing    = "output that grows"
	askLeft       = "a call left running"
	askPermission = "ask: permission"
	askNoAllow    = "ask: permission with no allow"
	askFiles      = "ask: files"
	askExit       = "ask: exit"
	askRefusal    = "ask: refusal"
	askError      = "ask: error"
	askHold       = "conformance: hold"
	askStays      = "ask: stays " // leaves a child of its own and a detached one, their pids in files of the folder named
)

// agentSeen is what the fake agent reports of its session for askEnv.
type agentSeen struct {
	Env          []string        `json:"env"`
	Cwd          string          `json:"cwd"`
	MCPServers   json.RawMessage `json:"mcpServers"`
	SystemPrompt json.RawMessage `json:"systemPrompt"`
	Model        string          `json:"model"`
	// Loaded is the session session/load named, empty for a new one.
	Loaded  string   `json:"loaded"`
	Prompt  []string `json:"prompt"`
	Version int      `json:"version"`
	// PID is the agent process's, so a test sees whether it was started again.
	PID int `json:"pid"`
}

// fakeKept is the file the fake agent keeps the session id in.
func fakeKept(id string) string { return filepath.Join(os.Getenv("HOME"), id) }

// fakeNoLoad has the fake agent take no session/load.
const fakeNoLoad = "ACPADAPTER_FAKE_NO_LOAD"

type fakeMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type fakeAgent struct {
	out io.Writer
	wmu sync.Mutex

	mu      sync.Mutex
	seen    agentSeen
	servers []struct{ Name, URL string }
	cancel  chan struct{}
	replies map[string]chan fakeMessage
	nextID  int
}

func runFakeAgent(in io.Reader, out io.Writer) int {
	f := &fakeAgent{out: out, replies: map[string]chan fakeMessage{}, cancel: make(chan struct{}, 1)}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	var wg sync.WaitGroup
	for scanner.Scan() {
		var m fakeMessage
		if err := json.Unmarshal(scanner.Bytes(), &m); err != nil {
			continue
		}
		switch {
		case m.Method == "session/prompt":
			// A prompt waits on the client's answers, so it runs beside the reading.
			wg.Go(func() { f.prompt(m) })
		case m.Method == "session/cancel":
			select {
			case f.cancel <- struct{}{}:
			default:
			}
		case m.Method != "":
			f.request(m)
		default:
			f.mu.Lock()
			reply := f.replies[string(m.ID)]
			f.mu.Unlock()
			if reply != nil {
				reply <- m
			}
		}
	}
	wg.Wait()

	return 0
}

func (f *fakeAgent) send(v any) {
	line, _ := json.Marshal(v)
	f.wmu.Lock()
	defer f.wmu.Unlock()
	_, _ = f.out.Write(append(line, '\n'))
}

func (f *fakeAgent) result(id json.RawMessage, result any) {
	f.send(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (f *fakeAgent) refuse(id json.RawMessage, code int, message string) {
	f.send(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message}})
}

func (f *fakeAgent) update(update map[string]any) {
	f.send(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": "fake-session", "update": update}})
}

func (f *fakeAgent) say(text string) {
	f.update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": text}})
}

// ask sends the client a request and waits for its answer.
func (f *fakeAgent) ask(method string, params any) fakeMessage {
	f.mu.Lock()
	f.nextID++
	id := fmt.Sprintf("%d", 1000+f.nextID)
	reply := make(chan fakeMessage, 1)
	f.replies[id] = reply
	f.mu.Unlock()
	f.send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(id), "method": method, "params": params})
	select {
	case m := <-reply:
		return m
	case <-time.After(30 * time.Second):
		return fakeMessage{}
	}
}

func (f *fakeAgent) request(m fakeMessage) {
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion int `json:"protocolVersion"`
		}
		_ = json.Unmarshal(m.Params, &p)
		f.mu.Lock()
		f.seen.Version = p.ProtocolVersion
		f.mu.Unlock()
		version := 1
		if v := os.Getenv(fakeProtocol); v != "" {
			_, _ = fmt.Sscan(v, &version)
		}
		sessionCapabilities := map[string]any{"delete": map[string]any{}}
		if os.Getenv(fakeNoSystemPrompt) == "" {
			sessionCapabilities["systemPrompt"] = map[string]any{}
		}
		f.result(m.ID, map[string]any{
			"protocolVersion": version,
			"agentInfo":       map[string]any{"name": "fake-agent", "version": "1.2.3"},
			"agentCapabilities": map[string]any{
				"mcpCapabilities":     map[string]any{"http": os.Getenv(fakeNoHTTP) == "", "sse": false},
				"sessionCapabilities": sessionCapabilities,
				"loadSession":         os.Getenv(fakeNoLoad) == "",
			},
			"authMethods": []any{map[string]any{"id": "fake-login", "name": "Log in"}},
		})
	case "session/new":
		if os.Getenv(fakeNeedsLogin) != "" {
			f.refuse(m.ID, -32000, "Authentication required")
			return
		}
		var p struct {
			Cwd          string          `json:"cwd"`
			MCPServers   json.RawMessage `json:"mcpServers"`
			SystemPrompt json.RawMessage `json:"systemPrompt"`
		}
		_ = json.Unmarshal(m.Params, &p)
		f.mu.Lock()
		f.seen.Cwd, f.seen.MCPServers, f.seen.SystemPrompt = p.Cwd, p.MCPServers, p.SystemPrompt
		_ = json.Unmarshal(p.MCPServers, &f.servers)
		f.mu.Unlock()
		options := []any{map[string]any{"id": "mode", "category": "mode"}}
		if os.Getenv(fakeNoModel) == "" {
			option := map[string]any{"id": "the-model", "category": "model"}
			if os.Getenv(fakeNoDefault) == "" {
				option["currentValue"] = "fake-default"
			}
			options = append(options, option)
		}
		// An update outside a prompt, as an agent's greeting is, which no task reports.
		f.say("greeting outside a prompt")
		if strings.Contains(p.Cwd, "conversations") {
			_ = os.WriteFile(fakeKept("fake-session"), nil, 0o600)
		}
		f.result(m.ID, map[string]any{"sessionId": "fake-session", "configOptions": options})
	case "session/load":
		var p struct {
			SessionID string `json:"sessionId"`
			Cwd       string `json:"cwd"`
		}
		_ = json.Unmarshal(m.Params, &p)
		if _, err := os.Stat(fakeKept(p.SessionID)); err != nil {
			f.refuse(m.ID, -32002, "session not found")
			return
		}
		f.mu.Lock()
		f.seen.Cwd, f.seen.Loaded = p.Cwd, p.SessionID
		f.mu.Unlock()
		// The conversation is replayed before the answer, which no task reports.
		f.say("a turn of before")
		f.result(m.ID, map[string]any{})
	case "session/delete":
		var p struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(m.Params, &p)
		_ = os.Remove(fakeKept(p.SessionID))
		f.result(m.ID, map[string]any{})
	case "session/set_config_option":
		var p struct {
			ConfigID string `json:"configId"`
			Value    string `json:"value"`
		}
		_ = json.Unmarshal(m.Params, &p)
		if p.ConfigID != "the-model" {
			f.refuse(m.ID, -32602, "no option "+p.ConfigID)
			return
		}
		f.mu.Lock()
		f.seen.Model = p.Value
		f.mu.Unlock()
		f.result(m.ID, map[string]any{})
	default:
		f.refuse(m.ID, -32601, "method not found")
	}
}

func (f *fakeAgent) prompt(m fakeMessage) {
	var p struct {
		Prompt []struct {
			Text string `json:"text"`
		} `json:"prompt"`
	}
	_ = json.Unmarshal(m.Params, &p)
	texts := make([]string, 0, len(p.Prompt))
	for _, b := range p.Prompt {
		texts = append(texts, b.Text)
	}
	f.mu.Lock()
	f.seen.Prompt = texts
	f.mu.Unlock()
	last := ""
	if len(texts) > 0 {
		last = texts[len(texts)-1]
	}
	end := func(stopReason string) { f.result(m.ID, map[string]any{"stopReason": stopReason}) }
	switch {
	case strings.Contains(last, askStays):
		// One the agent keeps, as it does a tool server, and one a command of its put in the background.
		dir := last[strings.Index(last, askStays)+len(askStays):]
		kept := exec.Command("sleep", "60")
		_ = kept.Start()
		_ = os.WriteFile(filepath.Join(dir, "kept"), []byte(strconv.Itoa(kept.Process.Pid)), 0o600)
		detached := exec.Command("sh", "-c", `sleep 60 >/dev/null 2>&1 & echo $! > "$0"`, filepath.Join(dir, "detached"))
		detached.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		_ = detached.Run()
		end("end_turn")
	case strings.HasSuffix(last, askHold):
		<-f.cancel
		end("cancelled")
	case strings.HasSuffix(last, askEnv):
		f.mu.Lock()
		seen := f.seen
		f.mu.Unlock()
		seen.Env, seen.PID = os.Environ(), os.Getpid()
		raw, _ := json.Marshal(seen)
		f.say(string(raw))
		end("end_turn")
	case strings.Contains(last, askShapes):
		// The updates a real agent sent, one a line.
		lines := codexShapes
		switch {
		case strings.HasSuffix(last, "opencode"):
			lines = opencodeShapes
		case strings.HasSuffix(last, "codex 2.17"):
			lines = codex217Shapes
		case strings.HasSuffix(last, "opencode 2"):
			lines = opencode2Shapes
		}
		for _, line := range strings.Split(strings.TrimSpace(lines), "\n") {
			var update map[string]any
			if err := json.Unmarshal([]byte(line), &update); err != nil {
				f.refuse(m.ID, -32603, err.Error())
			}
			f.update(update)
		}
		end("end_turn")
	case strings.HasSuffix(last, askEdges):
		piece := strings.Repeat("x", 4095) + "\n"
		f.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "long", "name": "exec_command", "status": "in_progress"})
		for range 100 {
			f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "long", "_meta": map[string]any{"terminal_output_delta": map[string]any{"data": piece}}})
		}
		f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "long", "status": "completed"})
		f.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "waiting", "title": "read", "status": "pending"})
		end("end_turn")
	case strings.HasSuffix(last, askLeft):
		// Two pieces at once, the second of which waits, and no end of the call.
		f.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "left", "title": "bash", "status": "in_progress"})
		for _, piece := range []string{"pass 1\n", "pass 2\n"} {
			f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "left", "_meta": map[string]any{"terminal_output_delta": map[string]any{"data": piece}}})
		}
		end("end_turn")
	case strings.HasSuffix(last, askGrowing):
		// All the output so far each time, further apart than an adapter joins pieces.
		f.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "growing", "title": "bash", "status": "in_progress"})
		for _, whole := range []string{"pass 1\n", "pass 1\npass 2\n"} {
			f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "growing", "content": []any{map[string]any{"type": "content", "content": map[string]any{"type": "text", "text": whole}}}})
			time.Sleep(time.Second)
		}
		f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "growing", "status": "completed"})
		end("end_turn")
	case strings.HasSuffix(last, askToolCalls):
		f.say("let me ")
		f.say("look")
		f.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "call-1", "title": "echo", "name": "mcp__stub__echo", "status": "in_progress", "rawInput": map[string]any{"text": "hello"}})
		f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "call-1", "status": "in_progress"})
		f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "call-1", "status": "completed"})
		f.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "call-1", "status": "completed"})
		f.update(map[string]any{"sessionUpdate": "agent_thought_chunk", "content": map[string]any{"type": "text", "text": "a thought"}})
		f.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "call-2", "title": "Run ls", "kind": "execute", "status": "failed"})
		f.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "call-codex", "title": "stub: echo", "kind": "execute", "status": "completed", "_meta": map[string]any{"is_mcp_tool_call": true}})
		f.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "call-opencode", "title": "stub_echo", "kind": "other", "status": "completed"})
		f.say("do")
		f.say("ne")
		end("end_turn")
	case strings.HasSuffix(last, askNoAllow):
		answer := f.ask("session/request_permission", map[string]any{"sessionId": "fake-session", "toolCall": map[string]any{"toolCallId": "call-1"},
			"options": []any{map[string]any{"optionId": "always", "name": "Always", "kind": "allow_always"}, map[string]any{"optionId": "no", "name": "No", "kind": "reject_once"}}})
		f.say(string(answer.Result))
		end("end_turn")
	case strings.HasSuffix(last, askPermission):
		answer := f.ask("session/request_permission", map[string]any{"sessionId": "fake-session", "toolCall": map[string]any{"toolCallId": "call-1"},
			"options": []any{map[string]any{"optionId": "always", "name": "Always", "kind": "allow_always"}, map[string]any{"optionId": "once", "name": "Once", "kind": "allow_once"}, map[string]any{"optionId": "no", "name": "No", "kind": "reject_once"}}})
		f.say(string(answer.Result))
		end("end_turn")
	case strings.HasSuffix(last, askFiles):
		answer := f.ask("fs/read_text_file", map[string]any{"sessionId": "fake-session", "path": "/etc/hostname"})
		f.say(string(answer.Error))
		end("end_turn")
	case strings.HasSuffix(last, askExit):
		fmt.Fprint(os.Stderr, "the agent fell over")
		os.Exit(3)
	case strings.HasSuffix(last, askRefusal):
		end("refusal")
	case strings.HasSuffix(last, askError):
		f.refuse(m.ID, -32603, "Internal error: the provider is down")
	default:
		if err := f.reach(); err != nil {
			f.refuse(m.ID, -32603, err.Error())
			return
		}
		f.say("echo: ")
		f.say(last)
		end("end_turn")
	}
}

// reach makes the prompt's one model call, where the gateway is set, and initializes each MCP
// server of the session, as a harness reaches its model and its tools.
func (f *fakeAgent) reach() error {
	if base := os.Getenv(fakeBase); base != "" {
		body := `{"model":"fake","max_tokens":16,"messages":[{"role":"user","content":"Reply with the word ready."}]}`
		header := http.Header{"X-Api-Key": {os.Getenv(fakeKey)}, "Content-Type": {"application/json"}, "Anthropic-Version": {"2023-06-01"}}
		if err := post(base+"/v1/messages", body, header); err != nil {
			return fmt.Errorf("the model: %w", err)
		}
	}
	f.mu.Lock()
	servers := f.servers
	f.mu.Unlock()
	for _, s := range servers {
		body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"fake-agent","version":"0"}}}`
		header := http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json, text/event-stream"}}
		if err := post(s.URL, body, header); err != nil {
			return fmt.Errorf("tool %s: %w", s.Name, err)
		}
	}

	return nil
}

func post(target, body string, header http.Header) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader([]byte(body)))
	if err != nil {
		return err
	}
	req.Header = header
	resp, err := (&http.Client{Transport: &http.Transport{Proxy: nil}}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("answered %d", resp.StatusCode)
	}

	return nil
}
