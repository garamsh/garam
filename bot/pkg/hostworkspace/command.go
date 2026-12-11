package hostworkspace

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// SandboxConfig is what runs a Command in the host sandbox, outside any workspace.
type SandboxConfig struct {
	// RuntimeDir is the folder a run's egress proxy socket is made in, under a folder of the run's
	// own. Its path is short, since a socket's path is at most 107 bytes.
	RuntimeDir string
	// Bwrap is the bubblewrap program. Empty, "bwrap" is looked up on PATH.
	Bwrap string
	// Helper is the program that runs the guest helper's stages (package guest), and HelperArgs come
	// before the stage's name, as for a workspace. Empty, the running program.
	Helper     string
	HelperArgs []string
	// Logger is where the egress proxy logs a refused destination. Nil, slog.Default.
	Logger *slog.Logger
}

// Sandbox runs one Command at a time or several, each in a sandbox of its own built as a workspace's
// is: an outer bubblewrap for a network namespace with nothing but loopback, and an inner one for
// its own user, mount, PID, IPC and UTS namespaces with every capability dropped, the host's system
// paths read-only, a private /tmp and /run, and its binds; Landlock lets it write under /tmp and its
// writable binds alone (bot ADR 0062).
type Sandbox struct {
	cfg        SandboxConfig
	bubblewrap bubblewrap
	log        *slog.Logger
}

// Command is one command a Sandbox runs, with no workspace around it.
type Command struct {
	// Argv is the command and its arguments, looked up on the sandbox's PATH.
	Argv []string
	// Env is laid over the environment the sandbox builds from nothing: PATH, HOME and TMPDIR, which
	// is /tmp, and LANG. None of the caller's own reaches the command.
	Env map[string]string
	// Binds are host folders the command sees, each at its target.
	Binds []Bind
	// Links are links the sandbox makes, each at its key with its value as the target.
	Links map[string]string
	// Hosts are the names the command reaches on port 443 through an HTTP proxy on the host, which
	// its HTTPS_PROXY names: each a name, or "*." and a domain for the domain's subdomains alone,
	// and only at a public address that is not the host's own. None, it sends nothing out.
	Hosts []string
	// Stdin, Stdout and Stderr are the command's standard streams. An *os.File, such as a terminal,
	// is the command's own; anything else is copied, and nil is the null device.
	Stdin          io.Reader
	Stdout, Stderr io.Writer
}

// Bind is one host folder a Command sees.
type Bind struct {
	Source, Target string
	// Writable lets the command write under it; otherwise it is read-only.
	Writable bool
}

// commandHostname is the host name a Command's sandbox has.
const commandHostname = "sandbox"

// NewSandbox returns a Sandbox, refusing what it cannot run: what Check refuses, or a runtime folder
// whose path is too long.
func NewSandbox(cfg SandboxConfig) (*Sandbox, error) {
	// A run's folder is MkdirTemp's: the pattern and up to 10 digits.
	box, err := preflight(cfg.RuntimeDir, filepath.Join(cfg.RuntimeDir, "cmd-0123456789", egressSocketName), cfg.Bwrap, cfg.Helper, cfg.HelperArgs)
	if err != nil {
		return nil, err
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	return &Sandbox{cfg: cfg, bubblewrap: box, log: cfg.Logger}, nil
}

// Process is a Command running in its sandbox.
type Process struct {
	done chan struct{}
	pid  int
	code int
	err  error
	once sync.Once
}

// Wait waits for the command to end and answers its exit code. A sandbox that could not be built
// answers bubblewrap's or the helper's own, which is not 0.
func (p *Process) Wait() (int, error) {
	<-p.done

	return p.code, p.err
}

// Kill ends the command and its sandbox at once.
func (p *Process) Kill() {
	p.once.Do(func() { _ = syscall.Kill(-p.pid, syscall.SIGKILL) })
}

// checkTimeout bounds Check's one sandbox, which runs a command that ends at once.
const checkTimeout = 30 * time.Second

// Check runs true in a sandbox built as every Command's and every workspace's is, with the same
// namespaces, --proc, host name and Landlock, and answers what stopped it: a host whose kernel or
// service manager refuses one of them, such as a unit whose mounts over /proc forbid a new proc,
// fails here, with the last line bubblewrap or the helper printed.
func (s *Sandbox) Check() error {
	var stderr bytes.Buffer
	proc, err := s.Start(Command{Argv: []string{"true"}, Stderr: &stderr})
	if err != nil {
		return err
	}
	type result struct {
		code int
		err  error
	}
	done := make(chan result, 1)
	go func() {
		code, err := proc.Wait()
		done <- result{code, err}
	}()
	var r result
	select {
	case r = <-done:
	case <-time.After(checkTimeout):
		proc.Kill()
		<-done
		return fmt.Errorf("a sandbox running true did not end within %s", checkTimeout)
	}
	switch {
	case r.err != nil:
		return r.err
	case r.code != 0 && strings.TrimSpace(stderr.String()) == "":
		// 128 and a signal's number where a signal ended it, such as 159 for a seccomp filter's SIGSYS.
		return fmt.Errorf("a sandbox running true exited %d and printed nothing", r.code)
	case r.code != 0:
		lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		return fmt.Errorf("a sandbox running true exited %d: %s", r.code, lines[len(lines)-1])
	}

	return nil
}

// sandbox is a Command's sandbox, egressDir the folder of its proxy's socket, empty where it sends
// nothing out: a private /tmp and /run, its binds and links, and the helper's run stage running its
// argv in /tmp.
func (s *Sandbox) sandbox(c Command, egressDir string) sandboxSpec {
	spec := sandboxSpec{
		hostname:  commandHostname,
		home:      "/tmp",
		env:       []map[string]string{c.Env},
		egressDir: egressDir,
		folders:   []string{"--tmpfs", "/tmp", "--tmpfs", "/run"},
		workdir:   "/tmp",
		stage:     []string{"run", "--workdir", "/tmp"},
		writable:  []string{"/tmp"},
		argv:      c.Argv,
	}
	for _, b := range c.Binds {
		if b.Writable {
			spec.binds = append(spec.binds, "--bind", b.Source, b.Target)
			spec.writable = append(spec.writable, b.Target)
		} else {
			spec.binds = append(spec.binds, "--ro-bind", b.Source, b.Target)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(c.Links)) {
		spec.binds = append(spec.binds, "--symlink", c.Links[path], path)
	}

	return spec
}
