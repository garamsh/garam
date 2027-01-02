package hostworkspace

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/hostnet"
)

var githubSpec = v1alpha1.Spec{Labels: map[string]string{LabelBotUID: githubBot}}

// TestProvider_HoldsASandboxToItsBotsTurn holds that the turn reaches the proxy of a real workspace.
func TestProvider_HoldsASandboxToItsBotsTurn(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.PublicNetwork = true
	p := newTestProvider(t, cfg)
	reaching(p, hostnet.Net{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
		DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
			near, far := net.Pipe()
			go func() { _, _ = io.Copy(far, far) }()
			return near, nil
		},
	})
	running(t, p, "one", githubSpec)
	connect := func() int32 {
		code, _ := run(t, p, "one", guestHelperPath, "egress-connect", "github.com:443")
		return code
	}

	require.NoError(t, p.BeginTurn(t.Context(), githubBot, "kept", true))
	assert.EqualValues(t, exitRefused, connect())

	require.NoError(t, p.BeginTurn(t.Context(), githubBot, "open", false))
	reached, err := p.ReachedGitHub(githubBot, "open")
	require.NoError(t, err)
	require.False(t, reached, "a runner of this program says it holds turns")
	assert.Zero(t, connect())
	reached, err = p.ReachedGitHub(githubBot, "open")
	require.NoError(t, err)
	assert.True(t, reached)
}

// TestProvider_TakesARunnersWordForWhetherItHoldsTurns holds it against a runner of an earlier program, which
// drops the turn folder it is sent and answers its start without a word of turns.
func TestProvider_TakesARunnersWordForWhetherItHoldsTurns(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	gone := make(chan struct{})
	p.spawn = func(_ []string, dir string) (runnerProcess, error) {
		listener, err := net.Listen("unix", filepath.Join(dir, runnerSocketName))
		if err != nil {
			return runnerProcess{}, err
		}
		server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch req.URL.Path {
			case runnerVersionPath:
				writeJSON(w, runnerVersion{Protocol: RunnerProtocol})
			case runnerLeasePath:
				w.WriteHeader(http.StatusOK)
			case runnerStartPath:
				assert.Error(t, p.BeginTurn(req.Context(), githubBot, "kept", true), "before its answer")
				writeJSON(w, runnerState{PID: 1, Workspace: "one"})
			default:
				<-gone
			}
		})}
		go func() { _ = server.Serve(listener) }()
		var once sync.Once

		return runnerProcess{gone: gone, kill: func() { once.Do(func() { close(gone); _ = server.Close() }) }}, nil
	}
	spec := githubSpec
	spec.Resources = resources

	_, _, err := p.Create(t.Context(), "one", spec)

	require.NoError(t, err)
	require.Error(t, p.BeginTurn(t.Context(), githubBot, "kept", true))
}

// earlierBrowserRunner is a browser's runner of an earlier program, as far as one is asked to start it: holds is
// what it says it kept of what it was given.
func earlierBrowserRunner(dir string, holds runnerBrowser) int {
	listener, err := net.Listen("unix", filepath.Join(dir, runnerSocketName))
	if err != nil {
		return exitFailed
	}
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case runnerVersionPath:
			writeJSON(w, runnerVersion{Protocol: RunnerProtocol})
		case runnerLeasePath:
			w.WriteHeader(http.StatusOK)
			_ = http.NewResponseController(w).Flush()
			<-req.Context().Done()
		case runnerStatePath:
			writeJSON(w, runnerState{Browser: &holds})
		case runnerPipePath:
			w.WriteHeader(http.StatusOK)
			_ = http.NewResponseController(w).Flush()
			<-req.Context().Done()
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})}
	_ = server.Serve(listener)

	return 0
}

func TestBrowserRunners_StartsNoBrowserInARunnerThatHoldsNoTurns(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	var started *exec.Cmd
	t.Cleanup(func() {
		if started != nil {
			_ = started.Process.Kill()
		}
	})
	r := BrowserRunners{Sandbox: newBrowserSandbox(t), Dir: cfg.RunnersDir, Version: "1.0", Start: func(_ context.Context, id string) error {
		started = exec.Command(cfg.Helper, "earlier-browser-runner", filepath.Join(cfg.RunnersDir, id)) //nolint:gosec // the test's own binary
		started.Stderr = os.Stderr
		if err := started.Start(); err != nil {
			return err
		}
		go func() { _ = started.Wait() }()

		return nil
	}}
	spec := browserSpec(t, "allowed.test")
	spec.Turns = TurnDir(cfg.StateDir, githubBot)

	_, err := r.start(t.Context(), "ada", spec, nil, echoing)

	require.ErrorIs(t, err, ErrBrowserUpdating)
}

// A runner of a program with turns and no screen file drops what it does not know, and its answer is believed.
func TestBrowserRunners_ARunnerThatDropsTheScreenIsNotFollowed(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	var started *exec.Cmd
	t.Cleanup(func() {
		if started != nil {
			_ = started.Process.Kill()
		}
	})
	r := BrowserRunners{Sandbox: newBrowserSandbox(t), Dir: cfg.RunnersDir, Version: "1.0", Start: func(_ context.Context, id string) error {
		started = exec.Command(cfg.Helper, "screenless-browser-runner", filepath.Join(cfg.RunnersDir, id)) //nolint:gosec // the test's own binary
		started.Stderr = os.Stderr
		if err := started.Start(); err != nil {
			return err
		}
		go func() { _ = started.Wait() }()

		return nil
	}}
	spec := browserSpec(t, "allowed.test")
	spec.Turns = TurnDir(cfg.StateDir, githubBot)

	b, err := r.start(t.Context(), "ada", spec, nil, echoing)

	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })
	assert.False(t, b.Follows())
}

// TestStartBrowser_ItsProxyPassesBetweenTasks holds that the proxy of a browser's sandbox is a browser's.
func TestStartBrowser_ItsProxyPassesBetweenTasks(t *testing.T) {
	requireSandbox(t)
	state := t.TempDir()
	p := &Provider{cfg: Config{StateDir: state}}
	spec := browserSpec(t, "github.com")
	spec.Turns = TurnDir(state, githubBot)
	spec.Network = hostnet.Net{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
		DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
			near, far := net.Pipe()
			t.Cleanup(func() { _ = far.Close() })
			return near, nil
		},
	}
	b, err := newBrowserSandbox(t).startBrowserCommand(spec, []string{"sleep", "60"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })
	g := &gated{socket: filepath.Join(b.egressDir, egressSocketName)}

	_, _, status := g.connect(t, "github.com:443")
	assert.Equal(t, http.StatusOK, status, "before any task")
	require.NoError(t, p.BeginTurn(t.Context(), githubBot, "one", true))
	_, _, status = g.connect(t, "github.com:443")
	assert.Equal(t, http.StatusForbidden, status, "while a task kept from GitHub runs")
}
