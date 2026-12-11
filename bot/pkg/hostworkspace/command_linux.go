package hostworkspace

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

// Start starts c in a sandbox of its own (bot ADR 0062). Where c names hosts, an egress proxy on
// the host lets it reach them alone; it ends with the command.
func (s *Sandbox) Start(c Command) (*Process, error) {
	if len(c.Argv) == 0 {
		return nil, errors.New("hostworkspace: a command has no argv")
	}
	for _, b := range c.Binds {
		if !filepath.IsAbs(b.Source) || !filepath.IsAbs(b.Target) {
			return nil, fmt.Errorf("hostworkspace: bind %q at %q is not of absolute paths", b.Source, b.Target)
		}
	}
	var egressDir string
	var egress *egressProxy
	cleanup := func() {
		if egress != nil {
			egress.close()
		}
		if egressDir != "" {
			_ = os.RemoveAll(egressDir)
		}
	}
	if len(c.Hosts) > 0 {
		if err := os.MkdirAll(s.cfg.RuntimeDir, 0o700); err != nil {
			return nil, fmt.Errorf("hostworkspace: %w", err)
		}
		dir, err := os.MkdirTemp(s.cfg.RuntimeDir, "cmd-")
		if err != nil {
			return nil, fmt.Errorf("hostworkspace: %w", err)
		}
		egressDir = dir
		if egress, err = startEgress(filepath.Join(dir, egressSocketName), hostRules(c.Hosts), s.log); err != nil {
			cleanup()
			return nil, fmt.Errorf("the egress proxy: %w", err)
		}
	}

	argv := s.bubblewrap.args(s.sandbox(c, egressDir))
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // the sandbox builds every argument
	cmd.Env = []string{"PATH=" + workspacePath}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = c.Stdin, c.Stdout, c.Stderr
	// The sandbox dies with the thread that started it, which waits for it, so with the caller.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}

	proc := &Process{done: make(chan struct{})}
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with the sandbox
		if err := cmd.Start(); err != nil {
			started <- err
			return
		}
		proc.pid = cmd.Process.Pid
		started <- nil
		err := cmd.Wait()
		cleanup()
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			proc.code = exit.ExitCode()
			if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				proc.code = 128 + int(status.Signal())
			}
		case err != nil:
			proc.err = err
		}
		close(proc.done)
	}()
	if err := <-started; err != nil {
		cleanup()
		return nil, fmt.Errorf("start the sandbox: %w", err)
	}

	return proc, nil
}
