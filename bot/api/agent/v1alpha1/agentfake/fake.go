// Package agentfake is the in-memory adapter of the agent interface, v1alpha1: the reference
// implementation the conformance suite runs against while the version is below v1. Its harness calls
// no model unless WithModel is given, when each task first makes one model call (MODEL-1), and no
// tool unless WithTools is given, when each task then initializes each of the session's MCP servers
// once, at its URL or at its socket's root (TOOL-1, TOOL-3). It answers
// a task with one message echoing its input and completes it, except a task whose input is HoldText,
// which it holds until the task is stopped.
package agentfake

import (
	"bytes"
	"context"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// HoldText is the input that keeps a task running until it is stopped.
const HoldText = "conformance: hold"

// BuiltinToolText is the input of a task that, where the adapter makes model or tool calls, uses one
// tool of the harness's own, as a toolCall and a toolResult event, before it ends.
const BuiltinToolText = "conformance: use a built-in tool"

// SubagentText is the input of a task that runs one subagent, Explore, which calls one tool and says
// a word of its own before it ends, as SUB-1's events, before the task ends.
const SubagentText = "conformance: run a subagent"

// SubagentSaid is what the subagent of SubagentText says, which is no part of the task's answer.
const SubagentSaid = "the subagent's own words"

// UsageText is the input of a task whose harness says how much of its account's five-hour limit is used
// (USE-1): UsagePercent.
const UsageText = "conformance: say the usage"

// Suggestion is what the harness suggests after the answer of a task that asks for a suggestion
// (SUGG-1).
const Suggestion = "run the tests"

// UsagePercent is what UsageText's harness says is used, in percent.
const UsagePercent = 42.0

// Harness is the name Info answers.
const Harness = "agentfake"

// Adapter is an http.Handler serving agent/v1alpha1 for one workspace.
type Adapter struct {
	token func() ([]byte, error)
	model *caller
	tools *caller

	mu      sync.Mutex
	session *session
	// conversations are the conversations a task named, which outlive a session (CONV-1).
	conversations map[string]bool
	// changed is closed and replaced whenever an event is added, waking every events read.
	changed chan struct{}
}

type session struct {
	id      string
	spec    v1alpha1.SessionSpec
	tasks   map[string]v1alpha1.TaskRequest
	running string
	events  []v1alpha1.Event
}

// caller is how the harness reaches the session's model or its tools: the workspace's files read by
// readFile, and the server reached by client.
type caller struct {
	readFile func(path string) ([]byte, error)
	client   *http.Client
}

// WithModel has each task first call the session's model once, at model.baseUrl's Messages path, with
// the key of model.keyFile, which readFile reads as the workspace holds it, read again for each call
// (MODEL-1), and client. A call that fails fails its task.
func (a *Adapter) WithModel(readFile func(path string) ([]byte, error), client *http.Client) *Adapter {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	a.model = &caller{readFile: readFile, client: client}
	return a
}

// WithTools has each task, after its model call where WithModel is given, initialize each of the
// session's MCP servers once, with the token of its tokenFile read now (TOOL-1), and verify it against
// its trustFile's roots alone where it gives one (TOOL-2); client is used otherwise. A call that fails
// fails its task.
func (a *Adapter) WithTools(readFile func(path string) ([]byte, error), client *http.Client) *Adapter {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	a.tools = &caller{readFile: readFile, client: client}
	return a
}

// initialize sends tool's server an MCP initialize request (TOOL-1).
func (m *caller) initialize(tool v1alpha1.Tool) error {
	token, err := m.readFile(tool.TokenFile)
	if err != nil {
		return err
	}
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",` +
		`"capabilities":{},"clientInfo":{"name":"agentfake","version":"0"}}}`)
	endpoint, client := tool.URL, (*http.Client)(nil)
	if tool.Socket != "" {
		// The server's endpoint is the socket's root (TOOL-3); the URL's host names nothing.
		endpoint, client = "http://socket/", socketClient(tool.Socket, m.client.Timeout)
	}
	request, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if client == nil {
		if client, err = m.clientFor(tool.TrustFile); err != nil {
			return err
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("tool %s answered %d", tool.Name, response.StatusCode)
	}
	return nil
}

// call makes a task's one model call (MODEL-1).
func (m *caller) call(spec v1alpha1.Model) error {
	key, err := m.readFile(spec.KeyFile)
	if err != nil {
		return err
	}
	body := []byte(`{"model":"agentfake","max_tokens":16,"messages":[{"role":"user","content":"Reply with the word ready."}]}`)
	request, err := http.NewRequest(http.MethodPost, strings.TrimRight(spec.BaseURL, "/")+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(key)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Anthropic-Version", "2023-06-01")
	response, err := m.client.Do(request)
	if err != nil {
		return err
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the model answered %d", response.StatusCode)
	}
	return nil
}

// clientFor is the client of a tool's call: one that trusts trustFile's roots alone where it is given,
// read now (TOOL-2), and m.client otherwise.
func (m *caller) clientFor(trustFile string) (*http.Client, error) {
	if trustFile == "" {
		return m.client, nil
	}
	trust, err := m.readFile(trustFile)
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(trust) {
		return nil, errors.New("the trust file holds no certificate")
	}
	return &http.Client{
		Timeout:   m.client.Timeout,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, DisableKeepAlives: true},
	}, nil
}

// socketClient reaches the Unix socket at path alone, whatever a request's URL names.
func socketClient(path string, timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", path)
		},
		DisableKeepAlives: true,
	}}
}

// New returns an Adapter that takes the bearer token token returns, read at each request as an
// adapter reads v1alpha1.TokenPath.
func New(token func() ([]byte, error)) *Adapter {
	return &Adapter{token: token, changed: make(chan struct{})}
}

// ServeHTTP serves one request.
func (a *Adapter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !a.authorized(r) {
		refuse(w, http.StatusUnauthorized, v1alpha1.CodeUnauthorized, "the request does not carry the workspace's token")
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, v1alpha1.PathPrefix), "/")
	if !strings.HasPrefix(r.URL.Path, v1alpha1.PathPrefix) {
		parts = nil
	}
	switch {
	case len(parts) == 1 && parts[0] == "info" && r.Method == http.MethodGet:
		answer(w, http.StatusOK, v1alpha1.Info{Harness: Harness, Version: "0", SpecRelease: v1alpha1.SpecRelease, Services: v1alpha1.ServiceNames, SeesLeft: true})
	case len(parts) == 2 && parts[0] == "sessions":
		a.serveSession(w, r, parts[1])
	case len(parts) == 3 && parts[0] == "sessions" && parts[2] == "tasks" && r.Method == http.MethodPost:
		a.postTask(w, r, parts[1])
	case len(parts) == 5 && parts[0] == "sessions" && parts[2] == "tasks" && parts[4] == "stop" && r.Method == http.MethodPost:
		a.stopTask(w, parts[1], parts[3])
	case len(parts) == 5 && parts[0] == "sessions" && parts[2] == "conversations" && parts[4] == "forget" && r.Method == http.MethodPost:
		a.forget(w, parts[1], parts[3])
	case len(parts) == 3 && parts[0] == "sessions" && parts[2] == "events" && r.Method == http.MethodGet:
		a.events(w, r, parts[1])
	default:
		refuse(w, http.StatusNotFound, v1alpha1.CodeNotFound, "no operation at "+r.Method+" "+r.URL.Path)
	}
}

func (a *Adapter) authorized(r *http.Request) bool {
	want, err := a.token()
	if err != nil || len(want) == 0 {
		return false
	}
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")

	return ok && subtle.ConstantTimeCompare([]byte(got), bytes.TrimSpace(want)) == 1
}

func (a *Adapter) serveSession(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodPut:
		var spec v1alpha1.SessionSpec
		if !decode(w, r, &spec) {
			return
		}
		if err := errors.Join(v1alpha1.CheckSession(id, spec), v1alpha1.CheckPresented(spec, v1alpha1.ServiceNames)); err != nil {
			refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, err.Error())
			return
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		switch {
		case a.session == nil:
			a.session = &session{id: id, spec: spec, tasks: map[string]v1alpha1.TaskRequest{}}
			answer(w, http.StatusCreated, a.session.answer())
		case a.session.id != id:
			refuse(w, http.StatusConflict, v1alpha1.CodeBusy, "session "+a.session.id+" lives")
		case !reflect.DeepEqual(a.session.spec, spec):
			refuse(w, http.StatusConflict, v1alpha1.CodeConflict, "session "+id+" holds another spec")
		default:
			answer(w, http.StatusOK, a.session.answer())
		}
	case http.MethodGet:
		a.mu.Lock()
		defer a.mu.Unlock()
		if s := a.find(w, id); s != nil {
			answer(w, http.StatusOK, s.answer())
		}
	case http.MethodDelete:
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.session != nil && a.session.id == id {
			a.session = nil
			a.wake()
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		refuse(w, http.StatusNotFound, v1alpha1.CodeNotFound, "no operation at "+r.Method+" "+r.URL.Path)
	}
}

func (a *Adapter) postTask(w http.ResponseWriter, r *http.Request, id string) {
	var task v1alpha1.TaskRequest
	if !decode(w, r, &task) {
		return
	}
	if err := task.Check(); err != nil {
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, err.Error())
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.find(w, id)
	if s == nil {
		return
	}
	if s.spec.Home == nil && task.Conversation != "" {
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, "a task names a conversation and the session has no home")
		return
	}
	if earlier, ok := s.tasks[task.ID]; ok {
		if !earlier.Same(task) {
			refuse(w, http.StatusConflict, v1alpha1.CodeConflict, "task "+task.ID+" holds another body")
			return
		}
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if s.running != "" {
		refuse(w, http.StatusConflict, v1alpha1.CodeBusy, "task "+s.running+" runs")
		return
	}
	// The environment is the running task's alone, never kept with the session's tasks (ENV-2).
	kept := task
	kept.Environment, kept.Earlier = nil, ""
	s.tasks[task.ID] = kept
	input := task.Input
	if c := task.Conversation; c != "" && !a.conversations[c] {
		input = task.Opening()
	}
	texts := make([]string, 0, len(input))
	for _, in := range input {
		texts = append(texts, in.Text)
	}
	text := strings.Join(texts, "\n")
	if c := task.Conversation; c != "" && !a.conversations[c] {
		if a.conversations == nil {
			a.conversations = map[string]bool{}
		}
		a.conversations[c] = true
		a.add(s, v1alpha1.Event{Task: task.ID, Type: v1alpha1.EventConversationStarted})
	}
	if (a.model != nil || a.tools != nil) && text != HoldText {
		// The task runs while its calls are made, outside the lock, as a harness's turn does.
		s.running = task.ID
		go a.work(s, task.ID, text, task.Suggest)
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if text == SubagentText {
		a.subagent(s, task.ID)
	}
	if text == UsageText {
		a.usage(s, task.ID)
	}
	a.add(s, v1alpha1.Event{Task: task.ID, Type: v1alpha1.EventMessage, Text: text})
	if text == HoldText {
		s.running = task.ID
	} else {
		a.completed(s, task.ID, task.Suggest)
	}
	w.WriteHeader(http.StatusAccepted)
}

// work makes task's model call and its tool calls, then ends the task, unless it was stopped or its
// session ended meanwhile.
func (a *Adapter) work(s *session, task, text string, suggest bool) {
	var err error
	if a.model != nil && !s.spec.Model.UserLogin {
		err = a.model.call(s.spec.Model)
	}
	for _, tool := range s.spec.Tools {
		if err == nil && a.tools != nil {
			err = a.tools.initialize(tool)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session != s || s.running != task {
		return
	}
	s.running = ""
	for _, tool := range s.spec.Tools {
		if err == nil && a.tools != nil {
			a.serverCall(s, task, tool.Name)
		}
	}
	if text == BuiltinToolText {
		a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventToolCall, Call: &v1alpha1.ToolCall{ID: "call-1", Name: "Bash"}})
		a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventToolResult, Result: &v1alpha1.ToolResult{ID: "call-1"}})
	}
	if text == SubagentText {
		a.subagent(s, task)
	}
	if text == UsageText {
		a.usage(s, task)
	}
	if err != nil {
		a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventTaskDone, Outcome: v1alpha1.OutcomeFailed, Reason: err.Error()})
		return
	}
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventMessage, Text: text})
	a.completed(s, task, suggest)
}

// completed ends task as completed, with the suggestion before it where it asked for one. a.mu is
// held.
func (a *Adapter) completed(s *session, task string, suggest bool) {
	if suggest {
		a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventSuggestion, Text: Suggestion})
	}
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventTaskDone, Outcome: v1alpha1.OutcomeCompleted})
}

// serverCall adds the events of a call of the server's tool echo to task (STEP-1). a.mu is held.
func (a *Adapter) serverCall(s *session, task, server string) {
	id := "call-" + server
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventToolCall, Call: &v1alpha1.ToolCall{ID: id, Tool: server, Name: "echo", Kind: v1alpha1.ToolKindOther, Server: true, Title: "Echo"}})
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventToolUpdate, Update: &v1alpha1.ToolUpdate{ID: id, Input: json.RawMessage(`{"text":"ready"}`)}})
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventToolResult, Result: &v1alpha1.ToolResult{ID: id, Output: "ready"}})
}

// subagent adds the events of SubagentText's subagent to task (SUB-1). a.mu is held.
func (a *Adapter) subagent(s *session, task string) {
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventToolCall, Call: &v1alpha1.ToolCall{ID: "call-sub", Name: "Task", Agent: "Explore"}})
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventToolCall, Call: &v1alpha1.ToolCall{ID: "call-grep", Name: "Grep"}, Parent: "call-sub"})
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventToolResult, Result: &v1alpha1.ToolResult{ID: "call-grep"}, Parent: "call-sub"})
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventMessage, Text: SubagentSaid, Parent: "call-sub"})
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventToolResult, Result: &v1alpha1.ToolResult{ID: "call-sub"}})
}

// usage adds the usage event of UsageText to task (USE-1). a.mu is held.
func (a *Adapter) usage(s *session, task string) {
	used := UsagePercent
	a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventUsage, Usage: &v1alpha1.Usage{
		Limits: []v1alpha1.UsageLimit{{Window: v1alpha1.UsageFiveHour, Percent: &used}},
	}})
}

// forget drops a conversation, so its next task starts it anew (CONV-3).
func (a *Adapter) forget(w http.ResponseWriter, id, conversation string) {
	if err := v1alpha1.CheckConversation(conversation); err != nil {
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, err.Error())
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.find(w, id)
	if s == nil {
		return
	}
	if s.running != "" {
		refuse(w, http.StatusConflict, v1alpha1.CodeBusy, "task "+s.running+" runs")
		return
	}
	delete(a.conversations, conversation)
	w.WriteHeader(http.StatusNoContent)
}

func (a *Adapter) stopTask(w http.ResponseWriter, id, task string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.find(w, id)
	if s == nil {
		return
	}
	if _, ok := s.tasks[task]; !ok {
		refuse(w, http.StatusNotFound, v1alpha1.CodeNotFound, "no task "+task)
		return
	}
	if s.running == task {
		s.running = ""
		a.add(s, v1alpha1.Event{Task: task, Type: v1alpha1.EventTaskDone, Outcome: v1alpha1.OutcomeStopped, Reason: "stopped by the caller"})
	}
	w.WriteHeader(http.StatusAccepted)
}

func (a *Adapter) events(w http.ResponseWriter, r *http.Request, id string) {
	after, wait, err := eventsQuery(r)
	if err != nil {
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, err.Error())
		return
	}
	deadline := time.After(time.Duration(wait) * time.Second)
	for {
		a.mu.Lock()
		s := a.find(w, id)
		if s == nil {
			a.mu.Unlock()
			return
		}
		page := v1alpha1.PageAfter(s.events, after)
		changed := a.changed
		a.mu.Unlock()
		if len(page.Events) > 0 || wait == 0 {
			answer(w, http.StatusOK, page)
			return
		}
		select {
		case <-changed:
		case <-deadline:
			wait = 0
		case <-r.Context().Done():
			return
		}
	}
}

func eventsQuery(r *http.Request) (after uint64, wait int, err error) {
	q := r.URL.Query()
	wait = v1alpha1.MaxWait
	if v := q.Get("after"); v != "" {
		if after, err = strconv.ParseUint(v, 10, 64); err != nil {
			return 0, 0, fmt.Errorf("after %q is not a sequence number", v)
		}
	}
	if v := q.Get("wait"); v != "" {
		if wait, err = strconv.Atoi(v); err != nil || wait < 0 || wait > v1alpha1.MaxWait {
			return 0, 0, fmt.Errorf("wait %q is not 0 to %d", v, v1alpha1.MaxWait)
		}
	}

	return after, wait, nil
}

// find returns the session id, or answers 404 and returns nil. The caller holds a.mu.
func (a *Adapter) find(w http.ResponseWriter, id string) *session {
	if a.session == nil || a.session.id != id {
		refuse(w, http.StatusNotFound, v1alpha1.CodeNotFound, "no session "+id)
		return nil
	}

	return a.session
}

// add numbers e and appends it to s's events. The caller holds a.mu.
func (a *Adapter) add(s *session, e v1alpha1.Event) {
	for _, e := range v1alpha1.Fit(e) {
		e.Seq = uint64(len(s.events)) + 1
		s.events = append(s.events, e)
	}
	a.wake()
}

func (a *Adapter) wake() {
	close(a.changed)
	a.changed = make(chan struct{})
}

func (s *session) answer() v1alpha1.Session {
	state := v1alpha1.SessionIdle
	if s.running != "" {
		state = v1alpha1.SessionWorking
	}

	return v1alpha1.Session{ID: s.id, Spec: s.spec, State: state, Task: s.running, ResultDirs: []string{"/workspace/.results"}}
}

// decode reads the body into v, refusing a member v does not name, or answers 400 and reports
// false.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	err := d.Decode(v)
	if err == nil && d.More() {
		err = errors.New("more than one JSON value")
	}
	if err != nil {
		refuse(w, http.StatusBadRequest, v1alpha1.CodeInvalid, "the body: "+err.Error())
		return false
	}

	return true
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(body)
}

func refuse(w http.ResponseWriter, status int, code v1alpha1.Code, message string) {
	answer(w, status, v1alpha1.ErrorBody{Error: code, Message: message})
}
