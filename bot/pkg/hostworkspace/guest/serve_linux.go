package guest

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// listFlag is a flag given once for each value.
type listFlag []string

func (l *listFlag) String() string { return strings.Join(*l, ",") }

func (l *listFlag) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// serveConfig is what the serve stage's flags set.
type serveConfig struct {
	landlock   bool
	writable   listFlag
	socketDirs listFlag
	noLinks    listFlag
	egress     string
	// agentSocket is where the entrypoint serves interface 2 instead of
	// at its port; empty, it serves at the port.
	agentSocket string
	proxyPort   int
	// proxyWord has the proxy port be one of the kernel's choice that asks for a word.
	proxyWord  bool
	workdir    string
	umask      string
	inherit    int
	callback   int
	entrypoint []string
	// confined is set by a stage that started itself again under Landlock.
	confined bool
}

const confinedFlag = "confined"

func parseServe(args []string) (serveConfig, error) {
	var cfg serveConfig
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(stdio)
	flags.BoolVar(&cfg.landlock, "landlock", true, "confine the helper and what it starts with Landlock")
	flags.Var(&cfg.writable, "writable", "a directory the workspace writes under, repeated for each; with --landlock, nothing else is written")
	flags.Var(&cfg.socketDirs, "socket-dir", "a directory of the caller's sockets the workspace connects to, repeated for each (interface 3's SOCK-1)")
	flags.Var(&cfg.noLinks, "no-links", "a directory that is refused unless the kernel follows no link in it, repeated for each")
	flags.StringVar(&cfg.egress, "egress", "", "the egress proxy's socket; unset, nothing listens at the proxy port")
	flags.StringVar(&cfg.agentSocket, "agent-socket", "", "the socket the entrypoint serves interface 2 at, which a dial of its port reaches; unset, it serves at the port")
	flags.IntVar(&cfg.proxyPort, "proxy-port", ProxyPort, "the loopback port the egress proxy is reached at")
	flags.BoolVar(&cfg.proxyWord, "proxy-word", false, "serve stage: reach the egress proxy at a port of the kernel's choice that asks for a word made now, both named in the proxy variables; --proxy-port is not used")
	flags.StringVar(&cfg.workdir, "workdir", "/workspace", "the directory commands run in")
	flags.StringVar(&cfg.umask, "umask", "", "run stage: the octal file-creation mask the command starts with; unset, the one the helper has")
	flags.IntVar(&cfg.inherit, "inherit-fds", 0, "run stage: how many descriptors from 3 up the command inherits, such as a browser's two pipes")
	flags.IntVar(&cfg.callback, "callback-port", 0, "run stage: a loopback port each connection to the inherited listener is joined to")
	flags.BoolVar(&cfg.confined, confinedFlag, false, "set by a stage that starts itself again, once confined")
	if err := flags.Parse(args); err != nil {
		return cfg, err
	}
	cfg.entrypoint = flags.Args()

	return cfg, nil
}

// serve confines the helper, starts the entrypoint and serves the provider until a stop or the
// entrypoint's end.
func serve(args []string) error {
	cfg, err := parseServe(args)
	if err != nil {
		return err
	}
	if err := checkNoLinks(cfg.noLinks); err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	if cfg.confined {
		if err := restarted(); err != nil {
			return fmt.Errorf("serve: %w", err)
		}
	} else if cfg.landlock {
		return fmt.Errorf("serve: %w", confineAndRestart(cfg, args))
	}
	if err := markFenced(cfg.landlock); err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	// The listener is a copy: no program of the workspace inherits the one the helper was given.
	inherited := os.NewFile(ListenFD, "listener")
	listener, err := net.FileListener(inherited)
	if err := errors.Join(err, inherited.Close()); err != nil {
		return fmt.Errorf("serve: the inherited listener: %w", err)
	}
	g := &helper{cfg: cfg, stopped: make(chan struct{})}
	if cfg.egress != "" {
		var forward net.Listener
		var want string
		if cfg.proxyWord {
			forward, want, err = askingProxy()
		} else {
			forward, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.proxyPort)))
		}
		if err != nil {
			return fmt.Errorf("serve: listen at the proxy port: %w", err)
		}
		go g.forward(forward, want)
	}
	// Where commands have groups, the runner's socket is there.
	if _, err := os.Stat(MoveDir + "/move.sock"); err == nil {
		g.grouped = true
	}
	var entrypoint *exec.Cmd
	ended := make(chan error, 1)
	if len(cfg.entrypoint) > 0 {
		// Outside the conversation's group, as this program is: the
		// workspace ends where either does (garam ADR-0472).
		entrypoint = g.command(context.Background(), cfg.entrypoint)
		entrypoint.Stdout, entrypoint.Stderr = stdio, stdio
		if cfg.agentSocket != "" {
			// The entrypoint alone: no other command serves interface 2.
			entrypoint.Env = append(entrypoint.Environ(), agent.SocketVariable+"="+cfg.agentSocket)
		}
		if err := g.start(entrypoint); err != nil {
			return fmt.Errorf("serve: start the entrypoint: %w", err)
		}
		go func() { ended <- entrypoint.Wait() }()
	}
	server := &http.Server{Handler: g.routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = server.Serve(listener) }()
	terms := make(chan os.Signal, 1)
	signal.Notify(terms, syscall.SIGTERM, syscall.SIGINT)

	select {
	case err := <-ended:
		// An entrypoint a stop ended does not end the helper, which would kill what still has its grace.
		if !g.isStopping() {
			return entrypointEnded(err)
		}
		<-g.stopped
	case <-g.stopped:
	case <-terms:
		g.end(10 * time.Second)
	}

	return nil
}

// entrypointEnded is the helper's end when the entrypoint ends: the workspace ends with it, as a
// container ends with its entrypoint.
func entrypointEnded(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code := exit.ExitCode()
		if code < 0 {
			code = 128 + int(exit.Sys().(syscall.WaitStatus).Signal())
		}
		return exitError(code)
	}
	if err != nil {
		return err
	}

	return exitError(0)
}

// helper is the serve stage's state: the processes it started, which a stop ends.
type helper struct {
	cfg serveConfig
	// grouped has what an exec starts join the conversation's group.
	grouped bool

	mu        sync.Mutex
	processes map[int]*os.Process
	stopping  bool
	stopped   chan struct{}
	// afterStart, set by a test, runs between a process's start and its being noted.
	afterStart func()
}

// command is a process the helper starts in its own process group, in the working directory, with
// the helper's environment, which the sandbox built.
func (g *helper) command(ctx context.Context, argv []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // the provider's caller names the command
	cmd.Dir = g.cfg.workdir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

	return cmd
}

// errStopping is why nothing is started once a stop has begun.
var errStopping = errors.New("the workspace is stopping")

// start starts cmd as a process a stop ends. The two are one step: a stop signals every process started
// before it, and none is started after it.
func (g *helper) start(cmd *exec.Cmd) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopping {
		return errStopping
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if g.afterStart != nil {
		g.afterStart()
	}
	if g.processes == nil {
		g.processes = map[int]*os.Process{}
	}
	g.processes[cmd.Process.Pid] = cmd.Process

	return nil
}

func (g *helper) isStopping() bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.stopping
}

func (g *helper) untrack(cmd *exec.Cmd) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.processes, cmd.Process.Pid)
}

// end sends every process group the helper started SIGTERM, then SIGKILL past grace, and marks the
// helper stopped.
func (g *helper) end(grace time.Duration) {
	g.mu.Lock()
	if g.stopping {
		g.mu.Unlock()
		return
	}
	g.stopping = true
	groups := make([]int, 0, len(g.processes))
	for pid := range g.processes {
		groups = append(groups, pid)
	}
	g.mu.Unlock()

	for _, pid := range groups {
		_ = syscall.Kill(-pid, syscall.SIGTERM)
	}
	deadline := time.Now().Add(grace)
	for time.Now().Before(deadline) && g.anyAlive(groups) {
		time.Sleep(50 * time.Millisecond)
	}
	for _, pid := range groups {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
	close(g.stopped)
}

// anyAlive reports whether any of the process groups still has a member.
func (g *helper) anyAlive(groups []int) bool {
	for _, pid := range groups {
		if syscall.Kill(-pid, 0) == nil {
			return true
		}
	}
	return false
}

// markFenced names to what the helper starts whether it is confined.
func markFenced(confined bool) error {
	if confined {
		return os.Setenv(FencedVariable, "1")
	}

	return os.Unsetenv(FencedVariable)
}
