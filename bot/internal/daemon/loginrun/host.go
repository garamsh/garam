package loginrun

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// HostConfig is what a runner on the host is given: it runs the host's own harness, each run in a
// sandbox of hostworkspace's, as the daemon's account (bot ADR 0062).
type HostConfig struct {
	// Harness is the harness's name, as interface 2 names it.
	Harness string
	// Store is the place's login store, --user-login-dir, which the daemon's account writes.
	Store string
	// Claude is the host's harness program, a path or a name looked up on the daemon's PATH, again
	// at each run; "claude" where empty.
	Claude string
	// Sandbox is the host sandbox the runs are made in.
	Sandbox hostworkspace.SandboxConfig
	// Scratch is Config.Scratch.
	Scratch string
	// Logger receives what a run reports; slog.Default() where nil.
	Logger *slog.Logger
	// LoginCommand and VerifyCommand are Config's.
	LoginCommand  []string
	VerifyCommand string
}

// anthropicHosts are the names a login run on the host reaches, on port 443 alone: the harness's
// provider and its sign-in (bot ADR 0062 decision 3).
var anthropicHosts = []string{"anthropic.com", "*.anthropic.com", "claude.com", "*.claude.com", "claude.ai", "*.claude.ai"}

// harnessLink is where a run on the host sees the harness program, in a folder first on its PATH.
const (
	harnessBin  = "/.garam/bin"
	harnessLink = harnessBin + "/claude"
)

// runPath is the PATH of a run on the host, after the harness's own folders.
const runPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// NewHost returns the daemon.LoginHarness that signs the place in on the host, with no container
// engine: the token it writes is the daemon's account's, mode 0600, which the host sandbox's
// workspaces, running as that account, read (bot ADR 0062). It makes the store where it is missing.
func NewHost(cfg HostConfig) (daemon.LoginHarness, error) {
	if cfg.Harness == "" || cfg.Store == "" {
		return nil, errors.New("loginrun: a harness and a store are required")
	}
	if !filepath.IsAbs(cfg.Store) {
		return nil, errors.New("loginrun: the store is an absolute path")
	}
	if err := os.MkdirAll(cfg.Store, 0o700); err != nil {
		return nil, fmt.Errorf("loginrun: the login store: %w", err)
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Claude == "" {
		cfg.Claude = "claude"
	}
	if cfg.Sandbox.Logger == nil {
		cfg.Sandbox.Logger = cfg.Logger
	}
	sandbox, err := hostworkspace.NewSandbox(cfg.Sandbox)
	if err != nil {
		return nil, fmt.Errorf("loginrun: %w", err)
	}
	runner := Config{
		Harness: cfg.Harness, Store: cfg.Store, Scratch: cfg.Scratch, Logger: cfg.Logger,
		LoginCommand: cfg.LoginCommand, VerifyCommand: cfg.VerifyCommand,
	}
	if len(runner.LoginCommand) == 0 {
		runner.LoginCommand = defaultLoginCommand
	}
	if runner.VerifyCommand == "" {
		runner.VerifyCommand = defaultVerifyCommand
	}
	return &harness{cfg: runner, engine: &hostEngine{sandbox: sandbox, claude: cfg.Claude, log: cfg.Logger}}, nil
}

// hostEngine makes a login run on the host, in a sandbox of its own: the image and the uid a spec
// names are the container's, and a run here is the daemon's own account's (bot ADR 0062).
type hostEngine struct {
	sandbox *hostworkspace.Sandbox
	claude  string
	log     *slog.Logger
}

// command is the sandboxed command of c. It sees the host's harness, found again for each run so
// that an update the owner installs takes effect, read-only beside the store's binds; a run with the
// network reaches the provider's hosts alone.
func (e *hostEngine) command(c spec) (hostworkspace.Command, error) {
	found, err := exec.LookPath(e.claude)
	if err != nil {
		return hostworkspace.Command{}, fmt.Errorf("the host's harness program: %w", err)
	}
	if found, err = filepath.Abs(found); err != nil {
		return hostworkspace.Command{}, fmt.Errorf("the host's harness program: %w", err)
	}
	program, err := filepath.EvalSymlinks(found)
	if err != nil {
		return hostworkspace.Command{}, fmt.Errorf("the host's harness program: %w", err)
	}
	// The folder the program is found in holds what a script of it runs with, as node beside a
	// claude that npm installed, and the folder it resolves to holds the rest of its install.
	binds := []hostworkspace.Bind{
		{Source: filepath.Dir(found), Target: filepath.Dir(found)},
		{Source: filepath.Dir(program), Target: filepath.Dir(program)},
	}
	for _, b := range c.mounts {
		binds = append(binds, hostworkspace.Bind{Source: b.source, Target: b.target, Writable: !b.readOnly})
	}
	env := map[string]string{
		"PATH": harnessBin + ":" + filepath.Dir(found) + ":" + runPath,
		// The harness reaches its provider alone: no update check, telemetry or error report.
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
	}
	if c.tty {
		env["TERM"] = "xterm"
	}
	for _, kv := range c.env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	command := hostworkspace.Command{
		Argv:  c.command,
		Env:   env,
		Binds: binds,
		Links: map[string]string{harnessLink: program},
	}
	if c.network {
		command.Hosts = anthropicHosts
	}
	return command, nil
}

func (e *hostEngine) run(ctx context.Context, c spec) (int, []byte, error) {
	command, err := e.command(c)
	if err != nil {
		return 0, nil, err
	}
	var out, errs bytes.Buffer
	command.Stdout, command.Stderr = &out, &errs
	if c.stdin != nil {
		command.Stdin = bytes.NewReader(c.stdin)
	}
	proc, err := e.sandbox.Start(command)
	if err != nil {
		return 0, nil, fmt.Errorf("start the login run: %w", err)
	}
	// A run past its deadline is ended, as a container is removed.
	stop := context.AfterFunc(ctx, proc.Kill)
	defer stop()
	code, err := proc.Wait()
	if ctx.Err() != nil {
		return 0, nil, ctx.Err()
	}
	if err != nil {
		return 0, nil, fmt.Errorf("the login run: %w", err)
	}
	if code != 0 {
		e.reportSandbox(&errs)
	}
	return code, out.Bytes(), nil
}

// reportSandbox logs the line bubblewrap printed where it could not build a run's sandbox, which is
// its own and no part of the harness's output (LOGIN-7). Nothing else the run printed is logged.
func (e *hostEngine) reportSandbox(errs io.Reader) {
	scanner := bufio.NewScanner(errs)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "bwrap: ") && len(line) <= 200 && len(tokensIn(line)) == 0 {
			e.log.Warn("a login run's sandbox could not be built", "error", line)
			return
		}
	}
}

func (e *hostEngine) start(_ context.Context, c spec) (process, error) {
	if !c.tty {
		return nil, errors.New("a login run on the host is started with a terminal alone")
	}
	command, err := e.command(c)
	if err != nil {
		return nil, err
	}
	master, terminal, err := openTerminal()
	if err != nil {
		return nil, fmt.Errorf("the login run's terminal: %w", err)
	}
	command.Stdin, command.Stdout, command.Stderr = terminal, terminal, terminal
	proc, err := e.sandbox.Start(command)
	// The run holds the terminal's side now; the daemon keeps the other.
	_ = terminal.Close()
	if err != nil {
		_ = master.Close()
		return nil, fmt.Errorf("start the login run: %w", err)
	}
	return &hostProcess{proc: proc, master: master}, nil
}

// hostProcess is a login run on the host, on a terminal the daemon holds.
type hostProcess struct {
	proc   *hostworkspace.Process
	master *os.File
}

// output is what the run prints on its terminal, ending when the run has ended.
func (p *hostProcess) output() io.Reader { return terminalReader{p.master} }

// stdin is the terminal's input. It is one stream with the output, so it is left open until the run
// ends.
func (p *hostProcess) stdin() io.WriteCloser { return nopWriteCloser{writer: p.master} }

// end ends the run and closes the terminal (LOGIN-8).
func (p *hostProcess) end() error {
	p.proc.Kill()
	return p.master.Close()
}

// terminalReader reads a terminal's side the daemon holds: the end of the run, which closes the
// other side, reads as EIO, and here as the end of the stream.
type terminalReader struct{ file *os.File }

func (r terminalReader) Read(b []byte) (int, error) {
	n, err := r.file.Read(b)
	if errors.Is(err, syscall.EIO) || errors.Is(err, os.ErrClosed) {
		err = io.EOF
	}
	return n, err
}
