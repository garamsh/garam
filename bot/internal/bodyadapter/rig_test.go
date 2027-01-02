package bodyadapter_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/garamsh/adam/contract/kinds"
	bodyv1 "github.com/garamsh/adam/sdk/go/contract/adam/body/v1beta1"
	corev1 "github.com/garamsh/adam/sdk/go/contract/adam/core/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/conformance"
	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/bodyadapter"
	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

// chat names the conversation the tests talk in.
const chat = "conversation-chat-1"

// programs are Adam's programs that a body with no box is made of, all built from github.com/garamsh/adam
// at the release go.mod names. conformance is adam-conformance, which is the body and its fake brain.
type programs struct{ conformance, core, host, sandbox string }

// adamPrograms are named by the environment. A test that needs them is skipped without them, unless
// GARAM_BOT_REQUIRE_ADAM says that it must run.
func adamPrograms(t *testing.T) programs {
	t.Helper()
	var p programs
	for variable, path := range map[string]*string{
		"ADAM_CONFORMANCE": &p.conformance, "ADAM_CORE": &p.core, "ADAM_HOST": &p.host, "ADAM_SANDBOX": &p.sandbox,
	} {
		if *path = os.Getenv(variable); *path == "" {
			if os.Getenv("GARAM_BOT_REQUIRE_ADAM") != "" {
				t.Fatalf("GARAM_BOT_REQUIRE_ADAM is set and %s names no program", variable)
			}
			t.Skipf("%s names no program of Adam's", variable)
		}
	}

	return p
}

// computer records the calls that end the computer's processes, beside the halts of the body.
type computer struct {
	mu    sync.Mutex
	calls int
	// halted is whether the body could start nothing at each call: it was halted, or none ran.
	halted []bool
	body   bodyv1.BodyServiceClient
	// broken is what each call answers while it is not nil.
	broken error
}

func (c *computer) EndProcesses(ctx context.Context) error {
	answer, err := c.body.GetStatus(ctx, &bodyv1.GetStatusRequest{})
	if err != nil && status.Code(err) != codes.Unavailable {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.broken != nil {
		return c.broken
	}
	c.calls++
	c.halted = append(c.halted, err != nil || answer.GetStatus().GetHalt().GetHalted())

	return nil
}

// fail has every call from now answer err, and none where err is nil.
func (c *computer) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.broken = err
}

func (c *computer) ends() []bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]bool(nil), c.halted...)
}

// watched has the fake brain keep working on the input the conformance suite stops, keeps the spec the
// body was configured with and what it was told, and can hide units from what the body says of itself.
type watched struct {
	bodyv1.BodyServiceClient
	*seen
}

// seen is what a rig's bodies were told over every conversation, and what they are to say.
type seen struct {
	mu   sync.Mutex
	spec []byte
	said []string
	// says are the requests the body was told, as the adapter made them.
	says []*bodyv1.SayRequest
	// hidden changes the state of the unit of a name, as the core says it.
	hidden map[string]func(*bodyv1.UnitState)
	// joined is the units the body says are registered besides its own.
	joined []string
	// left is the units the body says a forget has left, and keys those it was asked to forget under.
	left, keys []string
}

func (h *watched) Forget(ctx context.Context, in *bodyv1.ForgetRequest, opts ...grpc.CallOption) (*bodyv1.ForgetResponse, error) {
	answer, err := h.BodyServiceClient.Forget(ctx, in, opts...)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.keys = append(h.keys, in.GetKey())
	if err == nil && h.left != nil {
		answer.UnitsLeft = h.left
	}

	return answer, err
}

// keep has the body say of each forget that units still keep something of it.
func (h *seen) keep(units ...string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.left = units
}

// forgotten are the keys of the forgets the body was asked for, in order.
func (h *seen) forgotten() []string {
	h.mu.Lock()
	defer h.mu.Unlock()

	return append([]string(nil), h.keys...)
}

func (h *watched) GetStatus(ctx context.Context, in *bodyv1.GetStatusRequest, opts ...grpc.CallOption) (*bodyv1.GetStatusResponse, error) {
	answer, err := h.BodyServiceClient.GetStatus(ctx, in, opts...)
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, unit := range answer.GetStatus().GetUnits() {
		part, _, _ := strings.Cut(unit.GetUnit(), "/")
		if change := h.hidden[part]; change != nil {
			change(unit)
		}
	}
	for _, unit := range h.joined {
		answer.GetStatus().Units = append(answer.GetStatus().Units, &bodyv1.UnitState{Unit: unit, Registered: true})
	}

	return answer, err
}

// hide has the body say change of the units of the part name, and of them nothing else where change is nil.
func (h *seen) hide(name string, change func(*bodyv1.UnitState)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.hidden == nil {
		h.hidden = map[string]func(*bodyv1.UnitState){}
	}
	h.hidden[name] = change
}

// join has the body say from now on that the unit of a part it could not start is there.
func (h *seen) join(unit string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.joined = append(h.joined, unit)
}

// told is what the body was told, in order.
func (h *seen) told() []string {
	h.mu.Lock()
	defer h.mu.Unlock()

	return append([]string(nil), h.said...)
}

// requests are what the body was told, in order.
func (h *seen) requests() []*bodyv1.SayRequest {
	h.mu.Lock()
	defer h.mu.Unlock()

	return append([]*bodyv1.SayRequest(nil), h.says...)
}

func (h *watched) Configure(ctx context.Context, in *bodyv1.ConfigureRequest, opts ...grpc.CallOption) (*bodyv1.ConfigureResponse, error) {
	h.mu.Lock()
	h.spec = in.GetSpec()
	h.mu.Unlock()

	return h.BodyServiceClient.Configure(ctx, in, opts...)
}

func (h *watched) Say(ctx context.Context, in *bodyv1.SayRequest, opts ...grpc.CallOption) (*bodyv1.SayResponse, error) {
	h.mu.Lock()
	h.said = append(h.said, in.GetHeard().GetText())
	h.says = append(h.says, proto.CloneOf(in))
	h.mu.Unlock()
	given := proto.CloneOf(in)
	given.Heard.Text = strings.ReplaceAll(in.GetHeard().GetText(), conformance.HoldInput, "run sleep 60")
	// The fake brain names the input it answers for a text of more than one line alone.
	if !strings.Contains(given.Heard.Text, "\n") {
		given.Heard.Text = "One line:\n" + given.Heard.Text
	}

	return h.BodyServiceClient.Say(ctx, given, opts...)
}

// rig is an adapter over Adam's body with no box, served over HTTP.
type rig struct {
	t        *testing.T
	programs programs
	// folder is the body's, and body the core of the conversation that is open.
	folder string
	work   string
	body   bodyv1.BodyServiceClient
	hold   *hold
	seen   *seen
	// reached is the adapter's connections to cores.
	reached  []*grpc.ClientConn
	computer *computer
	config   bodyadapter.Config
	hung     chan struct{}
	url      string
	spec     v1alpha1.SessionSpec
}

const token = "adapter-token"

// newRig starts a body and an adapter of it. change edits the adapter's config.
func newRig(t *testing.T, change ...func(*bodyadapter.Config)) *rig {
	t.Helper()
	found := adamPrograms(t)
	r := &rig{t: t, programs: found, folder: shortFolder(t), work: t.TempDir(), hung: make(chan struct{}), seen: &seen{}}
	r.hold = holdBody(t, r.programs, r.folder)
	conn, err := grpc.NewClient("passthrough:///open", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{Backoff: quick()}),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			folder, err := conversationfolder.Current(r.folder)
			if err != nil {
				return nil, err
			}
			var dialer net.Dialer

			return dialer.DialContext(ctx, "unix", filepath.Join(r.folder, folder, "body.sock"))
		}))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	r.body = bodyv1.NewBodyServiceClient(conn)
	r.computer = &computer{body: r.body}

	spec, err := bodyadapter.ReadSpec(string(r.bodySpec()))
	require.NoError(t, err)
	r.config = bodyadapter.Config{
		Folder: r.folder, Connect: r.connect, Computer: r.computer, Spec: spec, Version: "test",
		Hung:        func() { close(r.hung) },
		StatusEvery: 100 * time.Millisecond, HungAfter: 3 * time.Second,
	}
	for _, c := range change {
		c(&r.config)
	}
	r.serve()

	return r
}

// serve starts an adapter of the body, as the adapter's container does, and points the rig at it. One that
// was started before reaches no core any more, as one that ended.
func (r *rig) serve() {
	t := r.t
	t.Helper()
	for _, conn := range r.reached {
		_ = conn.Close()
	}
	adapter, err := bodyadapter.New(r.config)
	require.NoError(t, err)
	watching, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		adapter.Watch(watching)
	}()
	t.Cleanup(func() {
		cancel()
		<-stopped
	})
	server := httptest.NewServer(agentserver.New(adapter, agentserver.Config{Token: func() ([]byte, error) { return []byte(token), nil }}))
	t.Cleanup(server.Close)
	r.url = server.URL
	r.spec = v1alpha1.SessionSpec{
		Bot:   v1alpha1.Bot{Name: "adam-bot", GRN: "grn:garam:bot::acme:adam-bot"},
		Model: v1alpha1.Model{BaseURL: "http://127.0.0.1:1", KeyFile: filepath.Join(r.work, "model-key"), Name: "the-model"},
		Home:  &v1alpha1.Home{Soul: "You are a careful bot.", Instructions: "Answer briefly."},
	}
}

// connect is the adapter's way to a core, over which the rig sees what the body is told.
func (r *rig) connect(socket string) (bodyv1.BodyServiceClient, func() error, error) {
	conn, err := grpc.NewClient("unix://"+socket, grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{Backoff: quick()}))
	if err != nil {
		return nil, nil, err
	}

	r.reached = append(r.reached, conn)

	return &watched{BodyServiceClient: bodyv1.NewBodyServiceClient(conn), seen: r.seen}, conn.Close, nil
}

func quick() backoff.Config {
	config := backoff.DefaultConfig
	config.BaseDelay, config.MaxDelay = 20*time.Millisecond, 100*time.Millisecond

	return config
}

// shortFolder is a new folder whose path leaves room for a socket's in a conversation's folder.
func shortFolder(t *testing.T) string {
	t.Helper()
	for {
		folder := "/tmp/" + rand.Text()[:4]
		err := os.Mkdir(folder, 0o700)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, os.RemoveAll(folder)) })

		return folder
	}
}

// openFolder is the folder of the conversation that is open.
func (r *rig) openFolder() string {
	r.t.Helper()
	folder, err := conversationfolder.Current(r.folder)
	require.NoError(r.t, err)
	require.NotEmpty(r.t, folder)

	return filepath.Join(r.folder, folder)
}

// bodySpec is the spec a place would write: the fake brain, a computer on the work folder and the host.
func (r *rig) bodySpec() []byte {
	r.t.Helper()
	brain, err := structpb.NewStruct(map[string]any{"models": []any{
		map[string]any{"provider": "anthropic", "name": "another-model", "window_tokens": 1000, "max_answer_tokens": 100},
		map[string]any{"provider": "anthropic", "name": "the-model", "window_tokens": 1000, "max_answer_tokens": 100},
	}})
	require.NoError(r.t, err)
	var brought []*bodyv1.KindPackage
	for _, name := range []string{"text.v1beta2", "command.v1beta2", "files.v1beta2"} {
		data, ok := kinds.Package(name)
		require.True(r.t, ok, name)
		brought = append(brought, &bodyv1.KindPackage{Package: data})
	}
	folder := &corev1.Folder{Source: r.work, Target: r.work, Writable: true}
	raw, err := protojson.Marshal(&bodyv1.Spec{
		Name:  "example",
		Kinds: brought,
		Host:  &bodyv1.Host{To: "mind", From: "answers", TrustedSources: []string{"person", "garam"}},
		Plugins: []*bodyv1.Plugin{
			{Name: "mind", Program: &corev1.Program{Path: r.programs.conformance, Arguments: []string{"fake", "brain"}},
				Remembers: true, Settings: brain},
			{Name: "computer", Program: &corev1.Program{Path: r.programs.sandbox},
				CommandBox: &corev1.Box{Folders: []*corev1.Folder{folder}}},
			{Name: "answers", Program: &corev1.Program{Path: r.programs.host}},
		},
	})
	require.NoError(r.t, err)

	return raw
}

// hold runs a body without a box on the folder that is open, as cmd/body-hold runs Adam's core and launcher.
type hold struct {
	t        *testing.T
	programs programs
	folder   string
	mu       sync.Mutex
	running  string
	end      func()
	// paused is whether no body runs, whatever is open.
	paused bool
	// starts is the folders a body was started on, in order.
	starts []string
}

func holdBody(t *testing.T, programs programs, folder string) *hold {
	t.Helper()
	h := &hold{t: t, programs: programs, folder: folder}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			h.follow()
			time.Sleep(10 * time.Millisecond)
		}
		h.stop()
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	return h
}

func (h *hold) follow() {
	h.mu.Lock()
	defer h.mu.Unlock()
	open, err := conversationfolder.Current(h.folder)
	if err != nil {
		open = ""
	}
	if h.running != "" && h.running != open {
		h.end()
		h.running = ""
	}
	if h.running != "" || open == "" || h.paused {
		return
	}
	command := exec.Command(h.programs.conformance, "body", "--core", h.programs.core, "--dir", filepath.Join(h.folder, open))
	command.Stderr = os.Stderr
	command.WaitDelay = time.Second
	if err := command.Start(); err != nil {
		h.t.Errorf("start a body: %v", err)
		return
	}
	ended := make(chan struct{})
	go func() {
		_ = command.Wait()
		close(ended)
	}()
	h.running, h.starts = open, append(h.starts, open)
	h.end = func() {
		_ = command.Process.Signal(syscall.SIGTERM)
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
			<-ended
		}
	}
}

// stop ends the body, and with it all that it started, until start.
func (h *hold) stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.paused = true
	if h.running != "" {
		h.end()
		h.running = ""
	}
}

func (h *hold) start() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.paused = false
}

// started is the folders a body was started on, in order.
func (h *hold) started() []string {
	h.mu.Lock()
	defer h.mu.Unlock()

	return append([]string(nil), h.starts...)
}

func (r *rig) adapter() *bodyadapter.Adapter {
	r.t.Helper()
	adapter, err := bodyadapter.New(r.config)
	require.NoError(r.t, err)

	return adapter
}

// configured is the spec the adapter last configured the body with.
func (r *rig) configured() *bodyv1.Spec {
	r.t.Helper()
	r.seen.mu.Lock()
	defer r.seen.mu.Unlock()
	spec := &bodyv1.Spec{}
	require.NoError(r.t, proto.Unmarshal(r.seen.spec, spec))

	return spec
}

// call sends one request of interface 2 and reads the answer into out, where it is not nil.
func (r *rig) call(method, path string, in, out any) int {
	r.t.Helper()
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(r.t, err)
		body = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(r.t.Context(), method, r.url+v1alpha1.PathPrefix+path, body)
	require.NoError(r.t, err)
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := http.DefaultClient.Do(request)
	require.NoError(r.t, err)
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(response.Body)
	require.NoError(r.t, err)
	if out != nil && len(answer) > 0 {
		require.NoError(r.t, json.Unmarshal(answer, out))
	}

	return response.StatusCode
}

func (r *rig) session(id string) {
	r.t.Helper()
	var answer json.RawMessage
	status := r.call(http.MethodPut, "sessions/"+id, r.spec, &answer)
	require.Equal(r.t, http.StatusCreated, status, string(answer))
}

// give posts a task of the conversation chat that says text.
func (r *rig) give(session, id, conversation, text string) {
	r.t.Helper()
	task := v1alpha1.TaskRequest{ID: id, Conversation: conversation, Input: []v1alpha1.Input{{Text: text, From: "a person", Origin: v1alpha1.OriginPerson}}}
	var answer json.RawMessage
	status := r.call(http.MethodPost, "sessions/"+session+"/tasks", task, &answer)
	require.Equal(r.t, http.StatusAccepted, status, string(answer))
}

// done waits for the task to end and returns its events.
func (r *rig) done(session, id string) (events []v1alpha1.Event, end v1alpha1.Event) {
	r.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for after := uint64(0); time.Now().Before(deadline); {
		var page v1alpha1.EventPage
		r.call(http.MethodGet, "sessions/"+session+"/events?wait=1&after="+jsonNumber(after), nil, &page)
		for _, e := range page.Events {
			if e.Task != id {
				continue
			}
			events = append(events, e)
			if e.Type == v1alpha1.EventTaskDone {
				return events, e
			}
		}
		after = page.Next
	}
	r.t.Fatalf("task %s did not end; its events: %+v", id, events)

	return nil, v1alpha1.Event{}
}

// idle waits until the session reads idle, so nothing is left of its last task.
func (r *rig) idle(session string) {
	r.t.Helper()
	require.Eventually(r.t, func() bool {
		var s v1alpha1.Session
		r.call(http.MethodGet, "sessions/"+session, nil, &s)

		return s.State == v1alpha1.SessionIdle
	}, 30*time.Second, 20*time.Millisecond)
}

// record are the body's events so far.
func (r *rig) record() []*bodyv1.Event {
	r.t.Helper()
	answer, err := r.body.GetStatus(r.t.Context(), &bodyv1.GetStatusRequest{})
	require.NoError(r.t, err)
	ctx, cancel := context.WithTimeout(r.t.Context(), 10*time.Second)
	defer cancel()
	stream, err := r.body.ReadEvents(ctx, &bodyv1.ReadEventsRequest{})
	require.NoError(r.t, err)
	var events []*bodyv1.Event
	for last := answer.GetStatus().GetLastEvent(); last > 0; {
		next, err := stream.Recv()
		require.NoError(r.t, err)
		events = append(events, next.GetEvent())
		if next.GetEvent().GetId() >= last {
			break
		}
	}

	return events
}

// heard are the texts the body's brain was told.
func (r *rig) heard() []string {
	var texts []string
	for _, e := range r.record() {
		if said := e.GetInput().GetInput().GetSaid(); said != nil {
			texts = append(texts, said.GetHeard().GetText())
		}
	}

	return texts
}

func messages(events []v1alpha1.Event) string {
	var text strings.Builder
	for _, e := range events {
		if e.Type == v1alpha1.EventMessage {
			text.WriteString(e.Text)
		}
	}

	return text.String()
}
