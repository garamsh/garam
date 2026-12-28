package hostworkspace

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/botsession"
	"github.com/garamsh/garam/bot/internal/hostnet"
)

// testRunner is a runner on dir that no provider's end ends. Every address its proxy lets through sends back
// what it is sent, but publicName, where testSite is, and from SIGUSR1 on it speaks a protocol of a later version.
func testRunner(dir string) int {
	r := newRunner(slog.New(slog.DiscardHandler))
	site := testSite()
	r.network = hostnet.Net{
		LookupIP: func(ctx context.Context, host string) ([]netip.Addr, error) {
			if host == publicName {
				return []netip.Addr{publicAddr}, nil
			}
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
		DialAddr: func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
			if addr == netip.AddrPortFrom(publicAddr, 80) {
				var d net.Dialer
				return d.DialContext(ctx, "tcp", site)
			}
			here, there := net.Pipe()
			go func() { _, _ = io.Copy(there, there) }()
			return here, nil
		},
	}
	later := make(chan os.Signal, 1)
	signal.Notify(later, syscall.SIGUSR1)
	go func() {
		<-later
		r.mu.Lock()
		defer r.mu.Unlock()
		r.protocol = RunnerProtocol + 1
	}()
	ctx, end := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer end()
	if err := r.serve(ctx, dir); err != nil {
		return exitFailed
	}

	return 0
}

// adapterState is the file of what the test's adapter says of its session; without it there is none.
const adapterState = "/workspace/session"

// testAdapter is a workspace's adapter that answers for one session, whose events are the file of its state's
// name and .events. The one it runs is "last" where the file .stops is there, which holds how the task ends when
// it is stopped. Told to stop itself, it takes a second.
func testAdapter() int {
	stops := make(chan os.Signal, 1)
	signal.Notify(stops, syscall.SIGTERM)
	// At the socket a run names to it, and at the port where it names none, as an adapter does.
	network, address := "tcp", "127.0.0.1:7700"
	if socket := agentserver.TakeSocket(); socket != "" {
		network, address = "unix", socket
	}
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state, err := os.ReadFile(adapterState)
		switch {
		case r.Header.Get("Authorization") != "Bearer token":
			w.WriteHeader(http.StatusUnauthorized)
		case err != nil:
			w.WriteHeader(http.StatusNotFound)
		case strings.HasSuffix(r.URL.Path, "/tasks/last/stop"):
			var events []agent.Event
			raw, _ := os.ReadFile(adapterState + ".events")
			_ = json.Unmarshal(raw, &events)
			outcome, _ := os.ReadFile(adapterState + ".stops")
			events = append(events, agent.Event{Seq: 3, Task: "last", Type: agent.EventTaskDone, Outcome: agent.Outcome(outcome)})
			raw, _ = json.Marshal(events)
			_ = os.WriteFile(adapterState+".events", raw, 0o600)
			w.WriteHeader(http.StatusAccepted)
		case strings.HasSuffix(r.URL.Path, "/events"):
			var events []agent.Event
			if raw, err := os.ReadFile(adapterState + ".events"); err == nil && r.URL.Query().Get("after") == "0" {
				_ = json.Unmarshal(raw, &events)
			}
			writeJSON(w, agent.EventPage{Events: events, Next: 9})
		default:
			session := agent.Session{ID: botsession.ID, State: agent.SessionState(state)}
			if _, err := os.Stat(adapterState + ".stops"); err == nil {
				session.Task = "last"
			}
			writeJSON(w, session)
		}
	})}
	var listener net.Listener
	var err error
	if network == "unix" {
		listener, err = agentserver.Listen(context.Background(), address)
	} else {
		listener, err = net.Listen(network, address)
	}
	if err != nil {
		return exitFailed
	}
	go func() { _ = server.Serve(listener) }()
	<-stops
	time.Sleep(time.Second)

	return 0
}

// says has the test's adapter say that its session is in state.
func says(t *testing.T, p *Provider, name v1alpha1.Name, state agent.SessionState) {
	t.Helper()
	require.NoError(t, p.WriteFile(t.Context(), name, agent.TokenPath, []byte("token\n")))
	// An adapter that does not listen yet counts as one that works, so it is first heard to say that it is idle.
	require.NoError(t, p.WriteFile(t.Context(), name, adapterState, []byte(agent.SessionIdle)))
	require.Eventually(t, func() bool { return p.Work(t.Context(), name) == botsession.Idle }, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, p.WriteFile(t.Context(), name, adapterState, []byte(state)))
}

// units starts runners as a service manager does, one at a time for each id.
type units struct {
	mu      sync.Mutex
	started []*unit
	twice   bool
}

type unit struct {
	id   string
	cmd  *exec.Cmd
	gone chan struct{}
}

func (u *units) start(t *testing.T, cfg *Config) func(context.Context, string) error {
	t.Helper()
	t.Cleanup(func() {
		for _, one := range u.all() {
			_ = one.cmd.Process.Kill()
			<-one.gone
		}
	})

	return func(_ context.Context, id string) error {
		u.mu.Lock()
		defer u.mu.Unlock()
		for _, one := range u.started {
			select {
			case <-one.gone:
			case <-time.After(100 * time.Millisecond): // it may be on its way to be waited for
				u.twice = u.twice || one.id == id
			}
		}
		one := &unit{id: id, cmd: exec.Command(cfg.Helper, "test-runner", filepath.Join(cfg.RunnersDir, id)), gone: make(chan struct{})} //nolint:gosec // the test's own binary
		one.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := one.cmd.Start(); err != nil {
			return err
		}
		go func() {
			_ = one.cmd.Wait()
			close(one.gone)
		}()
		u.started = append(u.started, one)

		return nil
	}
}

func (u *units) all() []*unit {
	u.mu.Lock()
	defer u.mu.Unlock()

	return append([]*unit{}, u.started...)
}

// outlivedConfig is a place whose runners outlive its provider.
func outlivedConfig(t *testing.T) (Config, *units) {
	t.Helper()
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.Entrypoint = []string{cfg.Helper, "adapter"}
	cfg.RunnerVersion = "1.0"
	u := &units{}
	started := cfg
	cfg.StartRunner = u.start(t, &started)

	return cfg, u
}

// logged has the place log to what it answers.
func logged(cfg *Config) *lockedBuffer {
	logs := &lockedBuffer{}
	cfg.Logger = slog.New(slog.NewTextHandler(logs, nil))

	return logs
}

func phaseOf(t *testing.T, p *Provider, name v1alpha1.Name) v1alpha1.Phase {
	t.Helper()
	ws, err := p.Get(t.Context(), name)
	require.NoError(t, err)

	return ws.Status.Phase
}

func TestTakeOver_TheWorkspaceRunsOn(t *testing.T) {
	cfg, u := outlivedConfig(t)
	before := newTestProvider(t, cfg)
	running(t, before, "one", v1alpha1.Spec{})
	sleeps(t, before, "one")
	processes := sandboxProcesses(t, runOf(before, "one"))
	require.NoError(t, before.Close())

	p := newTestProvider(t, cfg)
	assert.Equal(t, v1alpha1.PhaseRunning, phaseOf(t, p, "one"))
	running(t, p, "one", v1alpha1.Spec{})
	assert.Equal(t, processes, sandboxProcesses(t, runOf(p, "one")))
	code, out := run(t, p, "one", "echo", "on")
	assert.Zero(t, code)
	assert.Equal(t, "on\n", out)
	require.Len(t, u.all(), 1)

	_, err := p.Stop(t.Context(), "one", 5*time.Second)
	require.NoError(t, err)
	waitPhase(t, p, "one", v1alpha1.PhaseStopped)
	assert.Zero(t, left(processes))
	assert.NoFileExists(t, cfg.controlSocket("one"))
	_, err = p.Start(t.Context(), "one")
	require.NoError(t, err)
	waitPhase(t, p, "one", v1alpha1.PhaseRunning)
	assert.False(t, u.twice, "two runners of a workspace")
}

func TestNew_TellsOfEachWorkspaceItIsDoneWith(t *testing.T) {
	cfg, u := outlivedConfig(t)
	before := newTestProvider(t, cfg)
	running(t, before, "one", v1alpha1.Spec{})
	running(t, before, "two", v1alpha1.Spec{})
	require.NoError(t, before.Close())
	first := u.all()[0].cmd.Process
	require.NoError(t, first.Signal(syscall.SIGSTOP))
	t.Cleanup(func() { _ = first.Signal(syscall.SIGCONT) })

	done, made := make(chan struct{}, 10), make(chan *Provider, 1)
	cfg.Progress = func() { done <- struct{}{} }
	go func() {
		p, err := New(cfg)
		assert.NoError(t, err)
		made <- p
	}()
	select {
	case <-done:
	case <-time.After(runnerAnswers - time.Second):
		t.Error("the workspace that is taken over is told of only with the one that stands still")
	}
	assert.Empty(t, made)
	assert.Empty(t, done, "one that stands still is no progress")
	require.NoError(t, first.Signal(syscall.SIGCONT))
	p := <-made
	require.NotNil(t, p)
	t.Cleanup(func() { _ = p.Close() })
	assert.Len(t, done, 1)
}

func TestNew_TellsOfEachWorkspaceItStarts(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	before := newTestProvider(t, cfg)
	running(t, before, "one", v1alpha1.Spec{})
	require.NoError(t, before.Close())
	var steps atomic.Int32
	cfg.Progress = func() { steps.Add(1) }
	newTestProvider(t, cfg)
	assert.EqualValues(t, 2, steps.Load(), "looked for a runner, and started")
}

func TestClose_LeavesNoWorkspaceToAProviderThatTakesNoneOver(t *testing.T) {
	cfg, u := outlivedConfig(t)
	stays := true
	cfg.StaysOn = func() bool { return stays }
	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{})
	processes := sandboxProcesses(t, runOf(p, "one"))
	stays = false
	require.NoError(t, p.Close())
	assert.Zero(t, left(processes), "the sandbox ends before Close returns")
	select {
	case <-u.all()[0].gone:
	case <-time.After(time.Second): // its end is on the way to be waited for
		t.Error("its runner goes on")
	}
}

func TestTakeOver_ARunnerThatEndedMeanwhileIsStartedAnew(t *testing.T) {
	cfg, u := outlivedConfig(t)
	before := newTestProvider(t, cfg)
	running(t, before, "one", v1alpha1.Spec{})
	processes := sandboxProcesses(t, runOf(before, "one"))
	require.NoError(t, before.Close())
	require.NoError(t, u.all()[0].cmd.Process.Kill())
	<-u.all()[0].gone

	p := newTestProvider(t, cfg)
	waitPhase(t, p, "one", v1alpha1.PhaseRunning)
	assert.Zero(t, left(processes))
	assert.Len(t, u.all(), 2)
}

func TestTakeOver_WaitsForARunnerThatEnds(t *testing.T) {
	cfg, u := outlivedConfig(t)
	before := newTestProvider(t, cfg)
	running(t, before, "one", v1alpha1.Spec{})
	processes := sandboxProcesses(t, runOf(before, "one"))
	socket := runOf(before, "one").runner.calls.socket
	require.NoError(t, before.Close())
	require.NoError(t, u.all()[0].cmd.Process.Signal(syscall.SIGTERM))
	require.Eventually(t, func() bool {
		conn, err := takeLease(t.Context(), socket)
		if err == nil {
			_ = conn.Close()
		}
		return err != nil
	}, 5*time.Second, time.Millisecond)

	logs := logged(&cfg)
	p := newTestProvider(t, cfg)
	assert.Equal(t, v1alpha1.PhasePending, phaseOf(t, p, "one"))
	assert.NotZero(t, left(processes), "it is left the time to end its work")
	waitPhase(t, p, "one", v1alpha1.PhaseRunning)
	assert.Zero(t, left(processes))
	assert.Len(t, u.all(), 2)
	assert.False(t, u.twice, "two runners of a workspace")
	assert.NotContains(t, logs.String(), "level=ERROR")
	assert.NotContains(t, logs.String(), "level=WARN")
}

// ofALaterProtocol has the runner of the workspace "one", the first of u, speak a later protocol.
func ofALaterProtocol(t *testing.T, cfg Config, u *units) {
	t.Helper()
	require.NoError(t, u.all()[0].cmd.Process.Signal(syscall.SIGUSR1))
	require.Eventually(t, func() bool {
		var version runnerVersion
		err := newRunnerClient(cfg.runnerDir("one"), runnerProcess{}).ask(t.Context(), http.MethodGet, runnerVersionPath, nil, nil, &version)
		return err == nil && version.Protocol != RunnerProtocol
	}, 5*time.Second, time.Millisecond)
}

func TestTakeOver_AnotherVersionsRunnerFinishesFirst(t *testing.T) {
	cfg, u := outlivedConfig(t)
	before := newTestProvider(t, cfg)
	running(t, before, "one", v1alpha1.Spec{})
	says(t, before, "one", agent.SessionWorking)
	run := runOf(before, "one")
	processes := sandboxProcesses(t, run)
	require.NoError(t, before.Close())
	ofALaterProtocol(t, cfg, u)

	p := newTestProvider(t, cfg)
	assert.Equal(t, v1alpha1.PhasePending, phaseOf(t, p, "one"))
	ws, _, err := p.Create(t.Context(), "one", v1alpha1.Spec{Resources: resources, Labels: map[string]string{"other": "spec"}})
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhasePending, ws.Status.Phase)
	assert.Contains(t, ws.Status.Reason, "newer version")
	time.Sleep(2 * finishPoll)
	require.NotZero(t, left(processes), "its Bot's task runs on")
	require.Len(t, u.all(), 1)

	require.NoError(t, os.WriteFile(filepath.Join(cfg.dir("one"), "data", "session"), []byte(agent.SessionIdle), 0o600))
	waitPhase(t, p, "one", v1alpha1.PhaseRunning)
	assert.Zero(t, left(processes))
	assert.Len(t, u.all(), 2)
	assert.False(t, u.twice, "two runners of a workspace")
}

func TestTakeOver_EndsWhereDeveloperModeWasTurnedOnOrOff(t *testing.T) {
	for name, on := range map[string]bool{"on": true, "off": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg, _ := outlivedConfig(t)
			cfg.ReadOnly = append(cfg.ReadOnly, cfg.Helper)
			cfg.Unsandboxed = !on
			before := newTestProvider(t, cfg)
			running(t, before, "one", v1alpha1.Spec{})
			says(t, before, "one", agent.SessionWorking)
			processes := sandboxProcesses(t, runOf(before, "one"))
			require.NoError(t, before.Close())

			cfg.Unsandboxed = on
			p := newTestProvider(t, cfg)
			assert.Zero(t, left(processes), "before the place answers anything")
			_, err := p.Start(t.Context(), "one")
			require.NoError(t, err)
			waitPhase(t, p, "one", v1alpha1.PhaseRunning)
			assert.Equal(t, on, runOf(p, "one").made.Unsandboxed)
		})
	}
}

func TestTakeOver_EndsAnotherVersionsRunnerWhereDeveloperModeWasTurnedOnOrOff(t *testing.T) {
	for name, on := range map[string]bool{"on": true, "off": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg, u := outlivedConfig(t)
			cfg.ReadOnly = append(cfg.ReadOnly, cfg.Helper)
			cfg.Unsandboxed = !on
			before := newTestProvider(t, cfg)
			running(t, before, "one", v1alpha1.Spec{})
			says(t, before, "one", agent.SessionWorking)
			processes := sandboxProcesses(t, runOf(before, "one"))
			require.NoError(t, before.Close())
			ofALaterProtocol(t, cfg, u)

			cfg.Unsandboxed = on
			p := newTestProvider(t, cfg)
			require.Eventually(t, func() bool { return left(processes) == 0 }, leaseGrace, 10*time.Millisecond, "its task is not waited for")
			_, err := p.Start(t.Context(), "one")
			require.NoError(t, err)
			waitPhase(t, p, "one", v1alpha1.PhaseRunning)
			assert.Equal(t, on, runOf(p, "one").made.Unsandboxed)
			assert.False(t, u.twice, "two runners of a workspace")
		})
	}
}

// A run whose record names a login its engine gives no workspace does not go on (bot ADR 0138).
func TestTakeOver_EndsAWorkspaceGivenALoginItsEngineGivesNone(t *testing.T) {
	for name, later := range map[string]bool{"of this protocol": false, "of another": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for harness, ends := range map[string]bool{"opencode": true, "codex": false} {
				cfg, u := outlivedConfig(t)
				cfg.Engines = map[string]Engine{harness: {Entrypoint: cfg.Entrypoint}}
				before := newTestProvider(t, cfg)
				running(t, before, "one", engineSpec(harness, DefaultAccount))
				says(t, before, "one", agent.SessionWorking)
				processes := sandboxProcesses(t, runOf(before, "one"))
				require.NoError(t, before.Close())
				if later {
					ofALaterProtocol(t, cfg, u)
				}

				newTestProvider(t, cfg)
				if ends {
					require.Eventually(t, func() bool { return left(processes) == 0 }, leaseGrace, 10*time.Millisecond, "its task is not waited for")
				} else {
					assert.NotZero(t, left(processes), "control: %s has a login of an account", harness)
				}
			}
		})
	}
}

func TestTakeOver_LeavesARunnerToldToEndTheTimeOfARenewal(t *testing.T) {
	assert.Greater(t, runnerEnds, renewalWait+leaseGrace+stopMargin)
}

func TestTakeOver_EndsAWorkspaceThatWasBeingDeleted(t *testing.T) {
	cfg, u := outlivedConfig(t)
	before := newTestProvider(t, cfg)
	running(t, before, "one", v1alpha1.Spec{})
	processes := sandboxProcesses(t, runOf(before, "one"))
	require.NoError(t, before.Close())
	// What a delete that waits for the engine leaves where its provider ends (TestDelete_IsKeptBeforeItWaits).
	require.NoError(t, before.recordStopped("one"))
	require.NotZero(t, left(processes))

	p := newTestProvider(t, cfg)
	require.Eventually(t, func() bool { return left(processes) == 0 }, 5*time.Second, 10*time.Millisecond)
	waitPhase(t, p, "one", v1alpha1.PhaseStopped)
	assert.Len(t, u.all(), 1)
}

func TestDelete_IsKeptBeforeItWaits(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	var own *runner
	inProcess(p, func(r *runner) { own = r })
	running(t, p, "one", v1alpha1.Spec{})
	renews(t, own, time.Second)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, p.Delete(ctx, "one"), context.DeadlineExceeded)
	rec, err := p.cfg.load("one")
	require.NoError(t, err)
	assert.False(t, rec.Running)
}

func TestSandbox_LeavesTheHelpersListenerToNoProgram(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.Entrypoint = []string{"sh", "-c", "ls -l /proc/self/fd > /workspace/open; exec sleep 300"}
	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{})
	var open []byte
	require.Eventually(t, func() bool {
		open, _ = os.ReadFile(filepath.Join(cfg.dir("one"), "data", "open"))
		return len(open) > 0
	}, 5*time.Second, 10*time.Millisecond)
	assert.NotContains(t, string(open), "socket:")
}

func TestTakeOver_HoldsTheWorkspaceToThePlacesNetwork(t *testing.T) {
	cfg, u := outlivedConfig(t)
	cfg.PublicNetwork = true
	to := netip.AddrPortFrom(publicAddr, 443)
	before := newTestProvider(t, cfg)
	running(t, before, "one", v1alpha1.Spec{})
	_, echo := tunnel(t, cfg, "one", to)
	got, err := echo("a")
	require.NoError(t, err)
	require.Equal(t, "a\n", got)
	require.NoError(t, before.Close())

	cfg.PublicNetwork = false
	p := newTestProvider(t, cfg)
	require.Equal(t, v1alpha1.PhaseRunning, phaseOf(t, p, "one"))
	status, _ := tunnel(t, cfg, "one", to)
	assert.Equal(t, http.StatusForbidden, status)
	_, err = echo("b")
	require.Error(t, err, "the open connection is closed")
	assert.Len(t, u.all(), 1)
}

func TestNarrow_IsKeptAcrossATakeover(t *testing.T) {
	cfg, _ := outlivedConfig(t)
	rule := func(ports ...uint16) []v1alpha1.EgressRule {
		r := v1alpha1.EgressRule{Prefix: netip.PrefixFrom(publicAddr, 32), Protocol: v1alpha1.ProtocolTCP}
		for _, port := range ports {
			r.Ports = append(r.Ports, v1alpha1.PortRange{First: port, Last: port})
		}
		return []v1alpha1.EgressRule{r}
	}
	before := newTestProvider(t, cfg)
	running(t, before, "one", v1alpha1.Spec{Egress: rule(1, 2, 3)})
	require.NoError(t, before.Narrow(t.Context(), "one", rule(1, 2)))
	require.NoError(t, before.Narrow(t.Context(), "one", rule(2, 3)))
	require.NoError(t, before.Close())
	_ = newTestProvider(t, cfg)
	for port, want := range map[uint16]int{1: http.StatusForbidden, 2: http.StatusOK, 3: http.StatusForbidden} {
		status, _ := tunnel(t, cfg, "one", netip.AddrPortFrom(publicAddr, port))
		assert.Equal(t, want, status, "port %d", port)
	}
}

func TestReplaces_ARunOfAnotherSpecVersionOrPlace(t *testing.T) {
	for name, change := range map[string]struct {
		cfg  func(*Config)
		spec v1alpha1.Spec
		want bool
	}{
		"the same":             {func(*Config) {}, v1alpha1.Spec{Resources: resources}, false},
		"another spec":         {func(*Config) {}, v1alpha1.Spec{Resources: resources, Labels: map[string]string{"a": "b"}}, true},
		"another version":      {func(c *Config) { c.RunnerVersion = "1.1" }, v1alpha1.Spec{Resources: resources}, true},
		"the network taken":    {func(c *Config) { c.PublicNetwork = false }, v1alpha1.Spec{Resources: resources}, true},
		"another folder shown": {func(c *Config) { c.ReadOnly = append(c.ReadOnly, "/usr/share") }, v1alpha1.Spec{Resources: resources}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg, u := outlivedConfig(t)
			cfg.PublicNetwork = true
			before := newTestProvider(t, cfg)
			running(t, before, "one", v1alpha1.Spec{})
			processes := sandboxProcesses(t, runOf(before, "one"))
			require.NoError(t, before.Close())

			change.cfg(&cfg)
			p := newTestProvider(t, cfg)
			require.Equal(t, v1alpha1.PhaseRunning, phaseOf(t, p, "one"))
			replaces, err := p.Replaces(t.Context(), "one", change.spec)
			require.NoError(t, err)
			assert.Equal(t, change.want, replaces)
			assert.Equal(t, "1.0", p.Version("one"), "it goes on under the version that made it")
			assert.NotZero(t, left(processes), "to ask ends nothing")
			_, _, err = p.Create(t.Context(), "one", change.spec)
			require.NoError(t, err)
			waitPhase(t, p, "one", v1alpha1.PhaseRunning)
			assert.Equal(t, change.want, left(processes) == 0)
			replaces, err = p.Replaces(t.Context(), "one", change.spec)
			require.NoError(t, err)
			assert.False(t, replaces, "it was replaced")
			assert.Equal(t, cfg.RunnerVersion, p.Version("one"))
			assert.False(t, u.twice, "two runners of a workspace")
		})
	}
}

func TestWork_IsWhatTheAdapterSays(t *testing.T) {
	cfg, _ := outlivedConfig(t)
	p := newTestProvider(t, cfg)
	assert.Equal(t, botsession.None, p.Work(t.Context(), "one"), "no workspace")
	running(t, p, "one", v1alpha1.Spec{})
	assert.Equal(t, botsession.None, p.Work(t.Context(), "one"), "no token yet")
	says(t, p, "one", agent.SessionWorking)
	assert.Equal(t, botsession.Working, p.Work(t.Context(), "one"))
	says(t, p, "one", agent.SessionUnknown)
	assert.Equal(t, botsession.Working, p.Work(t.Context(), "one"))
	says(t, p, "one", agent.SessionIdle)
	assert.Equal(t, botsession.Idle, p.Work(t.Context(), "one"))
	require.NoError(t, p.WriteFile(t.Context(), "one", agent.TokenPath, []byte("another")))
	assert.Equal(t, botsession.Working, p.Work(t.Context(), "one"), "what refuses the question may work")
}

func TestAwaitSandbox_ReturnsOnceNoneOfItsProcessesIsLeft(t *testing.T) {
	path := filepath.Join(shortDir(t), "guest")
	listener, err := guestListener(path)
	require.NoError(t, err)
	holds := exec.Command("sleep", "0.5")
	holds.ExtraFiles = []*os.File{listener}
	began := time.Now()
	require.NoError(t, holds.Start())
	defer func() { _ = holds.Wait() }()
	require.NoError(t, listener.Close())
	awaitSandbox(path)
	assert.GreaterOrEqual(t, time.Since(began), 500*time.Millisecond)
	assert.Less(t, time.Since(began), runnerAnswers)
	awaitSandbox(filepath.Join(shortDir(t), "none"))
}

// ranTasks has the test's adapter say that its session ran the task "before", and the task "last" that ended
// where ended.
func ranTasks(t *testing.T, p *Provider, name v1alpha1.Name, ended bool) {
	t.Helper()
	events := []agent.Event{
		{Seq: 1, Task: "before", Type: agent.EventTaskDone, Outcome: agent.OutcomeCompleted},
		{Seq: 2, Task: "last", Type: agent.EventMessage, Text: "said"},
	}
	if ended {
		events = append(events, agent.Event{Seq: 3, Task: "last", Type: agent.EventTaskDone, Outcome: agent.OutcomeCompleted})
	}
	raw, err := json.Marshal(events)
	require.NoError(t, err)
	require.NoError(t, p.WriteFile(t.Context(), name, adapterState+".events", raw))
}

func TestTaskEnd_IsWhatARunnerKeptThatEndedByItself(t *testing.T) {
	for name, c := range map[string]struct {
		ended bool
		stops agent.Outcome
	}{
		"the task ended":                                {ended: true},
		"the task runs still":                           {},
		"the task runs until the runner stops it":       {stops: agent.OutcomeStopped},
		"the task is complete before the stop is there": {stops: agent.OutcomeCompleted, ended: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg, u := outlivedConfig(t)
			before := newTestProvider(t, cfg)
			running(t, before, "one", v1alpha1.Spec{})
			says(t, before, "one", agent.SessionWorking)
			ranTasks(t, before, "one", c.ended && c.stops == "")
			if c.stops != "" {
				require.NoError(t, before.WriteFile(t.Context(), "one", adapterState+".stops", []byte(c.stops)))
			}
			require.NoError(t, before.Close())
			require.NoError(t, u.all()[0].cmd.Process.Signal(syscall.SIGTERM))
			<-u.all()[0].gone

			p := newTestProvider(t, cfg)
			waitPhase(t, p, "one", v1alpha1.PhaseRunning)
			events, err := p.TaskEnd("one")
			require.NoError(t, err)
			if !c.ended {
				assert.Empty(t, events, "it is to run again")
				return
			}
			require.Len(t, events, 2)
			assert.Equal(t, "last", events[0].Task)
			assert.Equal(t, "said", events[0].Text)
			assert.Equal(t, agent.OutcomeCompleted, events[1].Outcome)
			_, err = os.Stat(filepath.Join(cfg.dir("one"), "data", taskEndFile))
			require.ErrorIs(t, err, os.ErrNotExist, "no program of the workspace writes it")

			require.NoError(t, p.DropTaskEnd("one"))
			require.NoError(t, p.DropTaskEnd("one"))
			events, err = p.TaskEnd("one")
			require.NoError(t, err)
			assert.Empty(t, events)
		})
	}
}

func TestTaskEnd_IsKeptByARunnerNobodyHoldsAndByOneThatFinishes(t *testing.T) {
	kept := func(t *testing.T, p *Provider) {
		t.Helper()
		events, err := p.TaskEnd("one")
		require.NoError(t, err)
		assert.Len(t, events, 2)
	}
	t.Run("nobody holds it", func(t *testing.T) {
		t.Parallel()
		requireSandbox(t)
		cfg := testConfig(t)
		cfg.Entrypoint = []string{cfg.Helper, "adapter"}
		p := newTestProvider(t, cfg)
		inProcess(p, func(r *runner) { r.lease = time.Second })
		running(t, p, "one", v1alpha1.Spec{})
		says(t, p, "one", agent.SessionIdle)
		ranTasks(t, p, "one", true)
		run := runOf(p, "one")
		processes := sandboxProcesses(t, run)
		run.runner.close()
		require.Eventually(t, func() bool { return left(processes) == 0 }, 10*time.Second, 10*time.Millisecond)
		kept(t, p)
	})
	t.Run("another version's", func(t *testing.T) {
		t.Parallel()
		cfg, u := outlivedConfig(t)
		before := newTestProvider(t, cfg)
		running(t, before, "one", v1alpha1.Spec{})
		says(t, before, "one", agent.SessionIdle)
		ranTasks(t, before, "one", true)
		require.NoError(t, before.Close())
		ofALaterProtocol(t, cfg, u)
		p := newTestProvider(t, cfg)
		waitPhase(t, p, "one", v1alpha1.PhaseRunning)
		require.Len(t, u.all(), 2)
		kept(t, p)
	})
}

func TestForgetRuns_DropsTheEndKeptOfARunOfThem(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{})
	path := filepath.Join(cfg.dir("one"), taskEndFile)
	require.NoError(t, saveTaskEnd(path, []agent.Event{{Seq: 1, Task: "m1", Type: agent.EventTaskDone}}))
	require.NoError(t, p.ForgetRuns(t.Context(), "one", []string{"m2"}, nil))
	assert.FileExists(t, path)
	require.NoError(t, p.ForgetRuns(t.Context(), "one", []string{"m2", "m1"}, nil))
	assert.NoFileExists(t, path)

	require.NoError(t, os.WriteFile(path, []byte("{"), 0o600))
	_, err := p.TaskEnd("one")
	require.Error(t, err)
	require.NoError(t, p.ForgetRuns(t.Context(), "one", []string{"m2"}, nil))
	assert.NoFileExists(t, path, "one that cannot be read may be of them")
}

func TestBefore_ARunIsOfTheVersionBeforeWhileTheProgramIsOnTrial(t *testing.T) {
	cfg, _ := outlivedConfig(t)
	own := cfg
	started := cfg
	folder := t.TempDir()
	program, err := os.ReadFile(cfg.Helper)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(folder, filepath.Base(cfg.Helper)), program, 0o700)) //nolint:gosec // a program
	var passed atomic.Bool
	own.Before = func() (string, string) {
		if passed.Load() {
			return "", ""
		}
		return "0.9", folder
	}
	u := &units{}
	own.StartRunner = u.start(t, &started)
	p := newTestProvider(t, own)
	before := filepath.Join(folder, filepath.Base(cfg.Helper))
	runs := func(program string) bool {
		file, err := os.Stat(program)
		require.NoError(t, err)
		for pid := range sandboxProcesses(t, runOf(p, "one")) {
			// By the file, since a sandbox has it at a path of its own.
			if of, err := os.Stat(fmt.Sprintf("/proc/%d/exe", pid)); err == nil && os.SameFile(of, file) {
				return true
			}
		}
		return false
	}

	running(t, p, "one", v1alpha1.Spec{})
	named, err := os.ReadFile(filepath.Join(own.runnerDir("one"), runnerVersionName))
	require.NoError(t, err)
	assert.Equal(t, "0.9\n", string(named), "the launcher runs the version before for its runner")
	assert.True(t, runs(before))
	assert.False(t, runs(cfg.Helper), "nothing of the version on trial is in the sandbox")
	replaces, err := p.Replaces(t.Context(), "one", v1alpha1.Spec{Resources: resources})
	require.NoError(t, err)
	assert.False(t, replaces, "no bot moves during the trial")

	passed.Store(true)
	replaces, err = p.Replaces(t.Context(), "one", v1alpha1.Spec{Resources: resources})
	require.NoError(t, err)
	assert.True(t, replaces)
	_, _, err = p.Create(t.Context(), "one", v1alpha1.Spec{Resources: resources})
	require.NoError(t, err)
	waitPhase(t, p, "one", v1alpha1.PhaseRunning)
	assert.True(t, runs(cfg.Helper))
	assert.False(t, runs(before))
	assert.Equal(t, "1.0", runOf(p, "one").made.Version)
}

// toPort is what a run's shell prints of the port and of the socket its adapter is served at.
const toPort = "(exec 3<>/dev/tcp/127.0.0.1/7700) 2>/dev/null && echo open || echo shut; stat -c '%F %a' /run/garam-bot/agent/adapter.sock 2>/dev/null || echo none"

// reached is what a run of p says of its adapter once the adapter answers it.
func reached(t *testing.T, p *Provider, name v1alpha1.Name) string {
	t.Helper()
	says(t, p, name, agent.SessionWorking)
	require.Equal(t, botsession.Working, p.Work(t.Context(), name), "the provider's dial reaches the adapter")
	result, err := p.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"bash", "-c", toPort}})
	require.NoError(t, err)

	return string(result.Stdout)
}

func TestAdapter_IsServedAtASocketItsOwnAccountAloneOpensAndAtNoPort(t *testing.T) {
	cfg, _ := outlivedConfig(t)
	cfg.StartRunner = (&units{}).start(t, &cfg)
	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{Ports: []uint16{agent.Port}})

	said := reached(t, p, "one")

	assert.Equal(t, "shut\nsocket 600\n", said)
	conn, err := p.Dial(t.Context(), "one", agent.Port)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
}

// A run made by a version that names no socket has its adapter at the port, and the provider that takes it
// over dials it as it did.
func TestTakeOver_ARunWhoseAdapterServesAtThePortIsStillReached(t *testing.T) {
	cfg, _ := outlivedConfig(t)
	own, started := cfg, cfg
	folder := t.TempDir()
	program, err := os.ReadFile(cfg.Helper)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(folder, filepath.Base(cfg.Helper)), program, 0o700)) //nolint:gosec // a program
	own.Before = func() (string, string) { return "0.9", folder }
	u := &units{}
	own.StartRunner = u.start(t, &started)
	first := newTestProvider(t, own)
	running(t, first, "one", v1alpha1.Spec{})
	require.Equal(t, "open\nnone\n", reached(t, first, "one"), "control: it was given no socket")
	require.NoError(t, first.Close())

	next := started
	next.StartRunner = own.StartRunner
	p := newTestProvider(t, next)
	t.Cleanup(func() { _ = p.Delete(context.Background(), "one") })

	assert.Equal(t, "open\nnone\n", reached(t, p, "one"))
}

// The restart of a runner's unit ends the runner of before, which the limit
// of the next one must not reach, and what a Bot is held to is what somebody
// chose.
func TestStart_LimitsTheUnitOnceItsRunnerStarted(t *testing.T) {
	cfg, _ := outlivedConfig(t)
	limits := PCLimits(32<<30, 12)
	cfg.Limits = fixed(limits)
	cfg.Chosen = func(v1alpha1.Spec) v1alpha1.Resources { return v1alpha1.Resources{CPU: 1} }
	var mu sync.Mutex
	var did []string
	var held Bound
	start := cfg.StartRunner
	cfg.StartRunner = func(ctx context.Context, id string) error {
		mu.Lock()
		did = append(did, "start")
		mu.Unlock()

		return start(ctx, id)
	}
	cfg.LimitUnit = func(_ context.Context, _ string, bound Bound) error {
		mu.Lock()
		defer mu.Unlock()
		did, held = append(did, "limit"), bound

		return nil
	}

	running(t, newTestProvider(t, cfg), "one", v1alpha1.Spec{})

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"start", "limit"}, did)
	assert.Equal(t, Bound{Memory: 8 << 30, CPUs: 1}, held)
}

// A helper of an earlier version does not know the flag that asks for a word and ends at it, so its run is
// given none and reaches its proxy at the fixed port on a network of its own, as it did, a run of a Bot whose
// isolation is off among them.
func TestBefore_ARunOfAnEarlierVersionReachesItsProxyAtTheFixedPort(t *testing.T) {
	cfg, _ := outlivedConfig(t)
	cfg.ReadOnly = append(cfg.ReadOnly, cfg.Helper)
	opening(&cfg)
	own, started := cfg, cfg
	// Not below /tmp, which a run with no sandbox has its own of.
	folder := outsideTmp(t)
	program, err := os.ReadFile(cfg.Helper)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(folder, filepath.Base(cfg.Helper)), program, 0o700)) //nolint:gosec // a program
	own.Before = func() (string, string) { return "0.9", folder }
	own.StartRunner = (&units{}).start(t, &started)
	p := newTestProvider(t, own)
	running(t, p, "one", unisolatedSpec(openBot))

	_, out := run(t, p, "one", "bash", "-c", `printf %s "$HTTPS_PROXY"`)
	code, said := run(t, p, "one", guestHelperPath, "egress-connect", netip.AddrPortFrom(publicAddr, 443).String())

	assert.Equal(t, "http://127.0.0.1:3128", out)
	assert.Zero(t, code, said)
}
