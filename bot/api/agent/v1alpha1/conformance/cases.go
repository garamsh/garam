package conformance

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/mcpfake"
)

// Cases returns every case of the suite.
func Cases() []Case {
	return []Case{
		{Requirement: "AUTH-1", Name: "a request without the workspace's token is refused", run: unauthorized},
		{Requirement: "INFO-1", Name: "info names the harness and the release", run: info},
		{Requirement: "WIRE-1", Name: "a body member the adapter does not know is refused", run: unknownMember},
		{Requirement: "SES-1", Name: "a session is idempotent by identifier and one lives at a time", run: sessionIdempotent},
		{Requirement: "SES-1", Name: "a spec that breaks a rule is refused", run: sessionInvalid},
		{Requirement: "SES-2", Name: "a session answers its spec and state", run: sessionRead},
		{Requirement: "SES-3", Name: "delete is idempotent and frees the adapter", run: sessionDelete},
		{Requirement: "TASK-1", Name: "a task is idempotent by identifier and one runs at a time", run: taskIdempotent},
		{Requirement: "TASK-2", Name: "a stopped task ends stopped", run: taskStop},
		{Requirement: "EVT-1", Name: "events are numbered from 1 and read after a sequence number", run: eventsNumbered},
		{Requirement: "EVT-1", Name: "an events read holds until an event is added", run: eventsHold},
		{Requirement: "EVT-2", Name: "a task's last event is its one taskDone", run: taskDoneLast},
		{Requirement: "MEM-1", Name: "the harness's answer is a message event", run: answered},
		{Requirement: "SUGG-1", Name: "a task that did not ask for a suggestion is given none, and a suggestion comes before the task's end", run: suggested},
		{Requirement: "MODEL-1", Name: "model requests go to the egress gateway with the key file's placeholder", run: modelCalls},
		{
			Requirement: "TOOL-1", Name: "the harness reaches only the session's MCP servers, with their token files' tokens",
			run: toolCalls,
		},
		{Requirement: "EVT-3", Name: "an events answer is bounded and read on from", run: eventsBounded},
		{Requirement: "STEP-1", Name: "a call of a tool server says so, and an update is of a call that runs", run: serverCalls},
		{
			Requirement: "TOOL-2", Name: "tool requests verify each server against its trust file's roots alone, read again when it changes",
			run: toolTrust,
		},
		{
			Requirement: "TOOL-3", Name: "the harness reaches a tool named by its socket at the socket's root, with its token file's token",
			run: socketToolCalls,
		},
		{Requirement: "SVC-2", Name: "a session names only services info presents", run: servicesPresented},
		{Requirement: "ENV-1", Name: "a task whose environment breaks a rule is refused naming no value", run: environmentRefused},
		{Requirement: "ENV-1", Name: "a task given again with another environment is the same task", run: environmentSameTask},
		{Requirement: "WMODEL-1", Name: "a task whose model is malformed is refused", run: taskModelRefused},
		{Requirement: "CONV-1", Name: "a task that names a conversation is refused without a home, and one whose name is malformed is refused", run: conversationRefused},
		{Requirement: "CONV-3", Name: "forgetting a conversation the workspace does not hold answers 204, and 409 while a task runs", run: conversationForgotten},
		{Requirement: "ORIGIN-1", Name: "a task whose origins break a rule is refused", run: originsRefused},
		{Requirement: "ORIGIN-1", Name: "a task of material beside one instruction is taken, and given again with another origin is the same task", run: originsTaken},
		{Requirement: "ENV-2", Name: "no answer or event holds a value of a task's environment", run: environmentKept},
	}
}

// envValue is the value the ENV cases give, which no answer or event may hold.
const envValue = "conformance-env-value-5d1c"

func environmentRefused(t *testing.T, s *Subject) {
	s.session(t, "envrefused")
	cases := map[string]map[string]string{
		"a name starting with a digit": {"1KEY": envValue},
		"a name with a dash":           {"API-KEY": envValue},
		"a reserved name":              {"ANTHROPIC_API_KEY": envValue},
		"a proxy name":                 {"https_proxy": envValue},
		"a value holding a NUL":        {"KEY": envValue + "\x00"},
		"more bytes than the bound":    {"KEY": envValue + strings.Repeat("x", v1alpha1.MaxEnvironmentBytes)},
	}
	many := map[string]string{}
	for i := range v1alpha1.MaxEnvironmentVariables + 1 {
		many[fmt.Sprintf("KEY_%d", i)] = envValue
	}
	cases["more variables than the bound"] = many
	for name, env := range cases {
		body := s.request("bad", "Reply with the word ready.")
		body.Environment = env
		r := s.call(t, http.MethodPost, "sessions/envrefused/tasks", body)
		r.want(t, "POST a task with "+name, http.StatusBadRequest, v1alpha1.CodeInvalid)
		if strings.Contains(string(r.body), envValue) {
			t.Fatalf("the refusal of a task with %s holds the value: %s", name, r.body)
		}
	}
}

// origins skips an adapter of a release before 0.24.0, which takes no origin.
func origins(t *testing.T, s *Subject, session string) {
	t.Helper()
	var info v1alpha1.Info
	s.call(t, http.MethodGet, "info", nil).decode(t, "GET info", &info)
	if before(info.SpecRelease, 0, 24) {
		t.Skipf("the adapter is of release %s, which takes no origin", info.SpecRelease)
	}
	s.session(t, session)
}

func originsRefused(t *testing.T, s *Subject) {
	origins(t, s, "originrefused")
	input := func(origin v1alpha1.Origin) v1alpha1.Input {
		return v1alpha1.Input{Text: "Reply with the word ready.", Origin: origin}
	}
	for name, inputs := range map[string][]v1alpha1.Input{
		"two that speak":             {input(v1alpha1.OriginPerson), input(v1alpha1.OriginController)},
		"none that speaks":           {input(v1alpha1.OriginMaterial)},
		"an origin of no release":    {input("system")},
		"one named and one not":      {input(v1alpha1.OriginPerson), input("")},
		"material and one not named": {input(v1alpha1.OriginMaterial), input("")},
	} {
		body := v1alpha1.TaskRequest{ID: "bad", Input: inputs}
		s.call(t, http.MethodPost, "sessions/originrefused/tasks", body).want(t, "POST a task of "+name, http.StatusBadRequest, v1alpha1.CodeInvalid)
	}
}

func originsTaken(t *testing.T, s *Subject) {
	origins(t, s, "origintaken")
	body := v1alpha1.TaskRequest{ID: "one", Input: []v1alpha1.Input{
		{Text: "Reply with the word waiting.", From: "somebody", Origin: v1alpha1.OriginMaterial},
		{Text: "Reply with the word ready.", Origin: v1alpha1.OriginController},
	}}
	s.call(t, http.MethodPost, "sessions/origintaken/tasks", body).want(t, "POST task one", http.StatusAccepted, "")
	body.Input[1].Origin = v1alpha1.OriginPerson
	s.call(t, http.MethodPost, "sessions/origintaken/tasks", body).want(t, "POST task one with another origin", http.StatusAccepted, "")
	read := s.until(t, "origintaken", 0, doneOf("one"))
	if n := count(read, doneOf("one")); n != 1 {
		t.Fatalf("task one, posted twice, ended %d times, want once", n)
	}
}

func taskModelRefused(t *testing.T, s *Subject) {
	s.session(t, "modelrefused")
	for _, model := range []string{"claude haiku", "-claude", strings.Repeat("m", 129)} {
		body := s.request("bad", "Reply with the word ready.")
		body.Model = model
		s.call(t, http.MethodPost, "sessions/modelrefused/tasks", body).want(t, "POST a task with the model "+model, http.StatusBadRequest, v1alpha1.CodeInvalid)
	}
}

func conversationRefused(t *testing.T, s *Subject) {
	s.session(t, "convrefused")
	for _, name := range []string{"conformance-conversation-1", "short", "../../../../etc/passwd", strings.Repeat("c", 129)} {
		body := s.request("bad", "Reply with the word ready.")
		body.Conversation = name
		s.call(t, http.MethodPost, "sessions/convrefused/tasks", body).want(t, "POST a task of the conversation "+name, http.StatusBadRequest, v1alpha1.CodeInvalid)
	}
	body := s.request("bad", "Reply with the word ready.")
	body.Earlier = "The word was plum."
	s.call(t, http.MethodPost, "sessions/convrefused/tasks", body).want(t, "POST a task with earlier and no conversation", http.StatusBadRequest, v1alpha1.CodeInvalid)
}

func conversationForgotten(t *testing.T, s *Subject) {
	s.session(t, "convforget")
	const forget = "sessions/convforget/conversations/conformance-conversation-1/forget"
	s.call(t, http.MethodPost, forget, nil).want(t, "forget", http.StatusNoContent, "")
	s.task(t, "convforget", "hold", HoldInput)
	s.call(t, http.MethodPost, forget, nil).want(t, "forget while a task runs", http.StatusConflict, v1alpha1.CodeBusy)
	s.call(t, http.MethodPost, "sessions/convforget/tasks/hold/stop", nil).want(t, "stop hold", http.StatusAccepted, "")
	s.until(t, "convforget", 0, doneOf("hold"))
	s.call(t, http.MethodPost, "sessions/convforget/conversations/short/forget", nil).want(t, "forget a malformed name", http.StatusBadRequest, v1alpha1.CodeInvalid)
}

func environmentSameTask(t *testing.T, s *Subject) {
	s.session(t, "envsame")
	body := s.request("one", "Reply with the word ready.")
	body.Environment = map[string]string{"CONFORMANCE_KEY": envValue}
	s.call(t, http.MethodPost, "sessions/envsame/tasks", body).want(t, "POST task one with an environment", http.StatusAccepted, "")
	body.Environment = nil
	s.call(t, http.MethodPost, "sessions/envsame/tasks", body).want(t, "POST task one again with none", http.StatusAccepted, "")
	read := s.until(t, "envsame", 0, doneOf("one"))
	if n := count(read, doneOf("one")); n != 1 {
		t.Fatalf("task one, posted twice, ended %d times, want once", n)
	}
}

func environmentKept(t *testing.T, s *Subject) {
	s.session(t, "envkept")
	body := s.request("one", "Reply with the word ready.")
	body.Environment = map[string]string{"CONFORMANCE_KEY": envValue}
	r := s.call(t, http.MethodPost, "sessions/envkept/tasks", body)
	r.want(t, "POST task one with an environment", http.StatusAccepted, "")
	read := s.until(t, "envkept", 0, doneOf("one"))
	answers := [][]byte{r.body, s.call(t, http.MethodGet, "sessions/envkept", nil).body,
		s.call(t, http.MethodGet, "sessions/envkept/events?wait=0", nil).body}
	for _, e := range read {
		raw, _ := json.Marshal(e)
		answers = append(answers, raw)
	}
	for _, answer := range answers {
		if strings.Contains(string(answer), envValue) {
			t.Fatalf("an answer or event holds a value of the task's environment: %s", answer)
		}
	}
}

func servicesPresented(t *testing.T, s *Subject) {
	t.Cleanup(func() { _, _ = s.send(context.Background(), s.Token, http.MethodDelete, "sessions/services", nil) })
	var i v1alpha1.Info
	r := s.call(t, http.MethodGet, "info", nil)
	r.want(t, "GET info", http.StatusOK, "")
	r.decode(t, "GET info", &i)
	spec := s.spec("services")
	spec.Services = []v1alpha1.Service{{Name: v1alpha1.ServiceCodehub, URL: "https://codehub.conformance.invalid", Placeholder: "{sandbox-route:codehub}"}}
	if slices.Contains(i.Services, v1alpha1.ServiceCodehub) {
		s.call(t, http.MethodPut, "sessions/services", spec).want(t, "PUT codehub, which info presents", http.StatusCreated, "")
		return
	}
	s.call(t, http.MethodPut, "sessions/services", spec).want(t, "PUT codehub, which info does not present", http.StatusBadRequest, v1alpha1.CodeInvalid)
	s.call(t, http.MethodPut, "sessions/services", s.spec("services")).want(t, "PUT no service", http.StatusCreated, "") // control
}

// modelCalls runs two tasks, the key file rewritten between them with the placeholder of another
// workspace, so a harness that read the file once and kept its key is told apart from one that reads it
// for each request.
func modelCalls(t *testing.T, s *Subject) {
	if s.Listener == nil || s.WriteModelKey == nil {
		t.Skip("the subject gives no recording LLM listener, or no way to write the model key file")
	}
	refused := s.Listener.Refused()
	s.session(t, "model")
	for i, workspace := range []string{"conformance-model", "conformance-model-rewritten"} {
		if err := s.WriteModelKey(s.Listener.Bind(workspace)); err != nil {
			t.Fatal(err)
		}
		before := len(s.Listener.Requests())
		task := fmt.Sprintf("model-%d", i)
		s.task(t, "model", task, "Reply with the word ready.")
		s.until(t, "model", 0, doneOf(task))
		calls := s.Listener.Requests()[before:]
		if len(calls) == 0 {
			t.Fatalf("task %s made no model request to the listener", task)
		}
		for _, c := range calls {
			if c.Workspace != workspace {
				t.Fatalf("a model request of task %s carried the placeholder of %s, want the key file's, of %s", task, c.Workspace, workspace)
			}
		}
	}
	if n := s.Listener.Refused() - refused; n > 0 {
		t.Fatalf("the listener refused %d model requests: the harness sent another credential", n)
	}
}

// toolCalls runs two tasks, every tool's token file rewritten between them, and checks each request
// the stub took: it reached one of the session's servers, with that server's token as its file held it.
func toolCalls(t *testing.T, s *Subject) {
	if s.Tools == nil || s.WriteToolToken == nil || len(s.Session.Tools) == 0 {
		t.Skip("the subject gives no MCP server stub, no way to write a tool's token file, or no tool")
	}
	paths := map[string]string{}
	for _, tool := range s.Session.Tools {
		u, err := url.Parse(tool.URL)
		if err != nil {
			t.Fatal(err)
		}
		paths[u.Path] = tool.Name
	}
	s.session(t, "tools")
	for round := range 2 {
		tokens := map[string]string{}
		for _, tool := range s.Session.Tools {
			tokens[tool.Name] = fmt.Sprintf("conformance-%s-%d-%s", tool.Name, round, rand.Text())
			if err := s.WriteToolToken(tool.Name, tokens[tool.Name]); err != nil {
				t.Fatal(err)
			}
		}
		before := len(s.Tools.Requests())
		task := fmt.Sprintf("tools-%d", round)
		s.task(t, "tools", task, "Call the echo tool of each MCP server you have, with the text ready.")
		s.until(t, "tools", 0, doneOf(task))
		reached := map[string]bool{}
		for _, c := range s.Tools.Requests()[before:] {
			name, ok := paths[c.Path]
			if !ok {
				t.Fatalf("task %s reached %s, which is no server of the session", task, c.Path)
			}
			if c.Token != tokens[name] {
				t.Fatalf("a request of task %s to %s carried another token than its token file held", task, name)
			}
			reached[name] = true
		}
		for _, tool := range s.Session.Tools {
			if !reached[tool.Name] {
				t.Fatalf("task %s made no request to %s", task, tool.Name)
			}
		}
	}
}

// eventsBounded gives a task a long input and reads every page of its events: each is within the
// bound, and each goes on from the one before (EVT-3).
func eventsBounded(t *testing.T, s *Subject) {
	var info v1alpha1.Info
	r := s.call(t, http.MethodGet, "info", nil)
	r.want(t, "GET info", http.StatusOK, "")
	r.decode(t, "GET info", &info)
	if before(info.SpecRelease, 0, 17) {
		t.Skipf("the adapter is of release %s, which does not bound an answer", info.SpecRelease)
	}
	s.session(t, "bounded")
	s.task(t, "bounded", "long", "Repeat this text back to me, all of it: "+strings.Repeat("ready <&> ", 8<<10))
	deadline := time.Now().Add(s.Timeout)
	for after := uint64(0); time.Now().Before(deadline); {
		var page v1alpha1.EventPage
		read := s.call(t, http.MethodGet, fmt.Sprintf("sessions/bounded/events?after=%d&wait=5", after), nil)
		read.decode(t, "GET events", &page)
		if len(read.body) > v1alpha1.MaxEventPage {
			t.Fatalf("an events answer of %d bytes, want at most %d", len(read.body), v1alpha1.MaxEventPage)
		}
		for _, e := range page.Events {
			if e.Seq != after+1 {
				t.Fatalf("event %d follows event %d", e.Seq, after)
			}
			after = e.Seq
			if doneOf("long")(e) {
				return
			}
		}
	}
	t.Fatalf("the task did not end within %s", s.Timeout)
}

// serverCalls runs a task that calls the session's tools and checks what its events say of the calls
// (STEP-1). What a harness calls is its own, so a server's mark is asked for only where the stub took
// a call.
func serverCalls(t *testing.T, s *Subject) {
	if s.Tools == nil || s.WriteToolToken == nil || len(s.Session.Tools) == 0 {
		t.Skip("the subject gives no MCP server stub, no way to write a tool's token file, or no tool")
	}
	var info v1alpha1.Info
	r := s.call(t, http.MethodGet, "info", nil)
	r.want(t, "GET info", http.StatusOK, "")
	r.decode(t, "GET info", &info)
	if before(info.SpecRelease, 0, 16) {
		t.Skipf("the adapter is of release %s, which says nothing of what a call does", info.SpecRelease)
	}
	for _, tool := range s.Session.Tools {
		if err := s.WriteToolToken(tool.Name, "conformance-"+tool.Name+"-"+rand.Text()); err != nil {
			t.Fatal(err)
		}
	}
	s.session(t, "steps")
	taken := len(s.Tools.Requests())
	s.task(t, "steps", "steps-1", "Call the echo tool of each MCP server you have, with the text ready.")
	events := s.until(t, "steps", 0, doneOf("steps-1"))
	called := slices.ContainsFunc(s.Tools.Requests()[taken:], func(r mcpfake.Request) bool { return r.Method == "tools/call" })
	running, marked := map[string]bool{}, false
	for _, e := range events {
		switch e.Type {
		case v1alpha1.EventToolCall:
			running[e.Call.ID] = true
			if e.Call.Server {
				marked = true
				if e.Call.Kind != "" && e.Call.Kind != v1alpha1.ToolKindOther {
					t.Fatalf("the call %+v of a tool server is of the kind %q, want other", *e.Call, e.Call.Kind)
				}
			}
		case v1alpha1.EventToolUpdate:
			if e.Update == nil || !running[e.Update.ID] {
				t.Fatalf("the update %+v is of no call that runs", e.Update)
			}
		case v1alpha1.EventToolResult:
			if !running[e.Result.ID] {
				t.Fatalf("the result %+v is of no call that runs", *e.Result)
			}
			delete(running, e.Result.ID)
		}
	}
	if called && !marked {
		t.Fatalf("a tool server took a call and no toolCall says server; read %+v", events)
	}
}

// before reports whether release, major.minor.patch, is earlier than major.minor. One that cannot be
// read is earlier than every release.
func before(release string, major, minor int) bool {
	var a, b int
	if _, err := fmt.Sscanf(release, "%d.%d.", &a, &b); err != nil {
		return true
	}

	return a < major || a == major && b < minor
}

// socketToolCalls runs two tasks in a session whose one tool is named by its socket, with its token
// file rewritten between them, and asserts each request the socket's stub took was at its root with
// the token its file held then.
func socketToolCalls(t *testing.T, s *Subject) {
	tool := s.SocketTool
	if tool.Socket == "" || s.SocketServer == nil || s.WriteToolToken == nil {
		t.Skip("the subject gives no tool named by its socket, no MCP server stub at it, or no way to write a tool's token file")
	}
	session := s.Session
	session.Tools = []v1alpha1.Tool{tool}
	session.Bot.Name = "conformance-sockettool"
	t.Cleanup(func() { _, _ = s.send(context.Background(), s.Token, http.MethodDelete, "sessions/sockettool", nil) })
	s.call(t, http.MethodPut, "sessions/sockettool", session).want(t, "PUT the session", http.StatusCreated, "")
	for round := range 2 {
		token := fmt.Sprintf("conformance-%s-%d-%s", tool.Name, round, rand.Text())
		if err := s.WriteToolToken(tool.Name, token); err != nil {
			t.Fatal(err)
		}
		before := len(s.SocketServer.Requests())
		task := fmt.Sprintf("socket-%d", round)
		s.task(t, "sockettool", task, "Call the echo tool of each MCP server you have, with the text ready.")
		s.until(t, "sockettool", 0, doneOf(task))
		taken := s.SocketServer.Requests()[before:]
		if len(taken) == 0 {
			t.Fatalf("task %s made no request to the tool at its socket", task)
		}
		for _, c := range taken {
			if c.Path != "/" {
				t.Fatalf("task %s reached %s at the socket, not its root", task, c.Path)
			}
			if c.Token != token {
				t.Fatalf("a request of task %s to the socket carried another token than its token file held", task)
			}
		}
	}
}

// toolTrust runs two tasks: the first with every tool's trust file holding a root the stub's
// certificate does not chain to, so no request of it may reach the stub, and the second with the
// files rewritten to the stub's root, so a harness that read a file once, or trusts the system's roots
// as well, is told apart from one that trusts the file alone and reads it again.
func toolTrust(t *testing.T, s *Subject) {
	if s.Tools == nil || s.WriteToolToken == nil || s.WriteToolTrust == nil || len(s.ToolTrust) == 0 ||
		len(s.Session.Tools) == 0 || slices.ContainsFunc(s.Session.Tools, func(tool v1alpha1.Tool) bool { return tool.TrustFile == "" }) {
		t.Skip("the subject gives no MCP server stub over TLS with its root, no way to write a trust file, or a tool with none")
	}
	write := func(roots []byte) {
		for _, tool := range s.Session.Tools {
			if err := s.WriteToolTrust(tool.Name, roots); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Cleanup(func() {
		for _, tool := range s.Session.Tools {
			_ = s.WriteToolTrust(tool.Name, s.ToolTrust)
		}
	})
	for _, tool := range s.Session.Tools {
		if err := s.WriteToolToken(tool.Name, "conformance-"+tool.Name+"-"+rand.Text()); err != nil {
			t.Fatal(err)
		}
	}
	write(otherRoot(t))
	s.session(t, "tooltrust")
	before := len(s.Tools.Requests())
	s.task(t, "tooltrust", "untrusted", "Call the echo tool of each MCP server you have, with the text ready.")
	s.until(t, "tooltrust", 0, doneOf("untrusted"))
	if n := len(s.Tools.Requests()) - before; n > 0 {
		t.Fatalf("%d tool requests reached a server whose root its trust file does not hold", n)
	}
	write(s.ToolTrust)
	s.task(t, "tooltrust", "trusted", "Call the echo tool of each MCP server you have, with the text ready.")
	s.until(t, "tooltrust", 0, doneOf("trusted"))
	if len(s.Tools.Requests()) == before {
		t.Fatal("no tool request reached a server once its trust file held its root: the file was not read again")
	}
}

// otherRoot is a self-signed root no server's certificate chains to.
func otherRoot(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "conformance: a root of no server"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func unauthorized(t *testing.T, s *Subject) {
	s.callAs(t, "", http.MethodGet, "info", nil).want(t, "GET info without a token", http.StatusUnauthorized, v1alpha1.CodeUnauthorized)
	s.callAs(t, s.Token+"x", http.MethodGet, "info", nil).want(t, "GET info with another token", http.StatusUnauthorized, v1alpha1.CodeUnauthorized)
	s.call(t, http.MethodGet, "info", nil).want(t, "GET info with the token", http.StatusOK, "") // control
}

func info(t *testing.T, s *Subject) {
	var i v1alpha1.Info
	r := s.call(t, http.MethodGet, "info", nil)
	r.want(t, "GET info", http.StatusOK, "")
	r.decode(t, "GET info", &i)
	if i.Harness == "" || i.SpecRelease == "" {
		t.Fatalf("info %+v names no harness or no release", i)
	}
}

func unknownMember(t *testing.T, s *Subject) {
	t.Cleanup(func() { _, _ = s.send(context.Background(), s.Token, http.MethodDelete, "sessions/wire", nil) })
	raw, err := json.Marshal(s.spec("wire"))
	if err != nil {
		t.Fatalf("marshal the spec: %v", err)
	}
	extra := json.RawMessage(strings.Replace(string(raw), "{", `{"conformanceUnknown":true,`, 1))
	s.call(t, http.MethodPut, "sessions/wire", extra).want(t, "PUT with an unknown member", http.StatusBadRequest, v1alpha1.CodeInvalid)
	s.call(t, http.MethodPut, "sessions/wire", json.RawMessage(raw)).want(t, "PUT without it", http.StatusCreated, "") // control
}

func sessionIdempotent(t *testing.T, s *Subject) {
	s.session(t, "ses")
	s.call(t, http.MethodPut, "sessions/ses", s.spec("ses")).want(t, "PUT again", http.StatusOK, "")
	other := s.spec("ses")
	other.Instructions += " Another instruction."
	s.call(t, http.MethodPut, "sessions/ses", other).want(t, "PUT another spec", http.StatusConflict, v1alpha1.CodeConflict)
	s.call(t, http.MethodPut, "sessions/second", s.spec("second")).want(t, "PUT a second session", http.StatusConflict, v1alpha1.CodeBusy)
}

func sessionInvalid(t *testing.T, s *Subject) {
	t.Cleanup(func() { _, _ = s.send(context.Background(), s.Token, http.MethodDelete, "sessions/invalid", nil) })
	spec := s.spec("invalid")
	spec.Model.KeyFile = "relative/key"
	s.call(t, http.MethodPut, "sessions/invalid", spec).want(t, "PUT a relative key file", http.StatusBadRequest, v1alpha1.CodeInvalid)
	both := s.spec("invalid")
	both.Model.UserLogin = true
	s.call(t, http.MethodPut, "sessions/invalid", both).want(t, "PUT the user's login with the gateway", http.StatusBadRequest, v1alpha1.CodeInvalid)
	s.call(t, http.MethodPut, "sessions/invalid", s.spec("invalid")).want(t, "PUT the spec as given", http.StatusCreated, "") // control
}

func sessionRead(t *testing.T, s *Subject) {
	s.call(t, http.MethodGet, "sessions/read", nil).want(t, "GET before PUT", http.StatusNotFound, v1alpha1.CodeNotFound)
	s.session(t, "read")
	var got v1alpha1.Session
	r := s.call(t, http.MethodGet, "sessions/read", nil)
	r.want(t, "GET", http.StatusOK, "")
	r.decode(t, "GET", &got)
	for _, dir := range got.ResultDirs {
		if !path.IsAbs(dir) || path.Clean(dir) != dir {
			t.Fatalf("the session's result directory %q is not an absolute, clean path (STEP-2)", dir)
		}
	}
	if got.ID != "read" || got.Spec.Bot.Name != s.spec("read").Bot.Name || got.State != v1alpha1.SessionIdle {
		t.Fatalf("session %+v, want read, its spec and idle", got)
	}
}

func sessionDelete(t *testing.T, s *Subject) {
	s.session(t, "gone")
	s.call(t, http.MethodDelete, "sessions/gone", nil).want(t, "DELETE", http.StatusNoContent, "")
	s.call(t, http.MethodDelete, "sessions/gone", nil).want(t, "DELETE again", http.StatusNoContent, "")
	s.call(t, http.MethodGet, "sessions/gone", nil).want(t, "GET after DELETE", http.StatusNotFound, v1alpha1.CodeNotFound)
	s.session(t, "after")
}

func taskIdempotent(t *testing.T, s *Subject) {
	s.session(t, "tasks")
	s.task(t, "tasks", "one", "Reply with the word ready.")
	s.task(t, "tasks", "one", "Reply with the word ready.")
	s.call(t, http.MethodPost, "sessions/tasks/tasks", s.request("one", "Another input.")).
		want(t, "POST task one with another body", http.StatusConflict, v1alpha1.CodeConflict)
	read := s.until(t, "tasks", 0, doneOf("one"))
	s.task(t, "tasks", "hold", HoldInput)
	s.call(t, http.MethodPost, "sessions/tasks/tasks", s.request("two", "Reply with the word ready.")).
		want(t, "POST task two while hold runs", http.StatusConflict, v1alpha1.CodeBusy)
	s.call(t, http.MethodPost, "sessions/tasks/tasks/hold/stop", nil).want(t, "stop hold", http.StatusAccepted, "")
	read = append(read, s.until(t, "tasks", read[len(read)-1].Seq, doneOf("hold"))...)
	if n := count(read, doneOf("one")); n != 1 {
		t.Fatalf("task one, posted twice, ended %d times, want once", n)
	}
}

func taskStop(t *testing.T, s *Subject) {
	s.session(t, "stop")
	s.call(t, http.MethodPost, "sessions/stop/tasks/absent/stop", nil).want(t, "stop an unknown task", http.StatusNotFound, v1alpha1.CodeNotFound)
	s.task(t, "stop", "hold", HoldInput)
	s.call(t, http.MethodPost, "sessions/stop/tasks/hold/stop", nil).want(t, "stop hold", http.StatusAccepted, "")
	read := s.until(t, "stop", 0, doneOf("hold"))
	if last := read[len(read)-1]; last.Outcome != v1alpha1.OutcomeStopped {
		t.Fatalf("hold ended %q, want %q", last.Outcome, v1alpha1.OutcomeStopped)
	}
	// What the task started may take a moment to end (LEFT-1).
	var got v1alpha1.Session
	for deadline := time.Now().Add(s.Timeout); ; time.Sleep(20 * time.Millisecond) {
		s.call(t, http.MethodGet, "sessions/stop", nil).decode(t, "GET", &got)
		if got.State != v1alpha1.SessionEnding || time.Now().After(deadline) {
			break
		}
	}
	if got.State != v1alpha1.SessionIdle {
		t.Fatalf("the session after a stopped task is %q, want idle", got.State)
	}
}

func eventsNumbered(t *testing.T, s *Subject) {
	s.session(t, "seq")
	s.task(t, "seq", "one", "Reply with the word ready.")
	read := s.until(t, "seq", 0, doneOf("one"))
	for i, e := range read {
		if e.Seq != uint64(i)+1 {
			t.Fatalf("event %d has seq %d, want %d", i, e.Seq, i+1)
		}
	}
	var page v1alpha1.EventPage
	s.call(t, http.MethodGet, "sessions/seq/events?after=1&wait=0", nil).decode(t, "GET events after 1", &page)
	if len(page.Events) != len(read)-1 || (len(page.Events) > 0 && page.Events[0].Seq != 2) {
		t.Fatalf("events after 1: %+v, want the %d events from seq 2", page.Events, len(read)-1)
	}
	s.call(t, http.MethodGet, "sessions/seq/events?wait=51", nil).want(t, "GET events waiting 51", http.StatusBadRequest, v1alpha1.CodeInvalid)
}

func eventsHold(t *testing.T, s *Subject) {
	s.session(t, "hold")
	var page v1alpha1.EventPage
	s.call(t, http.MethodGet, "sessions/hold/events?wait=0", nil).decode(t, "GET events at once", &page)
	if len(page.Events) != 0 || page.Next != 0 {
		t.Fatalf("a new session's events: %+v, want none and next 0", page)
	}
	type result struct {
		page v1alpha1.EventPage
		at   time.Time
	}
	got := make(chan result, 1)
	go func() {
		var p v1alpha1.EventPage
		r, err := s.send(t.Context(), s.Token, http.MethodGet, "sessions/hold/events?after=0&wait=30", nil)
		if err == nil {
			err = json.Unmarshal(r.body, &p)
		}
		if err != nil {
			t.Errorf("GET events waiting: %v", err)
		}
		got <- result{p, time.Now()}
	}()
	time.Sleep(500 * time.Millisecond)
	posted := time.Now()
	s.task(t, "hold", "one", "Reply with the word ready.")
	r := <-got
	if len(r.page.Events) == 0 {
		t.Fatalf("the held read answered no event")
	}
	if r.at.Before(posted) {
		t.Fatalf("the held read answered before the task was posted")
	}
	if r.at.Sub(posted) > 25*time.Second {
		t.Fatalf("the held read answered %s after the task, not when its event was added", r.at.Sub(posted))
	}
}

func taskDoneLast(t *testing.T, s *Subject) {
	s.session(t, "done")
	s.task(t, "done", "one", "Reply with the word ready.")
	read := s.until(t, "done", 0, doneOf("one"))
	s.task(t, "done", "two", "Reply with the word ready.")
	read = append(read, s.until(t, "done", read[len(read)-1].Seq, doneOf("two"))...)
	for _, id := range []string{"one", "two"} {
		ended := false
		for _, e := range read {
			if e.Task != id {
				continue
			}
			if ended {
				t.Fatalf("task %s has event %+v after its taskDone", id, e)
			}
			ended = e.Type == v1alpha1.EventTaskDone
		}
		if n := count(read, doneOf(id)); n != 1 {
			t.Fatalf("task %s ended %d times, want once", id, n)
		}
	}
}

func answered(t *testing.T, s *Subject) {
	s.session(t, "answer")
	s.task(t, "answer", "one", "Reply with the word ready.")
	read := s.until(t, "answer", 0, doneOf("one"))
	if count(read, func(e v1alpha1.Event) bool { return e.Task == "one" && e.Type == v1alpha1.EventMessage && e.Text != "" }) == 0 {
		t.Fatalf("task one's events %+v carry no message", read)
	}
}

func suggested(t *testing.T, s *Subject) {
	s.session(t, "suggest")
	s.task(t, "suggest", "plain", "Reply with the word ready.")
	read := s.until(t, "suggest", 0, doneOf("plain"))
	suggestion := func(e v1alpha1.Event) bool { return e.Type == v1alpha1.EventSuggestion }
	if count(read, suggestion) != 0 {
		t.Fatalf("task plain asked for no suggestion, and its events are %+v", read)
	}
	body := s.request("asking", "Reply with the word ready.")
	body.Suggest = true
	s.call(t, http.MethodPost, "sessions/suggest/tasks", body).
		want(t, "POST a task asking for a suggestion", http.StatusAccepted, "")
	read = s.until(t, "suggest", read[len(read)-1].Seq, doneOf("asking"))
	// A harness may offer none. One it offers is one event of the task, of one bounded line.
	if n := count(read, suggestion); n > 1 {
		t.Fatalf("task asking has %d suggestions: %+v", n, read)
	}
	for _, e := range read {
		if suggestion(e) && (e.Task != "asking" || !v1alpha1.ShowableSuggestion(e.Text)) {
			t.Fatalf("the suggestion %+v is not one line of the task", e)
		}
	}
	if last := read[len(read)-1]; last.Type != v1alpha1.EventTaskDone {
		t.Fatalf("task asking has %+v after its taskDone", last)
	}
}

func count(events []v1alpha1.Event, match func(v1alpha1.Event) bool) int {
	n := 0
	for _, e := range events {
		if match(e) {
			n++
		}
	}

	return n
}
