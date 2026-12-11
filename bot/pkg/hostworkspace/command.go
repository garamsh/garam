package hostworkspace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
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
	cfg   SandboxConfig
	bwrap string
	log   *slog.Logger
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

// NewSandbox returns a Sandbox, refusing what it cannot run: a host other than Linux, the root
// account, no bubblewrap, or a runtime folder whose path is too long.
func NewSandbox(cfg SandboxConfig) (*Sandbox, error) {
	if err := supported(); err != nil {
		return nil, err
	}
	if os.Getuid() == 0 {
		return nil, errors.New("hostworkspace: the host sandbox does not run as root")
	}
	if !filepath.IsAbs(cfg.RuntimeDir) {
		return nil, fmt.Errorf("hostworkspace: the runtime folder %q is not an absolute path", cfg.RuntimeDir)
	}
	// A run's folder is MkdirTemp's: the pattern and up to 10 digits.
	if len(filepath.Join(cfg.RuntimeDir, "cmd-0123456789", egressSocketName)) > maxSocketPath {
		return nil, fmt.Errorf("hostworkspace: the runtime folder %q is too long for a socket's path", cfg.RuntimeDir)
	}
	bwrap := cfg.Bwrap
	if bwrap == "" {
		bwrap = "bwrap"
	}
	bwrap, err := exec.LookPath(bwrap)
	if err != nil {
		return nil, fmt.Errorf("hostworkspace: bubblewrap: %w", err)
	}
	if cfg.Helper == "" {
		if cfg.Helper, err = os.Executable(); err != nil {
			return nil, fmt.Errorf("hostworkspace: the helper: %w", err)
		}
	}
	if cfg.Helper, err = filepath.Abs(cfg.Helper); err != nil {
		return nil, fmt.Errorf("hostworkspace: the helper: %w", err)
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	return &Sandbox{cfg: cfg, bwrap: bwrap, log: cfg.Logger}, nil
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

// commandEnv is a Command's whole environment.
func commandEnv(c Command, egress bool) map[string]string {
	env := map[string]string{
		"PATH":   workspacePath,
		"HOME":   "/tmp",
		"TMPDIR": "/tmp",
		"LANG":   "C.UTF-8",
	}
	maps.Copy(env, c.Env)
	if egress {
		proxy := "http://127.0.0.1:" + strconv.Itoa(guest.ProxyPort)
		for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
			env[k] = proxy
		}
		for _, k := range []string{"NO_PROXY", "no_proxy"} {
			env[k] = "localhost,127.0.0.1,::1"
		}
	}

	return env
}

// commandArgs is a Command's sandbox's command line, egressDir the folder of its proxy's socket,
// empty where it sends nothing out.
func (s *Sandbox) commandArgs(c Command, egressDir string) []string {
	outer := []string{
		s.bwrap,
		"--unshare-user", "--unshare-net", "--uid", "0", "--gid", "0", "--cap-add", "ALL",
		"--die-with-parent", "--bind", "/", "/", "--dev", "/dev", "--proc", "/proc",
		"--", s.cfg.Helper,
	}
	outer = append(outer, s.cfg.HelperArgs...)
	outer = append(outer, "net", "--", s.bwrap)

	inner := []string{
		"--unshare-user", "--uid", strconv.Itoa(os.Getuid()), "--gid", strconv.Itoa(os.Getgid()),
		"--die-with-parent", "--clearenv",
		"--unshare-pid", "--unshare-ipc", "--unshare-uts", "--unshare-cgroup-try",
		"--new-session", "--cap-drop", "ALL", "--hostname", commandHostname,
	}
	env := commandEnv(c, egressDir != "")
	for _, k := range slices.Sorted(maps.Keys(env)) {
		inner = append(inner, "--setenv", k, env[k])
	}
	inner = append(inner, systemMounts()...)
	inner = append(inner, "--dev", "/dev", "--proc", "/proc", "--tmpfs", "/tmp", "--tmpfs", "/run")
	if egressDir != "" {
		inner = append(inner, "--ro-bind", egressDir, egressMount)
	}
	writable := []string{"/tmp"}
	for _, b := range c.Binds {
		if b.Writable {
			inner = append(inner, "--bind", b.Source, b.Target)
			writable = append(writable, b.Target)
		} else {
			inner = append(inner, "--ro-bind", b.Source, b.Target)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(c.Links)) {
		inner = append(inner, "--symlink", c.Links[path], path)
	}
	inner = append(inner, "--ro-bind", s.cfg.Helper, guestHelperPath, "--chdir", "/tmp", "--", guestHelperPath)
	inner = append(inner, s.cfg.HelperArgs...)
	inner = append(inner, "run", "--workdir", "/tmp")
	for _, path := range writable {
		inner = append(inner, "--writable", path)
	}
	if egressDir != "" {
		inner = append(inner, "--egress", egressMount+"/"+egressSocketName)
	}
	inner = append(inner, "--")
	inner = append(inner, c.Argv...)

	return append(outer, inner...)
}
