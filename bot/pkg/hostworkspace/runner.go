package hostworkspace

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// RunnerProtocol is the number of what a workspace's runner is asked on its control socket. Within one
// number members and calls are only added. The version and the lease keep their form whatever the number is.
const RunnerProtocol = 1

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
)

// runnerSocketName is the control socket in a runner's folder.
const runnerSocketName = "control"

// runnerVersion is what a runner speaks.
type runnerVersion struct {
	Protocol int `json:"protocol"`
}

// runnerLaunch is the one sandbox a runner runs: what the provider laid out for it, and what it reaches.
type runnerLaunch struct {
	Workspace v1alpha1.Name `json:"workspace"`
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
	// Egress is nil for a sandbox that sends nothing out.
	Egress *runnerEgress `json:"egress,omitempty"`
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
	// RenewsAt, LoginFile and RenewsWithin are the host, file and time of a renewal (renewing).
	RenewsAt     string        `json:"renewsAt,omitempty"`
	LoginFile    hostText      `json:"loginFile,omitempty"`
	RenewsWithin time.Duration `json:"renewsWithin,omitempty"`
	// GatewayDir and GatewayBot are the way through the PC's egress gateway (gatewayRoute).
	GatewayDir hostText `json:"gatewayDir,omitempty"`
	GatewayBot string   `json:"gatewayBot,omitempty"`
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
}

// runnerProcess is the process of a runner, as what started it holds it.
type runnerProcess struct {
	gone <-chan struct{}
	kill func()
}

// runnerClient calls one workspace's runner on its control socket.
type runnerClient struct {
	calls   *guestClient
	process runnerProcess
	// lease is the connection the runner goes on for.
	lease net.Conn
}

// runnerAnswers bounds a call that a runner answers at once.
const runnerAnswers = 5 * time.Second

// connectRunner waits for the runner in dir to answer, checks that it speaks this protocol and takes its
// lease.
func connectRunner(ctx context.Context, dir string, process runnerProcess) (*runnerClient, error) {
	c := &runnerClient{calls: newGuestClient(filepath.Join(dir, runnerSocketName)), process: process}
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
	lease, err := takeLease(ctx, c.calls.socket)
	if err != nil {
		return nil, err
	}
	c.lease = lease

	return c, nil
}

// takeLease opens the connection that keeps the runner at socket going.
func takeLease(ctx context.Context, socket string) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, fmt.Errorf("the runner's lease: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://runner"+runnerLeasePath, nil)
	if err == nil {
		err = req.Write(conn)
	}
	var res *http.Response
	if err == nil {
		res, err = http.ReadResponse(bufio.NewReader(conn), req) //nolint:bodyclose // the connection is held open
	}
	if err == nil && res.StatusCode != http.StatusOK {
		err = fmt.Errorf("the runner answered %s", res.Status)
	}
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("the runner's lease: %w", err)
	}
	_ = conn.SetDeadline(time.Time{})

	return conn, nil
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

// renewing reports whether the sandbox's engine may be renewing its login. A runner that lives and does
// not answer may have one that does.
func (c *runnerClient) renewing(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, runnerAnswers)
	defer cancel()
	var state runnerState
	if err := c.ask(ctx, http.MethodGet, runnerStatePath, nil, nil, &state); err != nil {
		return true
	}

	return state.Renewing
}

// wait answers once the sandbox ended, with an error where the runner ended without saying so.
func (c *runnerClient) wait() (runnerState, error) {
	var state runnerState
	err := c.ask(context.Background(), http.MethodGet, runnerWaitPath, nil, nil, &state)

	return state, err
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
