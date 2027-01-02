package hostworkspace

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/hostnet"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// RunnerProtocol is the number of what a workspace's runner is asked on its control socket, and of what its
// sandbox's helper is. Within one number members and calls are only added. The version, the lease and the
// finish keep their form whatever the number is.
const RunnerProtocol = 1

// OldestRunnerProtocol is the oldest number a provider still speaks: the one before RunnerProtocol, once
// there is one.
const OldestRunnerProtocol = 1

// speaks reports whether this provider speaks the protocol, and can do more with its runner than have it finish.
func speaks(protocol int) bool {
	return OldestRunnerProtocol <= protocol && protocol <= RunnerProtocol
}

// The calls of a runner, HTTP on its control socket.
const (
	runnerVersionPath = "/version" // GET: runnerVersion
	runnerLeasePath   = "/lease"   // POST: held open for as long as the caller lives
	runnerStartPath   = "/start"   // POST runnerLaunch, once
	runnerStatePath   = "/state"   // GET: runnerState
	runnerWaitPath    = "/wait"    // GET: runnerState, once the sandbox ended
	runnerStopPath    = "/stop"    // POST ?grace=
	runnerKillPath    = "/kill"    // POST
	runnerEgressPath  = "/egress"  // PUT runnerEgressRules
	runnerFinishPath  = "/finish"  // POST: the runner ends once its Bot has no task in hand
	runnerBrowserPath = "/browser" // POST runnerBrowser, once, in place of the start
	runnerPipePath    = "/pipe"    // POST: the connection is the browser's debugging pipe from the answer on
	runnerNotePath    = "/note"    // PUT: what the state's Note is from then on
)

// The names in a runner's folder: the control socket, the version of the program to run, and what the
// runner makes, the helper's socket and the folder of the egress proxy's.
const (
	runnerSocketName  = "control"
	runnerVersionName = "version"
	runnerGuestName   = "guest"
	runnerEgressName  = "egress"
)

// runnerVersion is what a runner speaks.
type runnerVersion struct {
	Protocol int `json:"protocol"`
	// Unsandboxed is set once it runs a workspace with no sandbox, which a provider that would now sandbox it ends whatever
	// protocol the runner speaks.
	Unsandboxed bool `json:"unsandboxed,omitempty"`
}

// runnerLaunch is the one sandbox a runner runs: what the provider laid out for it, and what it reaches.
type runnerLaunch struct {
	Workspace v1alpha1.Name `json:"workspace"`
	runnerMade
	// Argv is the sandbox's command, and Options the inner bubblewrap's, which it reads at optionsFD: they
	// hold the workspace's environment, and any account of the host may read a command line.
	Argv    hostTexts `json:"argv"`
	Options hostTexts `json:"options"`
	// Guest is the path of the helper's socket and Log the workspace's log.
	Guest hostText `json:"guest"`
	Log   hostText `json:"log"`
	// Placeholders are the mount points bubblewrap makes on the host, removed once the sandbox ended, and
	// PlaceholdersFile the record of them.
	Placeholders     hostTexts `json:"placeholders,omitempty"`
	PlaceholdersFile hostText  `json:"placeholdersFile"`
	// LoginLock is the file whose lock says that something runs on the login folder, empty for none.
	LoginLock hostText `json:"loginLock,omitempty"`
	// TaskEnd is where the runner keeps the end of its Bot's last task where it ends the sandbox by itself,
	// for whoever runs the workspace next (Provider.TaskEnd).
	TaskEnd hostText `json:"taskEnd,omitempty"`
	// MemoryStops is where the runner keeps what it saw ended for memory (Provider.MemoryStops).
	MemoryStops hostText `json:"memoryStops,omitempty"`
	// Egress is nil for a sandbox that sends nothing out.
	Egress *runnerEgress `json:"egress,omitempty"`
	// Groups is nil for a sandbox whose processes are all one group. A
	// runner of a program before it makes none.
	Groups *runnerGroups `json:"groups,omitempty"`
}

// runnerGroups is what a runner holds its conversation and each command to
// (garam ADR-0469 decision 6), in bytes and CPUs.
type runnerGroups struct {
	Conversation uint64 `json:"conversation"`
	Command      uint64 `json:"command"`
	CommandCPUs  int    `json:"commandCPUs"`
	// Big and BigCPUs are a command's the Bot asks to be big, and Room the
	// socket of the daemon's wait for room, empty for none.
	Big     uint64   `json:"big,omitempty"`
	BigCPUs int      `json:"bigCPUs,omitempty"`
	Room    hostText `json:"room,omitempty"`
}

// The folder of the socket commands are moved through, in the runner's
// folder, and the socket's name.
const (
	moveDirName    = "move"
	moveSocketName = "move.sock"
)

// runnerMade is what a run was made from, which its runner keeps for a provider that takes it over.
type runnerMade struct {
	// Spec and Settings are digests of the workspace's spec and of what the place decided about its sandbox.
	Spec     string `json:"spec"`
	Settings string `json:"settings"`
	// Version is the program's that the runner was asked to run.
	Version string `json:"version,omitempty"`
	// Unsandboxed is set for one with no sandbox.
	Unsandboxed bool `json:"unsandboxed,omitempty"`
	// Turns is set for one whose proxy holds its connections to GitHub to the Bot's turn. A runner of a
	// program before it drops what it is told of the turn, and says nothing here.
	Turns bool `json:"turns,omitempty"`
	// Programs are the fetched files of the engine the run was given (Config.Fetched).
	Programs map[string]string `json:"programs,omitempty"`
}

// digest tells one value from another without saying it. A member of a struct that is empty counts as one the
// struct does not have, so that a value is the same to a version of the program whose struct has a member more.
func digest(value any) string {
	raw, err := json.Marshal(told(reflect.ValueOf(value)))
	if err != nil {
		// No other run is of it then.
		return rand.Text()
	}
	sum := sha256.Sum256(raw)

	return hex.EncodeToString(sum[:])
}

// told is v for digest: every struct as a map of its members that hold something.
func told(v reflect.Value) any {
	if !v.IsValid() {
		return nil
	}
	if _, ok := v.Interface().(encoding.TextMarshaler); ok {
		return v.Interface()
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		return told(v.Elem())
	case reflect.Struct:
		members := map[string]any{}
		for i := range v.NumField() {
			member := v.Field(i)
			empty := member.IsZero()
			if kind := member.Kind(); kind == reflect.Slice || kind == reflect.Map {
				empty = member.Len() == 0
			}
			if !empty {
				members[v.Type().Field(i).Name] = told(member)
			}
		}
		return members
	case reflect.Slice, reflect.Array:
		all := make([]any, v.Len())
		for i := range all {
			all[i] = told(v.Index(i))
		}
		return all
	case reflect.Map:
		all := map[string]any{}
		for _, key := range v.MapKeys() {
			all[key.String()] = told(v.MapIndex(key))
		}
		return all
	default:
		return v.Interface()
	}
}

// runnerEgressRules are a workspace's rules over addresses. With no rule and Public off it reaches none.
type runnerEgressRules struct {
	Rules  []v1alpha1.EgressRule `json:"rules,omitempty"`
	Public bool                  `json:"public,omitempty"`
}

// runnerEgress is the sandbox's egress proxy (egressRules).
type runnerEgress struct {
	runnerEgressRules
	// Dir is the folder of its socket, made for the run.
	Dir   hostText `json:"dir"`
	Any   bool     `json:"any,omitempty"`
	Login []string `json:"login,omitempty"`
	// PCTold is the place's own (egressRules.pcTold).
	PCTold bool `json:"pcTold,omitempty"`
	// RenewsAt, LoginFile, RenewsUnder and RenewsWithin are the host, file, lock and time of a renewal (renewing).
	RenewsAt     string        `json:"renewsAt,omitempty"`
	LoginFile    hostText      `json:"loginFile,omitempty"`
	RenewsUnder  hostText      `json:"renewsUnder,omitempty"`
	RenewsWithin time.Duration `json:"renewsWithin,omitempty"`
	// GatewayDir and GatewayBot are the way through the PC's egress gateway (gatewayRoute).
	GatewayDir hostText `json:"gatewayDir,omitempty"`
	GatewayBot string   `json:"gatewayBot,omitempty"`
	// Turns is the Bot's turn folder (egressRules.turns).
	Turns hostText `json:"turns,omitempty"`
}

// optionsFD is the descriptor the inner bubblewrap reads its options at, after the helper's listener.
const optionsFD = guest.ListenFD + 1

// removeLeftovers removes what a run of the sandbox leaves on the host beside the workspace's own folders.
func (l runnerLaunch) removeLeftovers() {
	removePlaceholders(l.Placeholders)
	_ = os.Remove(string(l.PlaceholdersFile))
	_ = os.Remove(string(l.Guest))
	if l.Egress != nil {
		_ = os.RemoveAll(string(l.Egress.Dir))
	}
}

// hostText is a path or another text of the host's, whose bytes need not be UTF-8: JSON, which would change
// those that are not, carries it as bytes.
type hostText string

func (t hostText) MarshalJSON() ([]byte, error) { return json.Marshal([]byte(t)) }

func (t *hostText) UnmarshalJSON(raw []byte) error {
	var text []byte
	err := json.Unmarshal(raw, &text)
	*t = hostText(text)

	return err
}

// hostTexts are texts as hostText is one.
type hostTexts []string

func (t hostTexts) MarshalJSON() ([]byte, error) {
	texts := make([]hostText, 0, len(t))
	for _, one := range t {
		texts = append(texts, hostText(one))
	}

	return json.Marshal(texts)
}

func (t *hostTexts) UnmarshalJSON(raw []byte) error {
	var texts []hostText
	err := json.Unmarshal(raw, &texts)
	*t = make(hostTexts, 0, len(texts))
	for _, one := range texts {
		*t = append(*t, string(one))
	}

	return err
}

// runnerState is a runner's sandbox.
type runnerState struct {
	// PID is its process, whose group ends with it, 0 before it started.
	PID int `json:"pid,omitempty"`
	// Ended is set once it ended and nothing of it is left, and Error is why, empty for an exit with code 0.
	Ended bool   `json:"ended,omitempty"`
	Error string `json:"error,omitempty"`
	// Renewing is set while its engine may be renewing the login.
	Renewing bool `json:"renewing,omitempty"`
	// Workspace and what it was made from, empty before the start.
	Workspace v1alpha1.Name `json:"workspace,omitempty"`
	runnerMade
	// Browser is what the runner runs in place of a workspace, nil for a workspace.
	Browser *runnerBrowser `json:"browser,omitempty"`
	// Note is what the browser's caller had it keep.
	Note json.RawMessage `json:"note,omitempty"`
}

// runnerBrowser is a Bot's browser for a runner to run, which holds no workspace then.
type runnerBrowser struct {
	// Argv is the sandbox's command, and Egress the folder of its egress proxy, which reaches Hosts alone.
	Argv   hostTexts `json:"argv"`
	Egress hostText  `json:"egress"`
	Hosts  []string  `json:"hosts"`
	// PCTold is the place's own (egressRules.pcTold).
	PCTold bool `json:"pcTold,omitempty"`
	// Turns is the turn folder of its Bot (BrowserSpec.Turns).
	Turns hostText `json:"turns,omitempty"`
	// Screen says that the runner's browser goes by the screen file of Turns (DriveBrowser). A runner of an
	// earlier program drops it.
	Screen bool `json:"screen,omitempty"`
	// Label is its caller's, who reads by it whose browser it is.
	Label json.RawMessage `json:"label"`
	// Version is the program's that the runner was asked to run.
	Version string `json:"version"`
}

// reaches is what runBrowser reads of the browser's spec, over network.
func (l runnerBrowser) reaches(network hostnet.Net) BrowserSpec {
	return BrowserSpec{Hosts: l.Hosts, Turns: string(l.Turns), pcTold: l.PCTold, Network: network}
}

// runnerProcess is the process of a runner, as what started it or took it over holds it.
type runnerProcess struct {
	gone <-chan struct{}
	kill func()
	// pid is its number while it has not ended, zero where it is not held.
	pid int
	// tell has it end by itself, its sandbox first, whatever protocol it speaks. Only a runner taken over has it.
	tell func()
}

// known reports whether the process is held.
func (r runnerProcess) known() bool { return r.gone != nil }

// runnerClient calls one workspace's runner on its control socket.
type runnerClient struct {
	calls   *guestClient
	process runnerProcess
	// lease is the connection the runner goes on for.
	lease net.Conn
	// here ends once the runner is left to run on (leave).
	here context.Context //nolint:containedctx // it is the client's life
	quit context.CancelFunc
}

func newRunnerClient(dir string, process runnerProcess) *runnerClient {
	c := &runnerClient{calls: newGuestClient(filepath.Join(dir, runnerSocketName)), process: process}
	c.here, c.quit = context.WithCancel(context.Background())

	return c
}

// leave gives the lease back and asks the runner nothing more, its sandbox running on.
func (c *runnerClient) leave() {
	c.quit()
	c.close()
}

// left reports whether the runner was left to run on.
func (c *runnerClient) left() bool { return c.here.Err() != nil }

// leaseGrace is how long the workspace has to end its work once its runner ends it.
const leaseGrace = 10 * time.Second

// runnerAnswers bounds a call that a runner answers at once.
const runnerAnswers = 5 * time.Second

// runnerStarts bounds the start of a runner, and of the sandbox it is given.
const runnerStarts = 30 * time.Second

func emptyRunnerDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}

	return os.Mkdir(dir, 0o700)
}

// startUnit has start, a Config.StartRunner, start the runner on dir, of version, and takes its lease. One that
// nobody reaches ends by itself, and before that another is started in its place.
func startUnit(ctx context.Context, dir, version string, start func(context.Context, string) error) (*runnerClient, error) {
	if err := emptyRunnerDir(dir); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, runnerVersionName), []byte(version+"\n"), 0o600); err != nil {
		return nil, err
	}
	if err := start(ctx, filepath.Base(dir)); err != nil {
		return nil, fmt.Errorf("start the workspace's runner: %w", err)
	}

	return connectRunner(ctx, dir, runnerProcess{})
}

// connectRunner waits for the runner in dir to answer, checks that it speaks this protocol and takes its
// lease. process is the runner's, not known where another than this process started it.
func connectRunner(ctx context.Context, dir string, process runnerProcess) (*runnerClient, error) {
	c := newRunnerClient(dir, process)
	var version runnerVersion
	for {
		err := c.ask(ctx, http.MethodGet, runnerVersionPath, nil, nil, &version)
		if err == nil {
			break
		}
		select {
		case <-process.gone:
			return nil, errors.New("the workspace's runner ended before it answered")
		case <-ctx.Done():
			return nil, fmt.Errorf("the workspace's runner did not answer: %w", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if version.Protocol != RunnerProtocol {
		return nil, fmt.Errorf("the workspace's runner speaks protocol %d, not %d", version.Protocol, RunnerProtocol)
	}

	if err := c.take(ctx); err != nil {
		return nil, err
	}

	return c, nil
}

// take takes the runner's lease, and holds its process where nobody here does.
func (c *runnerClient) take(ctx context.Context) error {
	lease, err := takeLease(ctx, c.calls.socket)
	if err != nil {
		return err
	}
	if !c.process.known() {
		if c.process, err = runnerOf(lease, func() error { return c.ask(ctx, http.MethodGet, runnerVersionPath, nil, nil, nil) }); err != nil {
			_ = lease.Close()
			return fmt.Errorf("the runner's process: %w", err)
		}
	}
	c.lease = lease

	return nil
}

// errRunnerEnds is answered for the lease of a runner that ends whoever holds it.
var errRunnerEnds = errors.New("the runner ends")

// takeLease opens the connection that keeps the runner at socket going.
func takeLease(ctx context.Context, socket string) (net.Conn, error) {
	conn, _, err := openCall(ctx, socket, runnerLeasePath)
	if err != nil {
		return nil, fmt.Errorf("the runner's lease: %w", err)
	}

	return conn, nil
}

// openCall sends a request with no body whose connection stays open, and answers it with what reads it.
func openCall(ctx context.Context, socket, path string) (net.Conn, *bufio.Reader, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	from := bufio.NewReader(conn)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://runner"+path, nil)
	if err == nil {
		err = req.Write(conn)
	}
	var res *http.Response
	if err == nil {
		res, err = http.ReadResponse(from, req) //nolint:bodyclose // the connection is held open
	}
	switch {
	case err != nil:
	case res.StatusCode == http.StatusConflict:
		err = errRunnerEnds
	case res.StatusCode != http.StatusOK:
		err = fmt.Errorf("the runner answered %s", res.Status)
	}
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	_ = conn.SetDeadline(time.Time{})

	return conn, from, nil
}

// ask sends body, where it is not nil, and reads what the runner answers into answer.
func (c *runnerClient) ask(ctx context.Context, method, path string, query url.Values, body, answer any) error {
	var sent io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		sent = bytes.NewReader(raw)
	}
	res, err := c.calls.call(ctx, method, path, query, sent)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNoContent {
		text, _ := io.ReadAll(io.LimitReader(res.Body, maxRunnerError))
		return errors.New(string(bytes.TrimSpace(text)))
	}
	if answer == nil {
		return nil
	}

	return json.NewDecoder(res.Body).Decode(answer)
}

// maxRunnerError bounds what is read of a runner's words about a failure.
const maxRunnerError = 4096

func (c *runnerClient) start(ctx context.Context, launch runnerLaunch) (runnerState, error) {
	var state runnerState
	err := c.ask(ctx, http.MethodPost, runnerStartPath, nil, launch, &state)

	return state, err
}

func (c *runnerClient) state(ctx context.Context) (runnerState, error) {
	ctx, cancel := context.WithTimeout(ctx, runnerAnswers)
	defer cancel()
	var state runnerState
	err := c.ask(ctx, http.MethodGet, runnerStatePath, nil, nil, &state)

	return state, err
}

// renewing reports whether the sandbox's engine may be renewing its login. A runner that lives and does
// not answer may have one that does.
func (c *runnerClient) renewing(ctx context.Context) bool {
	state, err := c.state(ctx)

	return err != nil || state.Renewing
}

// wait answers once the sandbox ended, with an error where the runner ended without saying so or was left.
func (c *runnerClient) wait() (runnerState, error) {
	var state runnerState
	err := c.ask(c.here, http.MethodGet, runnerWaitPath, nil, nil, &state)

	return state, err
}

// narrow holds the sandbox to rules too, beside those it is held to already.
func (c *runnerClient) narrow(ctx context.Context, rules runnerEgressRules) error {
	return c.ask(ctx, http.MethodPut, runnerEgressPath, nil, rules, nil)
}

// finish has the runner end by itself once the Bot's task in hand has.
func (c *runnerClient) finish(ctx context.Context) error {
	return c.ask(ctx, http.MethodPost, runnerFinishPath, nil, nil, nil)
}

// stop asks the runner to end the sandbox within grace, and past it to kill it.
func (c *runnerClient) stop(ctx context.Context, grace time.Duration) error {
	return c.ask(ctx, http.MethodPost, runnerStopPath, url.Values{"grace": {grace.String()}}, nil, nil)
}

func (c *runnerClient) kill(ctx context.Context) error {
	return c.ask(ctx, http.MethodPost, runnerKillPath, nil, nil, nil)
}

// close lets the runner go: with no other lease it ends its sandbox after runnerLease.
func (c *runnerClient) close() {
	if c.lease != nil {
		_ = c.lease.Close()
	}
}
