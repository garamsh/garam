package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// daemonFixtureVerb makes this test binary the fixture conformance.md's server suite of interface 12
// runs the daemon through: "daemon-fixture --dir DIR serve" serves the daemon's place on DIR's sockets,
// and every other subcommand is the reference's, which reaches the serving process at its control
// socket. The suite thereby runs against the daemon's own service, translator and directories.
const daemonFixtureVerb = "daemon-fixture"

// daemonFixtureIfRequested runs the fixture and exits where the binary was run as it.
func daemonFixtureIfRequested() {
	if len(os.Args) < 2 || os.Args[1] != daemonFixtureVerb {
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := daemonFixture(ctx, os.Args[2:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func daemonFixture(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	global := flag.NewFlagSet(daemonFixtureVerb, flag.ContinueOnError)
	global.SetOutput(io.Discard)
	dir := global.String("dir", "", "")
	if err := global.Parse(args); err != nil || *dir == "" || global.Arg(0) != "serve" {
		return reference.Main(ctx, args, stdout, stderr)
	}
	if err := serveFixture(ctx, *dir, stdout, stderr); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// fixturePlace is the daemon's place as the fixture serves it, started again by restart.
type fixturePlace struct {
	dir    string
	logger *slog.Logger

	mu         sync.Mutex
	svc        daemon.Service
	api        http.Handler
	denied     http.Handler
	controller http.Handler
	stopRun    context.CancelFunc
	// login is the fixture's stand-in for the claude-code harness's own login (LOGIN-2, LOGIN-4),
	// which outlives a restart as the store does (LOGIN-9).
	login *loginStandin
	// tasks is the identifier of the task each Bot's host last began.
	tasks map[string]string
	// homes is the workspaces of the Bots the fixture gave a home (MEM-1), which outlive a restart.
	homes *homeProvider
	// offset moves the place's clock, so a task is recorded as ended in the past.
	offset atomic.Int64
}

// fixtureControllerOwner is the uid the fixture's controller socket names as the place's owner: not
// the daemon's own, so the daemon's account is refused a login (T-5).
func fixtureControllerOwner() int { return os.Geteuid() + 1 }

func (f *fixturePlace) now() time.Time { return time.Now().Add(time.Duration(f.offset.Load())) }

// start starts the place from what dir keeps, its host child running as a new instance each start.
func (f *fixturePlace) start(ctx context.Context) error {
	if f.homes == nil {
		f.homes = &homeProvider{Provider: workspacefake.New(workspace.Capabilities{Labels: true})}
	}
	if f.login == nil {
		f.login = &loginStandin{harness: reference.LoginHarness, state: v1alpha1.LoginUnknown}
	}
	// The login outlives a restart, since it is in the store (LOGIN-9); the stand-in carries what
	// the place's checks found into the place made again.
	carried := map[string]v1alpha1.Login{}
	if f.svc != nil {
		for _, l := range f.svc.Logins() {
			carried[l.Harness] = l
		}
	}
	svc, err := daemon.NewService(daemon.Options{
		Namespace:       "default",
		Kind:            v1alpha1.PlacePC,
		StateDir:        filepath.Join(f.dir, "state"),
		DeclarationsDir: filepath.Join(f.dir, "declarations"),
		BindingsDir:     filepath.Join(f.dir, "bindings"),
		Logger:          f.logger,
		Now:             f.now,
		LoginHarnesses:  []daemon.LoginHarness{f.login},
		LoginOwners:     []int{os.Geteuid()},
		// The class a Bot's home is made from, which the fixture's own provider holds (MEM-1).
		WorkspaceProviders: map[string]map[string]string{"container": {"claude-code": fixtureImage}},
		// The fixture drives the checks itself, since it keeps a stand-in for the harness (LOGIN-2).
		LoginChecks: false,
	})
	if err != nil {
		return err
	}
	for harness, l := range carried {
		if err := svc.SetLoginState(harness, l.State, l.Account); err != nil {
			return err
		}
	}
	svc.SetHost(v1alpha1.HostRunning, newFixtureInstance(), "")
	runCtx, stopRun := context.WithCancel(ctx)
	go svc.Run(runCtx)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopRun != nil {
		f.stopRun()
	}
	f.svc, f.stopRun, f.tasks = svc, stopRun, map[string]string{}
	memory := daemon.WithMemory(daemon.NewMemory(svc, []daemon.WorkspaceProvider{{Name: "container", Provider: f.homes}}))
	f.api = daemon.NewHandler(svc, func() []int { return []int{os.Geteuid()} }, []int{os.Geteuid()}, f.logger, memory)
	f.denied = daemon.NewHandler(svc, func() []int { return nil }, nil, f.logger, memory)
	f.controller = daemon.NewHandler(svc, func() []int { return []int{os.Geteuid()} }, []int{fixtureControllerOwner()}, f.logger, memory)
	return nil
}

func (f *fixturePlace) current() (daemon.Service, http.Handler, http.Handler, http.Handler) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.svc, f.api, f.denied, f.controller
}

func serveFixture(ctx context.Context, dir string, stdout, stderr io.Writer) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	for _, sub := range []string{"declarations", "bindings"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	f := &fixturePlace{dir: dir, logger: slog.New(slog.NewJSONHandler(stderr, nil))}
	if err := f.start(ctx); err != nil {
		return err
	}
	handlers := []http.Handler{
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, api, _, _ := f.current(); api.ServeHTTP(w, r) }),
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _, denied, _ := f.current(); denied.ServeHTTP(w, r) }),
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _, _, c := f.current(); c.ServeHTTP(w, r) }),
		f.control(ctx),
	}
	var listeners []net.Listener
	for _, file := range []string{reference.SocketFile, reference.DeniedSocketFile, reference.ControllerSocketFile, reference.ControlFile} {
		l, err := v1alpha1.Listen(filepath.Join(dir, file), -1)
		if err != nil {
			return err
		}
		listeners = append(listeners, l)
	}
	failed := make(chan error, len(listeners))
	for i, l := range listeners {
		go func() { failed <- daemon.Serve(ctx, l, handlers[i]) }()
	}
	if err := json.NewEncoder(stdout).Encode(reference.Socket{Socket: filepath.Join(dir, reference.SocketFile)}); err != nil {
		return fmt.Errorf("print the ready line: %w", err)
	}
	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}

// control serves the reference's control protocol to the serving account alone. A file object or
// binding is written to the daemon's directory and read by a scan, as DMN-5 and BIND-3 read one.
func (f *fixturePlace) control(ctx context.Context) http.Handler {
	mux := http.NewServeMux()
	done := func(w http.ResponseWriter, err error) {
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reference.Done{Done: true})
	}
	mux.HandleFunc("POST /file-object", func(w http.ResponseWriter, r *http.Request) {
		done(w, f.fileObject(r.Body))
	})
	mux.HandleFunc("POST /file-binding", func(w http.ResponseWriter, r *http.Request) {
		done(w, f.fileBinding(r.Body))
	})
	mux.HandleFunc("PUT /workspace", func(w http.ResponseWriter, r *http.Request) {
		var ws v1alpha1.Workspace
		err := json.NewDecoder(r.Body).Decode(&ws)
		if err == nil {
			svc, _, _, _ := f.current()
			err = svc.PutWorkspace(ws)
		}
		done(w, err)
	})
	mux.HandleFunc("PUT /memory", func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err == nil {
			q := r.URL.Query()
			err = f.putMemory(r.Context(), q.Get("bot"), q.Get("file"), data, q.Get("kind") == "fifo")
		}
		done(w, err)
	})
	mux.HandleFunc("DELETE /workspace/{name}", func(w http.ResponseWriter, r *http.Request) {
		svc, _, _, _ := f.current()
		svc.RemoveWorkspace(r.PathValue("name"))
		done(w, nil)
	})
	mux.HandleFunc("POST /task/start", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		done(w, f.startTask(q.Get("bot"), q.Get("summary"), q.Get("message")))
	})
	mux.HandleFunc("POST /task/end", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var links []v1alpha1.Link
		for _, link := range q["link"] {
			links = append(links, v1alpha1.Link{URL: link})
		}
		ago, err := time.ParseDuration(q.Get("ago"))
		if err == nil {
			err = f.endTask(q.Get("bot"), q.Get("outcome"), links, ago)
		}
		done(w, err)
	})
	mux.HandleFunc("POST /message", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		done(w, f.finishMessage(q.Get("bot"), q.Get("id"), q.Get("outcome"), q.Get("result")))
	})
	mux.HandleFunc("POST /login/check", func(w http.ResponseWriter, r *http.Request) {
		harness, state := r.URL.Query().Get("harness"), r.URL.Query().Get("state")
		f.login.setState(state)
		svc, _, _, _ := f.current()
		done(w, svc.SetLoginState(harness, state, f.login.accountOf(state)))
	})
	mux.HandleFunc("POST /login/url", func(w http.ResponseWriter, r *http.Request) {
		done(w, f.login.setURL(r.URL.Query().Get("harness"), r.URL.Query().Get("url")))
	})
	mux.HandleFunc("POST /login/code", func(w http.ResponseWriter, r *http.Request) {
		code, err := f.login.codeOf(r.URL.Query().Get("harness"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reference.CodeAnswer{Code: code})
	})
	mux.HandleFunc("POST /tool/call", func(w http.ResponseWriter, r *http.Request) {
		f.callTool(w, r)
	})
	mux.HandleFunc("POST /tool/pending", func(w http.ResponseWriter, r *http.Request) {
		svc, _, _, _ := f.current()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reference.Pending{IDs: svc.PendingToolCalls(r.URL.Query().Get("bot"))})
	})
	mux.HandleFunc("POST /tool/lapse", func(w http.ResponseWriter, _ *http.Request) {
		svc, _, _, _ := f.current()
		svc.LapseToolCalls()
		done(w, nil)
	})
	mux.HandleFunc("POST /restart", func(w http.ResponseWriter, _ *http.Request) {
		done(w, f.start(ctx))
	})
	mux.HandleFunc("POST /credential", func(w http.ResponseWriter, r *http.Request) {
		life, err := time.ParseDuration(r.URL.Query().Get("lifetime"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		svc, _, _, _ := f.current()
		credential, err := svc.Credential(r.URL.Query().Get("audience"), life)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reference.CredentialAnswer{Credential: credential})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), []int{os.Geteuid()}) {
			http.Error(w, "the peer's uid is not admitted", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// fileObject writes one declaration file, named by its object, and has the place read it.
func (f *fixturePlace) fileObject(body io.Reader) error {
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	o, err := manifest.Parse(data)
	if err != nil {
		return err
	}
	kind, name := o.GetObjectKind().GroupVersionKind().Kind, o.GetName()
	if err := os.WriteFile(filepath.Join(f.dir, "declarations", kind+"-"+name+".json"), data, 0o600); err != nil {
		return err
	}
	svc, _, _, _ := f.current()
	svc.Rescan()
	entry, err := svc.Object(kind, name)
	if err != nil || entry.Origin != v1alpha1.OriginFile {
		return errors.New("the place did not admit the declaration file; its log names why")
	}
	return nil
}

// fileBinding writes one binding file, named by its binding, and has the place read it.
func (f *fixturePlace) fileBinding(body io.Reader) error {
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	var b v1alpha1.Binding
	if err := json.Unmarshal(data, &b); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(f.dir, "bindings", filepath.Base(b.Name)+".json"), data, 0o600); err != nil {
		return err
	}
	svc, _, _, _ := f.current()
	svc.Rescan()
	got, err := svc.Binding(b.Name)
	if err != nil || got.Origin != v1alpha1.OriginFile {
		return errors.New("the place did not admit the binding file; its log names why")
	}
	return nil
}

// callTool is a Bot's harness calling a tool of its garam-mode entry through the daemon's tool proxy
// (DMN-9), answered as the reference answers it: the result, or MCP's error for an unknown tool.
func (f *fixturePlace) callTool(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	arguments, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	svc, _, _, _ := f.current()
	got, err := svc.CallTool(r.Context(), q.Get("bot"), q.Get("tool"), q.Get("name"), arguments)
	var result reference.ToolResult
	switch {
	case errors.Is(err, daemon.ErrUnknownTool):
		result.RPCError = &reference.RPCError{Code: toolproxy.UnknownToolCode, Message: err.Error()}
	case err != nil:
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	default:
		result.Result = &got
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// startTask is the host child beginning a task of a Bot, handling the message message where it is not
// empty. A stopped or stopping Bot takes no message.
func (f *fixturePlace) startTask(bot, summary, message string) error {
	svc, _, _, _ := f.current()
	entry, err := svc.Object(v1alpha1.KindBot, bot)
	if err != nil {
		return err
	}
	if entry.Stopped || entry.Stopping {
		return errors.New("a stopped or stopping Bot takes no new message")
	}
	id := "t-" + newFixtureInstance()
	f.mu.Lock()
	f.tasks[bot] = id
	f.mu.Unlock()
	return f.report(bot, id, hosting.Task{Summary: summary, Message: message})
}

// endTask is the host child ending a Bot's task in hand, ago before now.
func (f *fixturePlace) endTask(bot, outcome string, links []v1alpha1.Link, ago time.Duration) error {
	svc, _, _, _ := f.current()
	activity, err := svc.Activity(bot)
	if err != nil {
		return err
	}
	if activity.Current == nil {
		return errors.New("no current task")
	}
	f.mu.Lock()
	id := f.tasks[bot]
	f.mu.Unlock()
	f.offset.Store(int64(-ago))
	defer f.offset.Store(0)
	return f.report(bot, id, hosting.Task{Summary: activity.Current.Summary, Outcome: outcome, Links: links})
}

// finishMessage is the host child ending the task of a Bot's message: its outcome and result recorded,
// and the message taken from the inbox.
func (f *fixturePlace) finishMessage(name, id, outcome, result string) error {
	state := filepath.Join(f.dir, "state")
	records := bot.NewMessageRecords(filepath.Join(daemon.MessagesDir(state), name))
	ends := map[string]agent.Outcome{
		v1alpha1.OutcomeDone: agent.OutcomeCompleted, v1alpha1.OutcomeFailed: agent.OutcomeFailed,
		v1alpha1.OutcomeCancelled: agent.OutcomeStopped,
	}
	if err := records.Finish(id, ends[outcome], result, time.Now().UTC()); err != nil {
		return err
	}
	return os.Remove(filepath.Join(daemon.InboxDir(state), name, id))
}

// report takes a task report as interface 9's server does: checked, then handed to the place.
func (f *fixturePlace) report(bot, id string, task hosting.Task) error {
	if err := hosting.CheckTask(id, task); err != nil {
		return err
	}
	svc, _, _, _ := f.current()
	return svc.ReportTask(svc.Place().Host.Instance, bot, id, task)
}

// loginStandin is the fixture's stand-in for a harness's own login: what its check finds, the
// address its next session prints, and the code its current session takes (LOGIN-2, LOGIN-4,
// LOGIN-7). It stands where the production daemon runs the harness in its image (ADR 0058).
type loginStandin struct {
	mu      sync.Mutex
	harness string
	state   string
	nextURL string
	code    string
}

func (l *loginStandin) Harness() string { return l.harness }

// Check answers what the store holds for the state the fixture set (LOGIN-2). The fixture runs no
// checks of its own: it sets the state through SetLoginState.
func (l *loginStandin) Check(context.Context) (daemon.LoginFinding, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.findingLocked(daemon.VerdictNone), nil
}

// Verify answers the verdict the state the fixture set stands for (LOGIN-2).
func (l *loginStandin) Verify(context.Context) (daemon.LoginFinding, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch l.state {
	case v1alpha1.LoginLoggedIn:
		return l.findingLocked(daemon.VerdictVerified), nil
	case v1alpha1.LoginExpired:
		return l.findingLocked(daemon.VerdictRefused), nil
	}
	return l.findingLocked(daemon.VerdictInconclusive), nil
}

func (l *loginStandin) findingLocked(verdict daemon.LoginVerdict) daemon.LoginFinding {
	if l.state == v1alpha1.LoginMissing {
		return daemon.LoginFinding{Token: daemon.TokenNone}
	}
	return daemon.LoginFinding{Token: daemon.TokenPresent, Digest: "conformance", Verdict: verdict}
}

// SignIn answers a run that prints the address the fixture set, or a default, and takes a fresh code
// (LOGIN-4, LOGIN-5).
func (l *loginStandin) SignIn(context.Context) (daemon.LoginSignIn, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	address := l.nextURL
	l.nextURL = ""
	if address == "" {
		address = "https://login.example/authorize?state=" + newFixtureInstance()[:8]
	}
	l.code = newFixtureInstance()[:16]
	return &standinSignIn{login: l, address: address}, nil
}

func (l *loginStandin) setState(state string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.state = state
}

func (l *loginStandin) accountOf(state string) string {
	if state == v1alpha1.LoginLoggedIn {
		return "conformance@login.example"
	}
	return ""
}

func (l *loginStandin) setURL(harness, address string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if harness != l.harness {
		return errors.New("the place keeps no login for this harness")
	}
	l.nextURL = address
	return nil
}

// codeOf is the code the fixture's current session takes (LOGIN-6).
func (l *loginStandin) codeOf(harness string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if harness != l.harness || l.code == "" {
		return "", errors.New("no session of this harness waits for a code")
	}
	return l.code, nil
}

// standinSignIn is one session of the stand-in (LOGIN-4).
type standinSignIn struct {
	login   *loginStandin
	address string
}

func (s *standinSignIn) URL() string { return s.address }

// Code takes the code once: the fixture's own succeeds, another fails (LOGIN-6).
func (s *standinSignIn) Code(code string) (string, error) {
	s.login.mu.Lock()
	defer s.login.mu.Unlock()
	if code != s.login.code {
		return "", errors.New("the harness refused the code")
	}
	s.login.code, s.login.state = "", v1alpha1.LoginLoggedIn
	return "conformance", nil
}

func (s *standinSignIn) End() bool { return true }

// newFixtureInstance names one start's host child, a random version 4 UUID (PLACE-1).
func newFixtureInstance() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// putMemory gives a Bot a home, running, if it has none, and writes the memory file in it, as the Bot
// would have (MEM-1, MEM-2). The Bot declares a workspace of the Bot lifetime of the class "standard".
func (f *fixturePlace) putMemory(ctx context.Context, bot, file string, content []byte, fifo bool) error {
	svc, _, _, _ := f.current()
	_, name, err := daemon.HomeName(svc, bot, false)
	if err != nil {
		return err
	}
	if _, _, err := f.homes.Create(ctx, name, workspace.Spec{
		Image:     fixtureImage,
		Resources: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30},
	}); err != nil {
		return err
	}
	at := path.Join("/workspace", "memory", file)
	if file == v1alpha1.MemoryIndex {
		at = path.Join("/workspace", file)
	}
	if fifo {
		// The path is one stat names a FIFO of size 0, as it does a link to /dev/zero (MEM-3).
		if f.homes.special == nil {
			f.homes.special = map[homeFile]bool{}
		}
		f.homes.special[homeFile{name, at}] = true
	}
	return f.homes.WriteFile(ctx, name, at, content)
}

// homeProvider is the fake provider with the one command the memory routes ask a workspace of: stat -L
// -c %s -- FILE, which sizes a file as a workspace image's stat does (MEM-3).
type homeProvider struct {
	*workspacefake.Provider
	// special is the files stat names a FIFO of size 0 (MEM-3), each in the home it was made in.
	special map[homeFile]bool
}

// homeFile is a path in the workspace of one Bot's home.
type homeFile struct {
	workspace workspace.Name
	path      string
}

func (h *homeProvider) Exec(ctx context.Context, name workspace.Name, req workspace.ExecRequest) (workspace.ExecResult, error) {
	if len(req.Command) != 8 || req.Command[0] != "env" || req.Command[1] != "LC_ALL=C" || req.Command[2] != "stat" {
		return h.Provider.Exec(ctx, name, req)
	}
	if h.special[homeFile{name, req.Command[7]}] {
		return workspace.ExecResult{Stdout: []byte("fifo|0\n")}, nil
	}
	data, err := h.Provider.ReadFile(ctx, name, req.Command[7])
	switch {
	case errors.Is(err, workspace.ErrFileNotFound):
		return workspace.ExecResult{ExitCode: 1, Stderr: []byte("stat: can't stat '" + req.Command[7] + "': No such file or directory\n")}, nil
	case err != nil:
		return workspace.ExecResult{}, err
	}
	kind := "regular file"
	if len(data) == 0 {
		kind = "regular empty file"
	}
	return workspace.ExecResult{Stdout: []byte(kind + "|" + strconv.Itoa(len(data)) + "\n")}, nil
}
